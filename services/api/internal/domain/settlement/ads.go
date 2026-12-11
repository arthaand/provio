package settlement

// AdsTaxRate is the PPN on Shopee Ads. The ads balance and every expense Shopee reports
// are without it: Rp111.000 paid adds Rp100.000 of balance. What ads cost the seller is
// the expense plus this tax. Ad figures compared with Shopee's own (ROAS, budgets) stay
// without it.
const AdsTaxRate = 0.11

// AdsCost is what an expense reported by Shopee Ads costs the seller.
func AdsCost(expense float64) float64 { return expense * (1 + AdsTaxRate) }
