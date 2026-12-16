package httpapi

import (
	"context"
	"net/http"
	"time"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/growth"
)

// Promotion Engine of PROViO Growth.

// promo runs an action on a shop the caller may see and writes its result.
func (h *growthHandlers) promo(action func(ctx context.Context, p dom.Principal, r *http.Request, account string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(growthScopedContext(r, p), 27*time.Second)
		defer cancel()
		res, err := action(ctx, p, r, r.PathValue("accountId"))
		if err != nil {
			writeGrowthErr(w, err)
			return
		}
		if res == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

// promoBody is promo for actions with a JSON body.
func promoBody[T any](h *growthHandlers, action func(ctx context.Context, p dom.Principal, r *http.Request, account string, body T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body T
		if !decodeJSONLimit(w, r, &body, 64<<10) {
			return
		}
		h.promo(func(ctx context.Context, p dom.Principal, r *http.Request, account string) (any, error) {
			return action(ctx, p, r, account, body)
		})(w, r)
	}
}

func (h *growthHandlers) promotionRoutes(mux *http.ServeMux, read, write func(http.HandlerFunc) http.Handler) {
	const base = "/api/v1/growth/promotions/{accountId}"
	mux.Handle("GET "+base, read(h.promo(func(ctx context.Context, p dom.Principal, _ *http.Request, account string) (any, error) {
		return h.m.PromoOverview(ctx, p.MerchantID, account)
	})))
	mux.Handle("GET "+base+"/{id}/impact-detail", read(h.promo(func(ctx context.Context, p dom.Principal, r *http.Request, account string) (any, error) {
		return h.m.PromoImpactDetail(ctx, p.MerchantID, account, r.PathValue("id"))
	})))
	mux.Handle("POST "+base+"/preview", read(promoBody(h, func(ctx context.Context, p dom.Principal, _ *http.Request, account string, d growth.PromoDraft) (any, error) {
		return h.m.PreviewPromo(ctx, p.MerchantID, account, d)
	})))
	mux.Handle("POST "+base, write(promoBody(h, func(ctx context.Context, p dom.Principal, _ *http.Request, account string, d growth.PromoDraft) (any, error) {
		return h.m.CreatePromo(ctx, p.MerchantID, p.UserID, account, d)
	})))
	mux.Handle("POST "+base+"/sync", write(h.promo(func(ctx context.Context, p dom.Principal, _ *http.Request, account string) (any, error) {
		return h.m.SyncPromos(ctx, p.MerchantID, account)
	})))
	mux.Handle("POST "+base+"/flash-slots", write(h.promo(func(ctx context.Context, p dom.Principal, _ *http.Request, account string) (any, error) {
		slots, err := h.m.FlashSlots(ctx, p.MerchantID, account)
		return map[string]any{"slots": slots}, err
	})))
	mux.Handle("PUT "+base+"/{id}", write(promoBody(h, func(ctx context.Context, p dom.Principal, r *http.Request, account string, c growth.PromoChange) (any, error) {
		return h.m.UpdatePromo(ctx, p.MerchantID, p.UserID, account, r.PathValue("id"), c)
	})))
	mux.Handle("POST "+base+"/{id}/end", write(h.promo(func(ctx context.Context, p dom.Principal, r *http.Request, account string) (any, error) {
		return nil, h.m.EndPromo(ctx, p.MerchantID, p.UserID, account, r.PathValue("id"))
	})))
}
