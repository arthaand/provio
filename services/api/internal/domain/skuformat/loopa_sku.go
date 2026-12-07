// Package skuformat implements Loopa's canonical SKU Induk (Parent SKU) and
// SKU Variasi (Variant SKU) formatting rules for SENTRIX Central Product Master.
//
// Format Specification (aligned 1:1 with Loopa Seller Center & catalog-service):
//   - Category Code : 5 uppercase letters A–Z derived from category/product words
//                     (e.g. "Kemeja" -> "KEMEJ", "Fashion Pria" -> "FASPR", "Apparel" -> "APPAR").
//   - SKU Induk     : SKU-{CAT5}{SUFFIX} where SUFFIX is 5–16 chars of [A-Z0-9]
//                     (default generated length: 5, e.g. "SKU-KEMEJ7K2QA").
//   - SKU Variasi   :
//       * Non-variant product : identical to SKU Induk ("SKU-KEMEJ7K2QA").
//       * Variant product     : {SKU_INDUK}-{OPT1}-{OPT2} where each variation option
//                               contributes up to 3 uppercase [A-Z0-9] characters
//                               (e.g. "Hitam, XL" -> "SKU-KEMEJ7K2QA-HIT-XL").
package skuformat

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"
)

const (
	CategoryCodeLen    = 5
	DefaultSuffixLen   = 5
	MinSuffixLen       = 5
	MaxSuffixLen       = 16
	alnumAlphabet      = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

var (
	parentSKURegex = regexp.MustCompile(`^SKU-[A-Z]{5}[A-Z0-9]{5,16}$`)
	optionSplitter = regexp.MustCompile(`[,/|;·]+`)
	sizePrefixRe   = regexp.MustCompile(`^(?i)(size|ukuran|uk\.?|warna|color|colour|motif|model|variasi|tipe)\s*[:#-]?\s*(.+)$`)
)

var genericCategories = map[string]bool{
	"":              true,
	"GENERAL":       true,
	"UNCATEGORIZED": true,
	"MARKETPLACE":   true,
	"SHOPEE":        true,
	"LOOPA":         true,
	"DEFAULT":       true,
	"OTHER":         true,
	"LAINNYA":       true,
}

// IsValidParentSKU reports whether sku strictly follows Loopa's SKU Induk format:
// SKU-{5 uppercase letters A-Z}{5..16 uppercase A-Z0-9}, e.g. SKU-KEMEJ7K2QA.
func IsValidParentSKU(sku string) bool {
	return parentSKURegex.MatchString(strings.TrimSpace(sku))
}

// ParentSKUCategoryCode extracts the 5-letter category code from a valid Loopa SKU Induk
// (e.g. "SKU-CASHP7K2QA" -> "CASHP"), returning "" when invalid.
func ParentSKUCategoryCode(sku string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(sku))
	if !IsValidParentSKU(trimmed) {
		return ""
	}
	return trimmed[4:9]
}

// IsValidVariantSKU reports whether sku is a valid Loopa SKU Variasi for parentSKU
// (either equal to parentSKU for non-variant products, or prefixed with parentSKU+"-").
func IsValidVariantSKU(sku, parentSKU string) bool {
	sku = strings.TrimSpace(sku)
	parentSKU = strings.TrimSpace(parentSKU)
	if !IsValidParentSKU(parentSKU) || sku == "" || len(sku) > 100 {
		return false
	}
	if sku == parentSKU {
		return true
	}
	if !strings.HasPrefix(sku, parentSKU+"-") {
		return false
	}
	rest := sku[len(parentSKU)+1:]
	if rest == "" {
		return false
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		if !isUpper && !isDigit && c != '-' {
			return false
		}
	}
	return !strings.HasPrefix(rest, "-") && !strings.HasSuffix(rest, "-") && !strings.Contains(rest, "--")
}

// CategoryCode computes Loopa's 5-letter A–Z category code from category name,
// falling back to productName when category is empty or generic.
func CategoryCode(category, fallbackProductName string) string {
	catClean := strings.TrimSpace(category)
	if len(catClean) == CategoryCodeLen && isAllUpperAlpha(catClean) {
		return catClean
	}
	words := alphaWords(catClean)
	if len(words) == 0 || (len(words) == 1 && genericCategories[words[0]]) {
		if fallbackWords := alphaWords(fallbackProductName); len(fallbackWords) > 0 {
			words = fallbackWords
		}
	}
	if len(words) == 0 {
		return "PRDCT"
	}
	return buildFiveLetterCode(words)
}

// RandomSuffix generates n random characters from A–Z and 0–9.
func RandomSuffix(n int) string {
	if n < MinSuffixLen {
		n = DefaultSuffixLen
	}
	if n > MaxSuffixLen {
		n = MaxSuffixLen
	}
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		b.WriteByte(alnumAlphabet[int(raw[i])%len(alnumAlphabet)])
	}
	return b.String()
}

// DeterministicSuffix generates a repeatable n-character [A-Z0-9] suffix from seed.
func DeterministicSuffix(seed string, n int) string {
	if n < MinSuffixLen {
		n = DefaultSuffixLen
	}
	if n > MaxSuffixLen {
		n = MaxSuffixLen
	}
	sum := sha256.Sum256([]byte(seed))
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		val := binary.BigEndian.Uint16(sum[i*2 : i*2+2])
		b.WriteByte(alnumAlphabet[int(val)%len(alnumAlphabet)])
	}
	return b.String()
}

// NormalizeOrBuildParentSKU validates an existing SKU Induk or builds a canonical
// Loopa SKU Induk (SKU-{CAT5}{SUFFIX}) that satisfies uniqueness via isTaken.
func NormalizeOrBuildParentSKU(rawSKU, category, productName, seed string, isTaken func(string) bool) string {
	trimmed := strings.ToUpper(strings.TrimSpace(rawSKU))
	if IsValidParentSKU(trimmed) && (isTaken == nil || !isTaken(trimmed)) {
		return trimmed
	}
	return BuildParentSKUForCategoryCode(rawSKU, "", category, productName, seed, isTaken)
}

// BuildParentSKUForCategoryCode builds or updates a Loopa SKU Induk using Loopa's authoritative
// 5-letter subcategory/category code (exactCode). If rawSKU had a mismatched category code
// (such as legacy "SKU-APPAR..." for a Casing HP product), it replaces the prefix with "SKU-" + exactCode!
func BuildParentSKUForCategoryCode(rawSKU, exactCode, fallbackCategory, productName, seed string, isTaken func(string) bool) string {
	trimmed := strings.ToUpper(strings.TrimSpace(rawSKU))
	catCode := strings.ToUpper(strings.TrimSpace(exactCode))
	if len(catCode) != CategoryCodeLen || !isAllUpperAlpha(catCode) {
		catCode = CategoryCode(fallbackCategory, productName)
	}
	prefix := "SKU-" + catCode

	if IsValidParentSKU(trimmed) && ParentSKUCategoryCode(trimmed) == catCode && (isTaken == nil || !isTaken(trimmed)) {
		return trimmed
	}

	var suffix string
	if strings.HasPrefix(trimmed, prefix) {
		candSuffix := cleanAlnum(trimmed[len(prefix):])
		if len(candSuffix) >= MinSuffixLen && len(candSuffix) <= MaxSuffixLen {
			suffix = candSuffix
		}
	} else if IsValidParentSKU(trimmed) {
		// Preserve valid suffix when upgrading from an outdated category prefix (e.g. SKU-APPAR7K2QA -> SKU-CASHP7K2QA)
		candSuffix := cleanAlnum(trimmed[9:])
		if len(candSuffix) >= MinSuffixLen && len(candSuffix) <= MaxSuffixLen {
			suffix = candSuffix
		}
	}
	if suffix == "" && trimmed != "" && !strings.HasPrefix(trimmed, "SHP-") && !strings.HasPrefix(trimmed, "LP-") && !strings.HasPrefix(trimmed, "SKU-") {
		cleaned := cleanAlnum(trimmed)
		if len(cleaned) >= MinSuffixLen && len(cleaned) <= MaxSuffixLen {
			suffix = cleaned
		}
	}
	if suffix == "" {
		if strings.TrimSpace(seed) != "" {
			suffix = DeterministicSuffix(seed, DefaultSuffixLen)
		} else {
			suffix = RandomSuffix(DefaultSuffixLen)
		}
	}

	candidate := prefix + suffix
	if isTaken == nil || !isTaken(candidate) {
		return candidate
	}

	for attempt := 1; attempt <= 200; attempt++ {
		nextSeed := fmt.Sprintf("%s#%s#%d", seed, trimmed, attempt)
		cand := prefix + DeterministicSuffix(nextSeed, DefaultSuffixLen)
		if !isTaken(cand) {
			return cand
		}
	}
	return prefix + RandomSuffix(8)
}

// BuildVariantSKU generates a canonical Loopa SKU Variasi from parentSKU and variationName.
//   - Single / Default non-variant product -> parentSKU (e.g. "SKU-KEMEJ7K2QA")
//   - Variant product ("Hitam, XL")        -> "SKU-KEMEJ7K2QA-HIT-XL"
func BuildVariantSKU(parentSKU, variationName string, hasMultipleVariants bool, isTaken func(string) bool) string {
	parentSKU = strings.ToUpper(strings.TrimSpace(parentSKU))
	varClean := strings.TrimSpace(variationName)

	isDefault := varClean == "" ||
		strings.EqualFold(varClean, "Default") ||
		strings.EqualFold(varClean, "Standard") ||
		strings.EqualFold(varClean, "Single") ||
		varClean == "-"

	if !hasMultipleVariants && isDefault {
		if isTaken == nil || !isTaken(parentSKU) {
			return parentSKU
		}
	}

	parts := splitVariationOptions(varClean)
	var primaryTokens []string
	var expandedTokens []string
	for _, p := range parts {
		tPrimary := smartOptionToken(p)
		if tPrimary != "" {
			primaryTokens = append(primaryTokens, tPrimary)
		}
		tExpanded := optionTokenExpanded(p)
		if tExpanded != "" {
			expandedTokens = append(expandedTokens, tExpanded)
		}
	}

	var candidate string
	if len(primaryTokens) > 0 {
		candidate = truncateSKU(parentSKU + "-" + strings.Join(primaryTokens, "-"))
	} else if !hasMultipleVariants {
		candidate = parentSKU
	} else {
		candidate = parentSKU + "-V01"
	}

	if isTaken == nil || !isTaken(candidate) {
		return candidate
	}

	// Disambiguation 1: multi-word initials (e.g., "Biru Muda" -> BIMU vs "Biru Tua" -> BITU)
	if len(expandedTokens) > 0 {
		alt := truncateSKU(parentSKU + "-" + strings.Join(expandedTokens, "-"))
		if alt != candidate && !isTaken(alt) {
			return alt
		}
	}

	// Disambiguation 2: numeric sequence suffix (-02, -03, ...) under parentSKU
	base := candidate
	if base == parentSKU {
		base = parentSKU + "-V"
	}
	for n := 2; n <= 999; n++ {
		var seq string
		if strings.HasSuffix(base, "-V") {
			seq = fmt.Sprintf("%s%02d", base, n)
		} else {
			seq = truncateSKU(fmt.Sprintf("%s-%d", base, n))
		}
		if !isTaken(seq) {
			return seq
		}
	}
	return truncateSKU(parentSKU + "-" + RandomSuffix(5))
}

func splitVariationOptions(variation string) []string {
	rawParts := optionSplitter.Split(variation, -1)
	var out []string
	for _, p := range rawParts {
		p = strings.TrimSpace(p)
		if p == "" || strings.EqualFold(p, "Default") || strings.EqualFold(p, "Standard") {
			continue
		}
		if m := sizePrefixRe.FindStringSubmatch(p); len(m) == 3 {
			cleaned := strings.TrimSpace(m[2])
			if cleaned != "" {
				p = cleaned
			}
		}
		out = append(out, p)
	}
	return out
}

var deviceWordAbbrev = map[string]string{
	"IPHONE":    "IP",
	"SAMSUNG":   "SS",
	"XIAOMI":    "XM",
	"REDMI":     "RM",
	"OPPO":      "OP",
	"VIVO":      "VV",
	"REALME":    "RL",
	"INFINIX":   "IF",
	"PROMAX":    "PM",
	"PRO":       "PR",
	"PLUS":      "PL",
	"MAX":       "MX",
	"MINI":      "MN",
	"ULTRA":     "UL",
	"TYPEC":     "TC",
	"MICROUSB":  "MC",
	"MICRO":     "MC",
	"LIGHTNING": "LN",
}

func tokenizeAlphaNumWords(opt string) []string {
	upper := strings.ToUpper(opt)
	upper = strings.ReplaceAll(upper, "PRO MAX", "PROMAX")
	upper = strings.ReplaceAll(upper, "TYPE-C", "TYPEC")
	upper = strings.ReplaceAll(upper, "TYPE C", "TYPEC")
	upper = strings.ReplaceAll(upper, "MICRO USB", "MICROUSB")

	var raw []string
	var cur strings.Builder
	for i := 0; i < len(upper); i++ {
		c := upper[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			cur.WriteByte(c)
		} else if cur.Len() > 0 {
			raw = append(raw, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		raw = append(raw, cur.String())
	}
	return raw
}

// smartOptionToken builds clean, readable, collision-resistant uppercase codes for variant options:
//   - 1-word color/size: "Hitam" -> "HIT", "XL" -> "XL", "2XL" -> "2XL", "100W" -> "100W"
//   - 2-word color/style: "Biru Muda" -> "BIMU", "Black Purple" -> "BLPU", "01# Hitam" -> "01HI"
//   - Device models: "iPhone 13 Pro Max" -> "IP13PM", "iPhone 14 Plus" -> "IP14PL"
func smartOptionToken(opt string) string {
	words := tokenizeAlphaNumWords(opt)
	if len(words) == 0 {
		return ""
	}
	if len(words) == 1 {
		w := words[0]
		if abbr, ok := deviceWordAbbrev[w]; ok {
			return abbr
		}
		hasDigit := false
		for i := 0; i < len(w); i++ {
			if w[i] >= '0' && w[i] <= '9' {
				hasDigit = true
				break
			}
		}
		if hasDigit && len(w) <= 5 {
			return w
		}
		if len(w) > 3 {
			return w[:3]
		}
		return w
	}

	// Check if any word is a known device/connector token or pure number (e.g. "iPhone 13 Pro Max", "01 Hitam")
	hasModelOrNum := false
	for _, w := range words {
		if _, ok := deviceWordAbbrev[w]; ok {
			hasModelOrNum = true
			break
		}
		for i := 0; i < len(w); i++ {
			if w[i] >= '0' && w[i] <= '9' {
				hasModelOrNum = true
				break
			}
		}
	}

	if hasModelOrNum {
		var b strings.Builder
		for _, w := range words {
			if abbr, ok := deviceWordAbbrev[w]; ok {
				b.WriteString(abbr)
				continue
			}
			allDigits := true
			for i := 0; i < len(w); i++ {
				if w[i] < '0' || w[i] > '9' {
					allDigits = false
					break
				}
			}
			if allDigits {
				if len(w) > 3 {
					b.WriteString(w[:3])
				} else {
					b.WriteString(w)
				}
				continue
			}
			if len(w) >= 2 {
				b.WriteString(w[:2])
			} else {
				b.WriteString(w)
			}
			if b.Len() >= 6 {
				break
			}
		}
		res := b.String()
		if len(res) > 6 {
			return res[:6]
		}
		return res
	}

	// Standard 2+ word descriptor (e.g. "Biru Muda" -> "BIMU", "Black Purple" -> "BLPU", "Rose Gold" -> "ROGO")
	w1, w2 := words[0], words[1]
	p1 := w1
	if len(p1) > 2 {
		p1 = p1[:2]
	}
	p2 := w2
	if len(p2) > 2 {
		p2 = p2[:2]
	}
	if len(words) >= 3 {
		p3 := words[2]
		if len(p3) > 1 {
			p3 = p3[:1]
		}
		return p1 + p2 + p3
	}
	return p1 + p2
}

// optionTokenExpanded builds a 4-char disambiguator for multi-word options
// (e.g. "Biru Muda" -> "BIMU", "Biru Tua" -> "BITU").
func optionTokenExpanded(opt string) string {
	fields := strings.Fields(opt)
	if len(fields) >= 2 {
		w1 := cleanAlnum(fields[0])
		w2 := cleanAlnum(fields[1])
		if len(w1) >= 2 && len(w2) >= 2 {
			return w1[:2] + w2[:2]
		}
		if len(w1) >= 2 && len(w2) == 1 {
			return w1[:2] + w2
		}
	}
	s := cleanAlnum(opt)
	if len(s) > 4 {
		return s[:4]
	}
	return s
}

func cleanAlnum(s string) string {
	upper := strings.ToUpper(s)
	var b strings.Builder
	b.Grow(len(upper))
	for i := 0; i < len(upper); i++ {
		c := upper[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isAllUpperAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return len(s) > 0
}

func alphaWords(name string) []string {
	var words []string
	for _, f := range strings.Fields(strings.ToUpper(name)) {
		var b strings.Builder
		for i := 0; i < len(f); i++ {
			if f[i] >= 'A' && f[i] <= 'Z' {
				b.WriteByte(f[i])
			}
		}
		if b.Len() > 0 {
			words = append(words, b.String())
		}
	}
	return words
}

// buildFiveLetterCode mirrors Loopa catalog-service's baseCategoryCode word distribution.
func buildFiveLetterCode(words []string) string {
	var alloc []int
	switch n := len(words); {
	case n == 1:
		alloc = []int{5}
	case n == 2:
		alloc = []int{3, 2}
	case n == 3:
		alloc = []int{2, 2, 1}
	case n == 4:
		alloc = []int{2, 1, 1, 1}
	case n >= 5:
		alloc = []int{1, 1, 1, 1, 1}
	}

	used := make([]int, len(alloc))
	var code []byte
	for i, want := range alloc {
		take := min(want, len(words[i]))
		code = append(code, words[i][:take]...)
		used[i] = take
	}
	for i := range alloc {
		for len(code) < CategoryCodeLen && used[i] < len(words[i]) {
			code = append(code, words[i][used[i]])
			used[i]++
		}
	}
	for len(code) < CategoryCodeLen {
		code = append(code, 'X')
	}
	return string(code[:CategoryCodeLen])
}

func truncateSKU(s string) string {
	if len(s) <= 96 {
		return s
	}
	return strings.TrimRight(s[:96], "-")
}
