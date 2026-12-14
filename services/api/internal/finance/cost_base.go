package finance

import "strings"

// costBase applies the operating costs of Cost Management to the orders that cause them.
// A rule or expense of one store only concerns that store; store "" stands for all.
type costBase struct {
	sales       map[string]*storeSales            // by store, and "" for all together
	daily       map[string]map[string]*storeSales // by day, then the same
	rules       map[string]*storeCosts
	scopedRules []scopedCostRule
}

type scopedCostRule struct {
	store      string
	parentSKUs map[string]bool // uppercased parent SKU codes
	perOrder   float64
	percentage float64
	daily      float64
	shared     float64
	totalNet   float64
	dailySales map[string]*storeSales
}

type storeSales struct {
	orders float64 // with a product filter, the share of those products in each
	net    float64
}

type storeCosts struct {
	perOrder   float64
	percentage float64 // of net sales
	daily      float64 // fixed costs per day
	shared     float64 // fixed costs and expenses of the period, shared by net sales
}

func newCostBase() *costBase {
	return &costBase{sales: map[string]*storeSales{}, daily: map[string]map[string]*storeSales{}, rules: map[string]*storeCosts{}}
}

func (c *costBase) sale(day, store string, orders, net float64) {
	if c.daily[day] == nil {
		c.daily[day] = map[string]*storeSales{}
	}
	for _, m := range []map[string]*storeSales{c.sales, c.daily[day]} {
		keys := []string{""}
		if store != "" {
			keys = append(keys, store)
		}
		for _, k := range keys {
			if m[k] == nil {
				m[k] = &storeSales{}
			}
			m[k].orders += orders
			m[k].net += net
		}
	}
}

func (c *costBase) rule(store string) *storeCosts {
	if c.rules[store] == nil {
		c.rules[store] = &storeCosts{}
	}
	return c.rules[store]
}

func salesOf(m map[string]*storeSales, store string) storeSales {
	if s := m[store]; s != nil {
		return *s
	}
	return storeSales{}
}

// The rules return what they cost over the period.

func (c *costBase) perOrder(store string, amount float64) float64 {
	c.rule(store).perOrder += amount
	return amount * salesOf(c.sales, store).orders
}

func (c *costBase) percentage(store string, rate float64) float64 {
	c.rule(store).percentage += rate
	return rate * salesOf(c.sales, store).net
}

func (c *costBase) fixed(store string, perDay float64, days int) float64 {
	r := c.rule(store)
	r.daily += perDay
	r.shared += perDay * float64(days)
	return perDay * float64(days)
}

func (c *costBase) spent(store string, amount float64) { c.rule(store).shared += amount }

func makeParentSKUSet(skus []string) map[string]bool {
	set := make(map[string]bool, len(skus))
	for _, s := range skus {
		if k := strings.ToUpper(strings.TrimSpace(s)); k != "" {
			set[k] = true
		}
	}
	return set
}

func (c *costBase) addScopedPerOrder(store string, parentSKUs []string, amount, totalOrders float64, daily map[string]*storeSales) float64 {
	c.scopedRules = append(c.scopedRules, scopedCostRule{
		store:      store,
		parentSKUs: makeParentSKUSet(parentSKUs),
		perOrder:   amount,
		dailySales: daily,
	})
	return amount * totalOrders
}

func (c *costBase) addScopedPercentage(store string, parentSKUs []string, rate, totalNet float64, daily map[string]*storeSales) float64 {
	c.scopedRules = append(c.scopedRules, scopedCostRule{
		store:      store,
		parentSKUs: makeParentSKUSet(parentSKUs),
		percentage: rate,
		totalNet:   totalNet,
		dailySales: daily,
	})
	return rate * totalNet
}

func (c *costBase) addScopedFixed(store string, parentSKUs []string, perDay float64, days int, totalNet float64) float64 {
	total := perDay * float64(days)
	c.scopedRules = append(c.scopedRules, scopedCostRule{
		store:      store,
		parentSKUs: makeParentSKUSet(parentSKUs),
		daily:      perDay,
		shared:     total,
		totalNet:   totalNet,
	})
	return total
}

// rulesOn is what the rules cost on one day, without the expenses booked on it.
func (c *costBase) rulesOn(day string) float64 {
	total := 0.0
	for store, r := range c.rules {
		s := salesOf(c.daily[day], store)
		total += r.daily + r.perOrder*s.orders + r.percentage*s.net
	}
	for _, r := range c.scopedRules {
		s := salesOf(r.dailySales, day)
		total += r.daily + r.perOrder*s.orders + r.percentage*s.net
	}
	return total
}

// ofOrder is what one order of a store bears: costs per order in full, the shared ones
// by its net sales.
func (c *costBase) ofOrder(store string, net float64) (perOrder, total float64) {
	if c == nil {
		return 0, 0
	}
	keys := []string{""}
	if store != "" {
		keys = append(keys, store)
	}
	for _, k := range keys {
		r := c.rules[k]
		if r == nil {
			continue
		}
		perOrder += r.perOrder
		total += r.perOrder + r.percentage*net
		if all := salesOf(c.sales, k).net; all > 0 {
			total += r.shared * net / all
		}
	}
	return perOrder, total
}

// periodCost is what Cost Management costs over the period for the given sales: the
// costs per order and per net sales of those orders, and the fixed costs and expenses
// in full. perOrder is the part charged per order.
func (c *costBase) periodCost(sales map[string]*storeSales) (perOrder, total float64) {
	if c == nil {
		return 0, 0
	}
	for store, r := range c.rules {
		s := salesOf(sales, store)
		perOrder += r.perOrder * s.orders
		total += r.perOrder*s.orders + r.percentage*s.net + r.shared
	}
	return perOrder, total
}

// parts splits what Cost Management costs for the sales into the costs per order, the
// costs per net sales and the fixed costs and expenses of the period.
func (c *costBase) parts(sales map[string]*storeSales) (perOrder, percentage, fixed float64) {
	if c == nil {
		return 0, 0, 0
	}
	for store, r := range c.rules {
		s := salesOf(sales, store)
		perOrder += r.perOrder * s.orders
		percentage += r.percentage * s.net
		fixed += r.shared
	}
	return perOrder, percentage, fixed
}
