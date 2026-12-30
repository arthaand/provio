// Package catalog holds the facts of the product catalog context that other
// contexts follow.
package catalog

// EventProductChanged is published (migration 0088), once per product and
// transaction, when a product or one of its variants is added, edited or
// removed. Rewrites that change nothing publish nothing.
const EventProductChanged = "ProductChanged"
