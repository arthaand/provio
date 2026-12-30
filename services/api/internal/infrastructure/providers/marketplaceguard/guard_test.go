package marketplaceguard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSwitch(t *testing.T) {
	cases := []struct {
		env, override string
		want          bool
	}{
		{"production", "", true},
		{"staging", "", true},
		{"production", "disabled", false},
		{"development", "enabled", true},
		{"development", "disabled", false},
	}
	for _, tc := range cases {
		t.Setenv("PROVIO_ENV", tc.env)
		t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", tc.override)
		if got := Enabled(); got != tc.want {
			t.Errorf("env=%q override=%q: got %v want %v", tc.env, tc.override, got, tc.want)
		}
	}
}

func TestWrappedClientBlocksBeforeNetwork(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++ }))
	defer srv.Close()
	c := WrapClient(WrapClient(srv.Client()))

	t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", "disabled")
	if _, err := c.Get(srv.URL); !errors.Is(err, ErrDisabled) {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}
	if hits != 0 {
		t.Fatalf("request reached the server %d time(s)", hits)
	}

	t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", "enabled")
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hits != 1 {
		t.Fatalf("expected 1 hit, got %d", hits)
	}
}
