// Package chatmod enforces the banned-word dictionary and anti-spam limits on PROViO support chat.
// It is ported from Loopa engagement-service/moderation (filter, sensitive-content and moderator).
//
// The dictionary is persisted in PostgreSQL (backoffice.banned_words, backoffice.moderation_categories,
// backoffice.moderation_settings) and compiled into an immutable in-memory structure so moderating a
// chat message takes microseconds with no database round trip.
package chatmod

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ActionMask  = "mask"
	ActionBlock = "block"
)

// RuleWord is one compiled banned word or phrase.
type RuleWord struct {
	Word      string `json:"word"`
	Language  string `json:"language"`
	Category  string `json:"category"`
	MatchType string `json:"matchType"`
	Action    string `json:"action"`
	Severity  int    `json:"severity"`
}

// Hit is a banned entry found in a text, with the byte span it covers.
type Hit struct {
	Entry      *RuleWord
	Start, End int
}

// Filter is an immutable, compiled dictionary.
type Filter struct {
	words   map[string]*RuleWord
	phrases map[string][]compiledPhrase // keyed by the phrase's first normalized token
}

type compiledPhrase struct {
	tokens []string
	entry  *RuleWord
}

// tokenRe matches words (including in-word leetspeak symbols '@' and '$'), keeping inner apostrophes ("i'll").
var tokenRe = regexp.MustCompile(`[\p{L}\p{N}@$]+(?:['’][\p{L}\p{N}@$]+)*`)

// leet maps look-alike digits and symbols back to letters ("4nj1ng" -> "anjing", "$l0t" -> "slot").
var leet = map[rune]rune{
	'0': 'o',
	'1': 'i',
	'3': 'e',
	'4': 'a',
	'5': 's',
	'7': 't',
	'8': 'b',
	'@': 'a',
	'$': 's',
}

// normalize lower-cases a token, undoes leetspeak, drops apostrophes and collapses runs of
// 3+ identical characters to one ("anjiiing" -> "anjing", "fuuuck" -> "fuck"). Double letters
// are kept because they are often legitimate ("free", "maaf").
func normalize(token string) string {
	runes := make([]rune, 0, len(token))
	for _, r := range strings.ToLower(token) {
		if r == '\'' || r == '’' {
			continue
		}
		if m, ok := leet[r]; ok {
			r = m
		}
		runes = append(runes, r)
	}
	var b strings.Builder
	for i := 0; i < len(runes); {
		j := i
		for j < len(runes) && runes[j] == runes[i] {
			j++
		}
		if j-i >= 3 {
			b.WriteRune(runes[i])
		} else {
			b.WriteString(string(runes[i:j]))
		}
		i = j
	}
	return b.String()
}

// NewFilter compiles the dictionary; invalid or empty entries are skipped.
func NewFilter(rules []RuleWord) *Filter {
	f := &Filter{words: map[string]*RuleWord{}, phrases: map[string][]compiledPhrase{}}
	for i := range rules {
		rule := rules[i]
		if rule.Action != ActionMask && rule.Action != ActionBlock {
			continue
		}
		var tokens []string
		for _, t := range tokenRe.FindAllString(rule.Word, -1) {
			if n := normalize(t); n != "" {
				tokens = append(tokens, n)
			}
		}
		switch len(tokens) {
		case 0:
			continue
		case 1:
			if existing, ok := f.words[tokens[0]]; !ok || stricter(&rule, existing) {
				f.words[tokens[0]] = &rule
			}
		default:
			f.phrases[tokens[0]] = append(f.phrases[tokens[0]], compiledPhrase{tokens: tokens, entry: &rule})
		}
	}
	return f
}

// stricter reports whether a should win over b when both match the same text.
func stricter(a, b *RuleWord) bool {
	if a.Action != b.Action {
		return a.Action == ActionBlock
	}
	return a.Severity > b.Severity
}

// Size is the number of compiled words and phrases.
func (f *Filter) Size() int {
	n := len(f.words)
	for _, p := range f.phrases {
		n += len(p)
	}
	return n
}

type token struct {
	norm       string
	start, end int
}

// Find returns every banned word, phrase or spaced/dotted-out word ("a n j i n g", "k.o.n.t.o.l") in text.
func (f *Filter) Find(text string) []Hit {
	if f == nil || text == "" {
		return nil
	}
	idx := tokenRe.FindAllStringIndex(text, -1)
	tokens := make([]token, 0, len(idx))
	for _, m := range idx {
		if n := normalize(text[m[0]:m[1]]); n != "" {
			tokens = append(tokens, token{norm: n, start: m[0], end: m[1]})
		}
	}

	var hits []Hit
	for i, t := range tokens {
		if e, ok := f.words[t.norm]; ok {
			hits = append(hits, Hit{Entry: e, Start: t.start, End: t.end})
		}
		for _, p := range f.phrases[t.norm] {
			if i+len(p.tokens) > len(tokens) {
				continue
			}
			match := true
			for k, pt := range p.tokens {
				if tokens[i+k].norm != pt {
					match = false
					break
				}
			}
			if match {
				hits = append(hits, Hit{Entry: p.entry, Start: t.start, End: tokens[i+len(p.tokens)-1].end})
			}
		}
	}

	// Letters spaced or dotted apart to dodge the filter: "a n j i n g", "k.o.n.t.o.l".
	for i := 0; i < len(tokens); {
		j := i
		var joined strings.Builder
		for j < len(tokens) && utf8.RuneCountInString(tokens[j].norm) == 1 && unicode.IsLetter([]rune(tokens[j].norm)[0]) {
			joined.WriteString(tokens[j].norm)
			j++
		}
		if j-i >= 3 {
			if e, ok := f.words[normalize(joined.String())]; ok {
				hits = append(hits, Hit{Entry: e, Start: tokens[i].start, End: tokens[j-1].end})
			}
		}
		if j == i {
			j++
		}
		i = j
	}
	return hits
}

// Mask replaces the letters/digits of each hit with '*', keeping the first character readable
// ("anjing" -> "a*****"); punctuation and spacing are left untouched.
func Mask(text string, hits []Hit) string {
	if len(hits) == 0 {
		return text
	}
	out := make([]rune, 0, len(text))
	inHit := func(pos int) (bool, bool) {
		for _, h := range hits {
			if pos >= h.Start && pos < h.End {
				return true, pos == h.Start
			}
		}
		return false, false
	}
	for pos, r := range text {
		covered, first := inHit(pos)
		if covered && !first && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			out = append(out, '*')
			continue
		}
		out = append(out, r)
	}
	return string(out)
}
