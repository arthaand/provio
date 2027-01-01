// Package storescope carries the Seller Stores a request may see through the context, so list
// queries can narrow their rows to the chosen store (or to a member's allowed stores) without every
// service signature growing a store parameter. The HTTP store-access middleware sets it; queries read it.
package storescope

import "context"

type key struct{}

// With scopes ctx to the given store IDs (or codes). An empty list means every store.
func With(ctx context.Context, stores []string) context.Context {
	if len(stores) == 0 {
		return ctx
	}
	cp := make([]string, len(stores))
	copy(cp, stores)
	return context.WithValue(ctx, key{}, cp)
}

// From returns the store scope of ctx; an empty (non-nil) slice means every store.
func From(ctx context.Context) []string {
	if v, ok := ctx.Value(key{}).([]string); ok {
		return v
	}
	return []string{}
}
