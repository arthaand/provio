package chatmod

import (
	"context"
	"errors"
	"testing"
)

var testRules = []RuleWord{
	{Word: "anjing", Language: "id", Category: "profanity", Action: ActionMask, Severity: 1},
	{Word: "goblok", Language: "id", Category: "insult", Action: ActionMask, Severity: 1},
	{Word: "ass", Language: "en", Category: "profanity", Action: ActionMask, Severity: 1},
	{Word: "fuck", Language: "en", Category: "profanity", Action: ActionMask, Severity: 1},
	{Word: "kontol", Language: "id", Category: "sexual", Action: ActionBlock, Severity: 3},
	{Word: "slot gacor", Language: "id", Category: "gambling", Action: ActionBlock, Severity: 3},
	{Word: "kirim kode otp", Language: "id", Category: "scam", Action: ActionBlock, Severity: 3},
	{Word: "i'll kill you", Language: "en", Category: "violence", Action: ActionBlock, Severity: 3},
}

var testCats = map[string]RuleCategory{
	"profanity": {Label: "kata-kata kasar", LabelEn: "profanity"},
	"insult":    {Label: "kata-kata hinaan", LabelEn: "insults"},
	"sexual":    {Label: "konten seksual", LabelEn: "sexual content"},
	"gambling":  {Label: "promosi judi online", LabelEn: "online gambling promotion"},
	"scam":      {Label: "indikasi penipuan", LabelEn: "signs of a scam"},
	"violence":  {Label: "ancaman kekerasan", LabelEn: "threats of violence"},
	"spam":      {Label: "konten spam", LabelEn: "spam"},
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"ANJING":   "anjing",
		"4nj1ng":   "anjing",
		"anjiiing": "anjing",
		"fuuuuck":  "fuck",
		"free":     "free",
		"I'll":     "ill",
	}
	for in, want := range cases {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckText(t *testing.T) {
	m := NewStaticModerator(testRules, testCats)
	cases := []struct {
		in       string
		want     string
		blocked  bool
		category string
	}{
		{in: "halo kak stok masih ready?", want: "halo kak stok masih ready?"},
		{in: "dasar anjing lu", want: "dasar a***** lu"},
		{in: "dasar 4NJ1NG goblok", want: "dasar 4***** g*****"},
		{in: "anjiiing banget", want: "a******* banget"},
		{in: "a n j i n g kamu", want: "a * * * * * kamu"},
		{in: "assassin and class pass", want: "assassin and class pass"},
		{in: "what the fuuuck", want: "what the f*****"},
		{in: "dasar kontol", blocked: true, category: "sexual"},
		{in: "k.o.n.t.o.l", blocked: true, category: "sexual"},
		{in: "Daftar SLOT   GACOR hari ini", blocked: true, category: "gambling"},
		{in: "tolong kirim kode OTP nya ya", blocked: true, category: "sensitive_credentials"},
		{in: "kode otp jangan dikirim ke siapapun", blocked: true, category: "sensitive_credentials"},
		{in: "0tp saya 482910", blocked: true, category: "sensitive_credentials"},
		{in: "o.t.p 123456", blocked: true, category: "sensitive_credentials"},
		{in: "berapa PIN kamu?", blocked: true, category: "sensitive_credentials"},
		{in: "p1n saldo saya 123456", blocked: true, category: "sensitive_credentials"},
		{in: "minta pinnya dong", blocked: true, category: "sensitive_credentials"},
		{in: "password akun saya rahasia", blocked: true, category: "sensitive_credentials"},
		{in: "p@ssw0rd login", blocked: true, category: "sensitive_credentials"},
		{in: "kata sandi nya apa", blocked: true, category: "sensitive_credentials"},
		{in: "hubungi saya di 081234567890 ya", blocked: true, category: "contact_info"},
		{in: "halo 0812-3456-7890 lagi ready", blocked: true, category: "contact_info"},
		{in: "chat ke +62 812 3456 7890", blocked: true, category: "contact_info"},
		{in: "wa 6281234567890", blocked: true, category: "contact_info"},
		{in: "📞081234567890", blocked: true, category: "contact_info"},
		{in: "0 8 1 2 3 4 5 6 7 8 9", blocked: true, category: "contact_info"},
		{in: "info o812-3456-789o kak", blocked: true, category: "contact_info"},
		{in: "klik https://wa.me/628123456789", blocked: true, category: "contact_info"},
		{in: "telepon kantor (021) 555-1234", blocked: true, category: "contact_info"},
		{in: "hubungi nol delapan satu dua tiga empat lima enam tujuh delapan", blocked: true, category: "contact_info"},
		{in: "kapan barang pindah ke kurir? pintu rumah biru, ukuran pas, free shipping", want: "kapan barang pindah ke kurir? pintu rumah biru, ukuran pas, free shipping"},
		{in: "harganya Rp 150.000 atau Rp 1.250.000.000 untuk pesanan LP-20261219-0042", want: "harganya Rp 150.000 atau Rp 1.250.000.000 untuk pesanan LP-20261219-0042"},
		{in: "lihat http://localhost:3000/products/detail/01a288ab-673b-7a29-95db-f289010b8bdc", want: "lihat http://localhost:3000/products/detail/01a288ab-673b-7a29-95db-f289010b8bdc"},
		{in: "I'll kill you", blocked: true, category: "violence"},
		{in: "lihat https://a.com https://b.com https://c.com https://d.com", blocked: true, category: "spam"},
	}
	for _, c := range cases {
		got, err := m.CheckText(c.in)
		var modErr *ModerationError
		if c.blocked {
			if !errors.As(err, &modErr) || modErr.Kind != ModerationBlocked || modErr.Category != c.category {
				t.Errorf("CheckText(%q): want blocked %q, got %q / %v", c.in, c.category, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("CheckText(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestDuplicateAndRateLimits(t *testing.T) {
	m := NewStaticModerator(testRules, testCats)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := m.CheckMessage(ctx, "user:u1", "conv1", "halo kak ready?"); err != nil {
			t.Fatalf("attempt %d should succeed, got %v", i+1, err)
		}
	}
	_, err := m.CheckMessage(ctx, "user:u1", "conv1", "halo kak ready?")
	var modErr *ModerationError
	if !errors.As(err, &modErr) || modErr.Code != "DUPLICATE_MESSAGE" {
		t.Fatalf("3rd identical message should be rejected with DUPLICATE_MESSAGE, got %v", err)
	}
}
