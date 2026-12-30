package shared

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Money is an amount in minor units (1/100 of the currency unit) with its
// currency (architecture review R5). Arithmetic is exact integer arithmetic;
// rounding happens only at the explicit conversion points (FromFloat, MulRate)
// and is half away from zero.
//
// New code computes money with Money and converts to float64 only at legacy
// boundaries (existing DTOs, numeric DB columns read as float).
type Money struct {
	minor    int64
	currency string
}

// ErrCurrencyMismatch is returned when amounts of different currencies meet.
var ErrCurrencyMismatch = errors.New("money: currency mismatch")

// DefaultCurrency is used when a currency code is empty.
const DefaultCurrency = "IDR"

func normCurrency(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return DefaultCurrency
	}
	return c
}

// NewMoney builds an amount from minor units (e.g. 1500000 = 15,000.00).
func NewMoney(minor int64, currency string) Money {
	return Money{minor: minor, currency: normCurrency(currency)}
}

// MoneyFromFloat converts a decimal amount (e.g. a parsed API price) to Money,
// rounding to the nearest minor unit.
func MoneyFromFloat(amount float64, currency string) Money {
	return Money{minor: roundHalfAway(amount * 100), currency: normCurrency(currency)}
}

func roundHalfAway(v float64) int64 {
	if v < 0 {
		return -int64(math.Floor(-v + 0.5))
	}
	return int64(math.Floor(v + 0.5))
}

// Minor returns the amount in minor units.
func (m Money) Minor() int64 { return m.minor }

// Currency returns the ISO currency code.
func (m Money) Currency() string { return normCurrency(m.currency) }

// Float64 converts to a decimal float for legacy boundaries.
func (m Money) Float64() float64 { return float64(m.minor) / 100 }

// IsZero reports a zero amount.
func (m Money) IsZero() bool { return m.minor == 0 }

// Add returns m + o.
func (m Money) Add(o Money) (Money, error) {
	if m.Currency() != o.Currency() {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{minor: m.minor + o.minor, currency: m.Currency()}, nil
}

// Sub returns m - o.
func (m Money) Sub(o Money) (Money, error) {
	if m.Currency() != o.Currency() {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{minor: m.minor - o.minor, currency: m.Currency()}, nil
}

// Mul returns m × n.
func (m Money) Mul(n int64) Money { return Money{minor: m.minor * n, currency: m.Currency()} }

// MulRate returns m × rate rounded to the minor unit (fees, tax, discounts).
func (m Money) MulRate(rate float64) Money {
	return Money{minor: roundHalfAway(float64(m.minor) * rate), currency: m.Currency()}
}

// DivInt splits m into n equal parts rounded to the minor unit (e.g. a line
// discount per unit). n must be > 0.
func (m Money) DivInt(n int64) Money {
	if n <= 0 {
		return Money{currency: m.Currency()}
	}
	return Money{minor: roundHalfAway(float64(m.minor) / float64(n)), currency: m.Currency()}
}

// Allocate splits m over n parts so the parts add up exactly to m (the
// remainder goes to the first parts).
func (m Money) Allocate(n int) []Money {
	if n <= 0 {
		return nil
	}
	base, rem := m.minor/int64(n), m.minor%int64(n)
	out := make([]Money, n)
	for i := range out {
		v := base
		if int64(i) < abs64(rem) {
			if rem > 0 {
				v++
			} else {
				v--
			}
		}
		out[i] = Money{minor: v, currency: m.Currency()}
	}
	return out
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// Max0 returns m, or zero when m is negative.
func (m Money) Max0() Money {
	if m.minor < 0 {
		return Money{currency: m.Currency()}
	}
	return m
}

// String renders the amount, e.g. "IDR 15000.00".
func (m Money) String() string {
	sign := ""
	v := m.minor
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s %s%d.%02d", m.Currency(), sign, v/100, v%100)
}
