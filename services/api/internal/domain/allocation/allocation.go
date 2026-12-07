// Package allocation calculates how the allocatable stock of one SKU is split
// between sales channels. It is pure domain logic: no I/O, no provider types.
//
// Stok yang dapat dialokasikan = Physical - Reserved - SafetyStock (minimum 0).
// Total alokasi tidak boleh melebihi stok yang dapat dialokasikan. Kondisi itu
// ditolak, bukan diratakan secara diam-diam.
package allocation

import (
	"errors"
	"fmt"
)

type Mode string

const (
	ModeFixed   Mode = "FIXED"   // Value is a number of units.
	ModePercent Mode = "PERCENT" // Value is 0..100 of the allocatable stock.
)

var (
	ErrInvalidSnapshot  = errors.New("allocation: invalid stock snapshot")
	ErrInvalidRule      = errors.New("allocation: invalid rule")
	ErrDuplicateChannel = errors.New("allocation: duplicate channel rule")
	ErrPercentExceeded  = errors.New("allocation: percentage rules exceed 100")
	ErrMinimumNotMet    = errors.New("allocation: channel allocation below minimum")
	ErrOverAllocation   = errors.New("allocation: total allocation exceeds allocatable stock")
)

// Snapshot is the observed stock state of one SKU at one warehouse.
type Snapshot struct {
	Physical    int
	Reserved    int
	SafetyStock int
}

// Allocatable returns Physical - Reserved - SafetyStock, floored at zero.
func (s Snapshot) Allocatable() (int, error) {
	if s.Physical < 0 || s.Reserved < 0 || s.SafetyStock < 0 {
		return 0, ErrInvalidSnapshot
	}
	avail := s.Physical - s.Reserved - s.SafetyStock
	if avail < 0 {
		return 0, nil
	}
	return avail, nil
}

// Rule describes how much one channel may receive.
type Rule struct {
	Channel string
	Mode    Mode
	Value   int  // FIXED: units. PERCENT: percentage of allocatable stock.
	Min     int  // 0 means no minimum.
	Max     *int // nil means no cap.
}

// Result is the outcome of Compute.
type Result struct {
	Allocatable int
	Allocations map[string]int
	Total       int
	Unallocated int
}

// Compute applies the rules to the snapshot in the order given.
func Compute(snap Snapshot, rules []Rule) (Result, error) {
	avail, err := snap.Allocatable()
	if err != nil {
		return Result{}, err
	}
	if err := validateRules(rules); err != nil {
		return Result{}, err
	}

	res := Result{
		Allocatable: avail,
		Allocations: make(map[string]int, len(rules)),
	}

	for _, r := range rules {
		amount := r.Value
		if r.Mode == ModePercent {
			amount = avail * r.Value / 100 // floor: never allocate more than the percentage
		}
		if r.Max != nil && amount > *r.Max {
			amount = *r.Max
		}
		if amount < r.Min {
			return Result{}, fmt.Errorf("%w: channel %s gets %d, minimum %d",
				ErrMinimumNotMet, r.Channel, amount, r.Min)
		}
		res.Allocations[r.Channel] = amount
		res.Total += amount
	}

	if res.Total > avail {
		return Result{}, fmt.Errorf("%w: total %d, allocatable %d",
			ErrOverAllocation, res.Total, avail)
	}
	res.Unallocated = avail - res.Total
	return res, nil
}

func validateRules(rules []Rule) error {
	seen := make(map[string]struct{}, len(rules))
	percentSum := 0

	for _, r := range rules {
		if r.Channel == "" {
			return fmt.Errorf("%w: channel is required", ErrInvalidRule)
		}
		if _, dup := seen[r.Channel]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateChannel, r.Channel)
		}
		seen[r.Channel] = struct{}{}

		switch r.Mode {
		case ModeFixed:
			if r.Value < 0 {
				return fmt.Errorf("%w: %s fixed value must be >= 0", ErrInvalidRule, r.Channel)
			}
		case ModePercent:
			if r.Value < 0 || r.Value > 100 {
				return fmt.Errorf("%w: %s percent must be within 0..100", ErrInvalidRule, r.Channel)
			}
			percentSum += r.Value
		default:
			return fmt.Errorf("%w: %s unknown mode %q", ErrInvalidRule, r.Channel, r.Mode)
		}

		if r.Min < 0 {
			return fmt.Errorf("%w: %s minimum must be >= 0", ErrInvalidRule, r.Channel)
		}
		if r.Max != nil && (*r.Max < 0 || *r.Max < r.Min) {
			return fmt.Errorf("%w: %s maximum must be >= 0 and >= minimum", ErrInvalidRule, r.Channel)
		}
	}

	if percentSum > 100 {
		return fmt.Errorf("%w: sum is %d", ErrPercentExceeded, percentSum)
	}
	return nil
}

// Effective returns the quantities to publish to channels when stock may have
// dropped below the configured allocation. Rules are validated as in Compute,
// but instead of rejecting an over-allocation every channel is scaled down
// proportionally (floor), so the published total never exceeds the allocatable
// stock. Use Compute to validate configuration and Effective to publish.
func Effective(snap Snapshot, rules []Rule) (Result, bool, error) {
	avail, err := snap.Allocatable()
	if err != nil {
		return Result{}, false, err
	}
	if err := validateRules(rules); err != nil {
		return Result{}, false, err
	}
	raw := make(map[string]int, len(rules))
	total := 0
	for _, r := range rules {
		amount := r.Value
		if r.Mode == ModePercent {
			amount = avail * r.Value / 100
		}
		if r.Max != nil && amount > *r.Max {
			amount = *r.Max
		}
		raw[r.Channel] = amount
		total += amount
	}
	res := Result{Allocatable: avail, Allocations: raw, Total: total}
	scaled := false
	if total > avail {
		scaled = true
		res.Allocations = make(map[string]int, len(raw))
		res.Total = 0
		for ch, amount := range raw {
			q := amount * avail / total
			res.Allocations[ch] = q
			res.Total += q
		}
	}
	res.Unallocated = avail - res.Total
	return res, scaled, nil
}
