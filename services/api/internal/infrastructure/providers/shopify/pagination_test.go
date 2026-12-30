package shopify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNextPageInfo(t *testing.T) {
	link := `<https://x.myshopify.com/admin/api/2024-10/products.json?limit=250&page_info=prev1>; rel="previous", <https://x.myshopify.com/admin/api/2024-10/products.json?limit=250&page_info=next2>; rel="next"`
	if got := nextPageInfo(link); got != "next2" {
		t.Fatalf("got %q", got)
	}
	if got := nextPageInfo(`<https://x/a.json?page_info=p>; rel="previous"`); got != "" {
		t.Fatalf("previous-only link gave %q", got)
	}
	if nextPageInfo("") != "" {
		t.Fatal("empty link")
	}
}

// T1.4: listings follow the Link header across pages; filters go only in the
// first request, as Shopify requires with page_info.
func TestListProductsAndOrdersFollowAllPages(t *testing.T) {
	var srvURL string
	var orderQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page_info")
		next := map[string]string{"": "p2", "p2": "p3", "p3": ""}[page]
		if next != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?limit=250&page_info=%s>; rel="next"`, srvURL, r.URL.Path, next))
		}
		id := map[string]int{"": 1, "p2": 2, "p3": 3}[page]
		switch r.URL.Path {
		case "/admin/api/2024-10/products.json":
			_, _ = fmt.Fprintf(w, `{"products":[{"id":%d,"title":"P%d"}]}`, id, id)
		case "/admin/api/2024-10/orders.json":
			orderQueries = append(orderQueries, r.URL.RawQuery)
			_, _ = fmt.Fprintf(w, `{"orders":[{"id":%d,"name":"#%d"}]}`, 1000+id, 1000+id)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	c := NewClient(Config{APIVersion: "2024-10"})
	c.baseURLOverride = srv.URL
	auth := ShopAuth{ShopDomain: "x.myshopify.com", AccessToken: "shpat_x"}

	products, err := c.ListProducts(context.Background(), auth, 250)
	if err != nil || len(products) != 3 || products[2].ID != 3 {
		t.Fatalf("products: %d %v", len(products), err)
	}
	orders, err := c.ListOrdersUpdatedSince(context.Background(), auth, time.Unix(1700000000, 0), 250)
	if err != nil || len(orders) != 3 {
		t.Fatalf("orders: %d %v", len(orders), err)
	}
	if len(orderQueries) != 3 || !strings.Contains(orderQueries[0], "updated_at_min=") || strings.Contains(orderQueries[1], "updated_at_min=") {
		t.Fatalf("filters must only be in the first request: %v", orderQueries)
	}
}

func TestPaginationStopsAtPageLimit(t *testing.T) {
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<%s%s?page_info=again>; rel="next"`, srvURL, r.URL.Path))
		_, _ = w.Write([]byte(`{"products":[{"id":1}]}`))
	}))
	defer srv.Close()
	srvURL = srv.URL
	c := NewClient(Config{APIVersion: "2024-10"})
	c.baseURLOverride = srv.URL
	products, err := c.ListProducts(context.Background(), ShopAuth{ShopDomain: "x.myshopify.com", AccessToken: "t"}, 250)
	if !errors.Is(err, ErrPageLimitReached) || len(products) != MaxPages {
		t.Fatalf("got %d products, err %v", len(products), err)
	}
}
