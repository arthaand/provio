package chatmod

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	CategorySensitiveCredentials = "sensitive_credentials"
	CategoryContactInfo          = "contact_info"

	BlockedCredentialMsg = "Pesan tidak dapat dikirim: demi keamanan akun, dilarang mencantumkan atau meminta OTP, PIN, maupun password di chat."
	BlockedPhoneMsg      = "Pesan tidak dapat dikirim: dilarang mencantumkan nomor telepon atau WhatsApp di chat."
)

// builtInCredentialFilter guarantees OTP, PIN, and Password words/phrases are ALWAYS blocked
// (including leetspeak like "0tp", "p1n", "p@ssw0rd", "p455w0rd", and spaced/dotted variants
// like "o.t.p", "p i n", "p a s s w o r d") even before or without a database reload.
var builtInCredentialFilter = NewFilter([]RuleWord{
	{Word: "otp", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "otpnya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "kode otp", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kode verifikasi", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kode verifikasinya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kode rahasia", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kode autentikasi", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "one time password", Language: "en", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "verification code", Language: "en", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "security code", Language: "en", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "auth code", Language: "en", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},

	{Word: "pin", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "pinnya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "kode pin", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "nomor pin", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "pin atm", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "pin saldo", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "pin transaksi", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "pin akun", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},

	{Word: "password", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "passwords", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "passwordnya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "pasword", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "paswordnya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "passwd", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "paswd", Language: "id", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "passcode", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "passphrase", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "pwd", Language: "en", Category: CategorySensitiveCredentials, MatchType: "word", Action: ActionBlock, Severity: 3},
	{Word: "kata sandi", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kata sandinya", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "sandi akun", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "sandi login", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
	{Word: "kode sandi", Language: "id", Category: CategorySensitiveCredentials, MatchType: "phrase", Action: ActionBlock, Severity: 3},
})

var (
	// Safe patterns stripped before phone scanning so legitimate product UUID links and Rupiah amounts never false-positive.
	uuidPattern   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	rupiahPattern = regexp.MustCompile(`(?i)\b(?:rp|idr)\.?\s*\d{1,3}(?:[.,]\d{3})+(?:[.,]\d{1,2})?\b`)

	// Direct WhatsApp / tel: deep links
	phoneDeepLinkRe = regexp.MustCompile(`(?i)(?:wa\.me/|api\.whatsapp\.com/send\?[^\s]*phone=|tel:)\+?[0-9oO][0-9oOiIlL\s.\-()]{6,20}`)

	// Explicit phone context label followed by 8..15 digits ("no hp: 81234567", "wa 0812...", "telp: 55512345")
	phoneCueRe = regexp.MustCompile(`(?i)\b(?:no\.?\s*hp|nomor\s*hp|nomer\s*hp|no\.?\s*wa|nomor\s*wa|nomer\s*wa|no\.?\s*telp|nomor\s*telepon|nomer\s*telepon|whatsapp|telp|tlp|telepon|phone|handphone)\b[\s:=\-]*\+?\(?\d[\d\s.\-()]{6,18}\d`)

	// Pure digit & separator span (never swallows adjacent words like "halo" or "lagi")
	purePhoneSpanRe = regexp.MustCompile(`(?:\+\s*)?\(?\d[\d\s.\-()]{6,28}\d`)

	wordTokenRe = regexp.MustCompile(`[\p{L}\p{N}]+`)
)

var spokenDigits = map[string]rune{
	"nol":      '0',
	"kosong":   '0',
	"zero":     '0',
	"oh":       '0',
	"satu":     '1',
	"one":      '1',
	"dua":      '2',
	"two":      '2',
	"tiga":     '3',
	"three":    '3',
	"empat":    '4',
	"four":     '4',
	"lima":     '5',
	"five":     '5',
	"enam":     '6',
	"six":      '6',
	"tujuh":    '7',
	"seven":    '7',
	"delapan":  '8',
	"eight":    '8',
	"sembilan": '9',
	"nine":     '9',
}

// CheckSensitiveContent rejects any chat text containing OTP, PIN, Password, or Phone Numbers.
func CheckSensitiveContent(content string) *ModerationError {
	if strings.TrimSpace(content) == "" {
		return nil
	}

	if hits := builtInCredentialFilter.Find(content); len(hits) > 0 {
		return &ModerationError{
			Kind:     ModerationBlocked,
			Code:     "BLOCKED_CREDENTIAL",
			Category: CategorySensitiveCredentials,
			Message:  BlockedCredentialMsg,
		}
	}

	if ContainsPhoneNumber(content) {
		return &ModerationError{
			Kind:     ModerationBlocked,
			Code:     "BLOCKED_PHONE_NUMBER",
			Category: CategoryContactInfo,
			Message:  BlockedPhoneMsg,
		}
	}

	return nil
}

// ContainsPhoneNumber detects Indonesian & international phone numbers, including spaced,
// dashed, dotted, lookalike-letter ("o812...", "08l2..."), and spoken-word ("nol delapan satu dua...") obfuscations.
func ContainsPhoneNumber(content string) bool {
	if phoneDeepLinkRe.MatchString(content) {
		return true
	}

	cleaned := uuidPattern.ReplaceAllString(content, " ")
	cleaned = rupiahPattern.ReplaceAllString(cleaned, " ")

	if phoneCueRe.MatchString(cleaned) {
		return true
	}

	// Pass 1: Pure numeric + separator spans (handles "+62 812-3456-7890", "081234567890", "0 8 1 2 3 4 5 6 7 8", "📞081234567890")
	matches := purePhoneSpanRe.FindAllStringIndex(cleaned, -1)
	for _, m := range matches {
		if m[0] > 0 {
			prev, _ := utf8.DecodeLastRuneInString(cleaned[:m[0]])
			if unicode.IsLetter(prev) || unicode.IsDigit(prev) {
				continue
			}
		}
		if m[1] < len(cleaned) {
			next, _ := utf8.DecodeRuneInString(cleaned[m[1]:])
			if unicode.IsLetter(next) || unicode.IsDigit(next) {
				continue
			}
		}
		if isLikelyPhoneSpan(cleaned[m[0]:m[1]]) {
			return true
		}
	}

	// Pass 2: Lookalike letter-digit obfuscations ("o81234567890", "O812-3456-789o", "o812 3456 7890")
	if hasLookalikePhoneTokens(cleaned) {
		return true
	}

	// Pass 3: Spoken digit words ("nol delapan satu dua tiga empat lima enam tujuh delapan")
	return hasSpokenPhoneNumber(cleaned)
}

func hasLookalikePhoneTokens(cleaned string) bool {
	fields := strings.Fields(cleaned)
	var active []string

	flush := func() bool {
		if len(active) == 0 {
			return false
		}
		joined := strings.Join(active, " ")
		active = active[:0]
		return isLikelyPhoneSpan(joined)
	}

	for _, f := range fields {
		tok := strings.Trim(f, ",;:!?\"'[]{}<>")
		if isLookalikeDigitChunk(tok) {
			active = append(active, tok)
			if isLikelyPhoneSpan(strings.Join(active, " ")) {
				return true
			}
			continue
		}
		if flush() {
			return true
		}
	}
	return flush()
}

func isLookalikeDigitChunk(tok string) bool {
	if tok == "" {
		return false
	}
	realDigits := 0
	lookalikes := 0
	for _, r := range tok {
		switch {
		case r >= '0' && r <= '9':
			realDigits++
		case r == 'o' || r == 'O' || r == 'i' || r == 'I' || r == 'l' || r == 'L':
			lookalikes++
		case r == '+' || r == '-' || r == '.' || r == '(' || r == ')':
			// allowed separators
		default:
			return false
		}
	}
	// Either contains at least one real digit, or is a single lookalike digit ("o" in "o 8 1 2...")
	return realDigits > 0 || lookalikes == 1
}

func isLikelyPhoneSpan(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	hasPlus := strings.HasPrefix(trimmed, "+")

	var digits strings.Builder
	realDigits := 0
	lookalikes := 0
	dotCount := 0
	for _, r := range trimmed {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
			realDigits++
		case r == 'o' || r == 'O':
			digits.WriteByte('0')
			lookalikes++
		case r == 'i' || r == 'I' || r == 'l' || r == 'L':
			digits.WriteByte('1')
			lookalikes++
		case r == '.':
			dotCount++
		}
	}

	d := digits.String()
	n := len(d)
	if n < 8 || n > 15 || realDigits < 6 || lookalikes > 4 {
		return false
	}

	// Exclude pure thousand-grouped currency numbers without phone prefix like "1.250.000.000"
	if !hasPlus && dotCount >= 2 && strings.HasSuffix(trimmed, ".000") && !strings.HasPrefix(d, "08") && !strings.HasPrefix(d, "628") {
		return false
	}

	// 1. Explicit international '+' prefix (+62812..., +65 9123 4567, +1 555-234-5678)
	if hasPlus && d[0] >= '1' && d[0] <= '9' && n >= 8 && n <= 15 {
		return true
	}

	// 2. Indonesian mobile with 08 or 628 prefix (0812-3456-7890, 6281234567890, 0 8 1 2 3 4 5 6 7 8)
	if strings.HasPrefix(d, "08") && n >= 9 && n <= 14 {
		return true
	}
	if strings.HasPrefix(d, "628") && n >= 10 && n <= 15 {
		return true
	}

	// 3. Bare Indonesian mobile omitting leading 0/62 (e.g. "812-3456-7890", "81234567890")
	if n >= 9 && n <= 13 && d[0] == '8' && d[1] >= '1' && d[1] <= '9' {
		return true
	}

	// 4. Indonesian landline with area code 02x..07x, 09x (e.g. "(021) 555-1234", "022 7312345", "62215551234")
	if n >= 8 && n <= 13 && d[0] == '0' && d[1] >= '2' && d[1] <= '9' {
		return true
	}
	if n >= 9 && n <= 14 && strings.HasPrefix(d, "62") && d[2] >= '2' && d[2] <= '9' {
		return true
	}

	return false
}

func hasSpokenPhoneNumber(text string) bool {
	tokens := wordTokenRe.FindAllString(strings.ToLower(text), -1)
	var seq strings.Builder
	hasPlus := false

	checkSeq := func() bool {
		d := seq.String()
		if len(d) < 8 {
			return false
		}
		if hasPlus || strings.HasPrefix(d, "08") || strings.HasPrefix(d, "628") || (d[0] == '8' && d[1] >= '1' && d[1] <= '9') || (d[0] == '0' && d[1] >= '2' && d[1] <= '9') {
			return true
		}
		return len(d) >= 9
	}

	for _, tok := range tokens {
		if tok == "plus" && seq.Len() == 0 {
			hasPlus = true
			continue
		}
		if digit, ok := spokenDigits[tok]; ok {
			seq.WriteRune(digit)
			if seq.Len() >= 8 && checkSeq() {
				return true
			}
			continue
		}
		allDigits := len(tok) <= 4
		for _, r := range tok {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			seq.WriteString(tok)
			if seq.Len() >= 8 && checkSeq() {
				return true
			}
			continue
		}

		if checkSeq() {
			return true
		}
		seq.Reset()
		hasPlus = false
	}
	return checkSeq()
}
