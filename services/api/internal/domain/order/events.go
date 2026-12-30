package order

// EventOrderChanged is published (migration 0088) when an order's content
// changes without a status change: amounts, shipping, buyer, payment, or its
// lines. Status changes publish EventOrderStatusChanged instead; a
// transaction publishes at most one of the two per order.
const EventOrderChanged = "OrderChanged"
