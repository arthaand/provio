package identity

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Feature switches a member can have turned off inside the modules they may use.
const (
	FeatureDashboard   = "dashboard"     // the executive dashboard (/dashboard)
	FeatureOrderProfit = "orders.profit" // the profit column and breakdown on /orders
	featureMenuPrefix  = "menu:"         // menu:/orders, menu:/purchase/cost, ...
	maxDeniedFeatures  = 300
)

var (
	ErrInvalidFeatures = errors.New("fitur tidak valid")
	menuFeaturePattern = regexp.MustCompile(`^menu:/[a-z0-9][a-z0-9/_-]{0,120}$`)
)

// MenuFeature is the switch of one sidebar menu, by its path.
func MenuFeature(path string) string { return featureMenuPrefix + path }

// NormalizeDeniedFeatures validates, dedupes and sorts the features turned off
// for a member. nil and empty both mean none.
func NormalizeDeniedFeatures(raw []string) ([]string, error) {
	if len(raw) > maxDeniedFeatures {
		return nil, fmt.Errorf("%w: maksimal %d", ErrInvalidFeatures, maxDeniedFeatures)
	}
	seen := map[string]bool{}
	for _, f := range raw {
		f = strings.TrimSpace(f)
		switch {
		case f == "":
			continue
		case f == FeatureDashboard || f == FeatureOrderProfit || menuFeaturePattern.MatchString(f):
			seen[f] = true
		default:
			return nil, fmt.Errorf("%w: %q", ErrInvalidFeatures, f)
		}
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	sort.Strings(out)
	return out, nil
}

// WithDeniedFeatures records the features turned off for the member. Owners
// keep every feature.
func (p Principal) WithDeniedFeatures(features []string) Principal {
	if p.IsOwner() {
		p.deniedFeatures = nil
		return p
	}
	norm, err := NormalizeDeniedFeatures(features)
	if err != nil {
		norm = nil
	}
	p.deniedFeatures = norm
	return p
}

// DeniedFeatures lists the features turned off for the member, for /api/v1/me.
func (p Principal) DeniedFeatures() []string {
	return append([]string{}, p.deniedFeatures...)
}

// CanUseFeature reports whether a feature is on for the member.
func (p Principal) CanUseFeature(feature string) bool {
	for _, f := range p.deniedFeatures {
		if f == feature {
			return false
		}
	}
	return true
}
