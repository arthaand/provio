package shared

import (
	"errors"
	"testing"
)

func TestMoneyArithmeticIsExact(t *testing.T) {
	// 0.1 + 0.2 is not 0.3 in float64; it is in Money.
	a, b := MoneyFromFloat(0.1, "IDR"), MoneyFromFloat(0.2, "")
	sum, err := a.Add(b)
	if err != nil || sum.Minor() != 30 || sum.Float64() != 0.3 {
		t.Fatalf("sum = %v %v", sum, err)
	}
	if _, err := a.Add(NewMoney(1, "USD")); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatal("currency mismatch not detected")
	}
	if got := MoneyFromFloat(159000, "IDR").MulRate(0.11).Minor(); got != 1749000 {
		t.Fatalf("11%% of 159000 = %d minor", got)
	}
	if got := MoneyFromFloat(-2.345, "IDR").Minor(); got != -235 {
		t.Fatalf("half away from zero: %d", got)
	}
	if got := MoneyFromFloat(100, "IDR").DivInt(3).Minor(); got != 3333 {
		t.Fatalf("div: %d", got)
	}
}

func TestMoneyAllocateAddsUp(t *testing.T) {
	parts := MoneyFromFloat(100, "IDR").Allocate(3)
	var total int64
	for _, p := range parts {
		total += p.Minor()
	}
	if total != 10000 || parts[0].Minor() != 3334 || parts[2].Minor() != 3333 {
		t.Fatalf("parts %v", parts)
	}
	neg := NewMoney(-10, "IDR").Allocate(3)
	if neg[0].Minor()+neg[1].Minor()+neg[2].Minor() != -10 {
		t.Fatalf("negative allocate %v", neg)
	}
	if MoneyFromFloat(-5, "IDR").Max0().Minor() != 0 || NewMoney(150025, "idr").String() != "IDR 1500.25" {
		t.Fatal("max0/string")
	}
}
