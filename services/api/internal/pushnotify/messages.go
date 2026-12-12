package pushnotify

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// The messages of Settings › Suara Profit (apps/web features/finance/profit-sound.ts),
// `{amount}` being the change.
var messages = []struct{ id, title, body string }{
	{"yey", "Yey, profit masuk! 🎉", "Profit {amount} masuk."},
	{"duit-datang", "Duit Datang! 💸", "Cieee, saldo makin tebal. Profit {amount} berhasil masuk!"},
	{"horee-cuan", "Horeee, Cuan! 🤑", "Dompet tersenyum, rekening ikut bahagia!"},
	{"bukan-mimpi", "Bukan Mimpi! 😂", "Ternyata jualan bisa menghasilkan. Profit {amount} masuk!"},
	{"makin-tajir", "Makin Tajir! 🚀", "Pelan-pelan saja, yang penting profit terus bertambah!"},
	{"uang-tidak-bohong", "Uang Tidak Bohong 💰", "Kerja kerasmu berbuah cuan {amount}!"},
	{"sultan", "Sultan Mode ON 👑", "Wah, ada tambahan amunisi buat jadi sultan!"},
	{"cuan-menyerang", "Cuan Menyerang! 🔥", "Profit masuk! Jangan lupa traktir diri sendiri."},
	{"mie-ayam", "Mie Ayam Naik Level 🍜", "Profit hari ini cukup buat upgrade topping!"},
	{"alarm-kekayaan", "Alarm Kekayaan! 🚨", "Ada uang masuk, jangan-jangan calon miliarder nih!"},
	{"senyum-dulu", "Senyum Dulu 😁", "Profit bertambah, beban hidup berkurang sedikit!"},
}

const randomChoice = "random"

func choiceOrDefault(c string) string {
	c = strings.TrimSpace(c)
	if c == randomChoice {
		return c
	}
	for _, m := range messages {
		if m.id == c {
			return c
		}
	}
	return messages[0].id
}

// Msg is a notification's title and body.
type Msg struct{ Title, Body string }

// Message is the notification of a change of delta for a browser that chose choice.
func Message(delta float64, choice string) Msg {
	if delta < 0 {
		return Msg{"Yah, profit turun 📉", fmt.Sprintf("Profit turun %s.", rupiah(-delta))}
	}
	m := messages[0]
	if choice == randomChoice {
		m = messages[rand.IntN(len(messages))]
	} else {
		for _, x := range messages {
			if x.id == choice {
				m = x
			}
		}
	}
	return Msg{m.title, strings.ReplaceAll(m.body, "{amount}", rupiah(delta))}
}

func rupiah(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "−Rp" + b.String()
	}
	return "Rp" + b.String()
}
