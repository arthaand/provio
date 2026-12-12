// Package reports is the Business Performance Summary: e-mail reports a
// merchant configures in Settings (schedule, stores, content, recipients),
// built from the same figures as the PROViO pages and sent by the scheduler.
package reports

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"sentrix/api/internal/application/apperr"
)

// Frequency is how often a report is sent. It also decides the days the figures
// cover: the day before, the seven days before, or the calendar month before.
type Frequency string

const (
	Daily   Frequency = "DAILY"
	Weekly  Frequency = "WEEKLY"
	Monthly Frequency = "MONTHLY"
)

const (
	maxReports    = 20
	maxRecipients = 20
	maxProducts   = 200
	maxNameLen    = 100
	// Days in a row a product must lose money to be alerted on.
	defaultLossStreak = 3
	minLossStreak     = 2
	maxLossStreak     = 14
	// A slot missed for longer (server down) is skipped rather than sent late.
	sendGrace = 20 * time.Hour
)

// wib is Asia/Jakarta: schedules and periods are WIB calendar days.
var wib = time.FixedZone("WIB", 7*60*60)

// Config is one configured report.
type Config struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Enabled    bool      `json:"enabled"`
	Frequency  Frequency `json:"frequency"`
	SendHour   int       `json:"send_hour"`   // WIB
	Weekday    int       `json:"weekday"`     // 1 = Monday … 7, for WEEKLY; MONTHLY is always sent on the 1st
	StoreIDs   []string  `json:"store_ids"`   // empty = every store
	ProductIDs []string  `json:"product_ids"` // master products, empty = every product
	Items      []string  `json:"items"`       // catalog item keys
	Recipients []string  `json:"recipients"`
	// LossStreakDays: the loss alert lists products that lost money on each of
	// the last this many days of the period.
	LossStreakDays int `json:"loss_streak_days"`
}

// SavedConfig is a stored report with its delivery state.
type SavedConfig struct {
	Config
	// ProductNames are the names of ProductIDs, without deleted products.
	ProductNames map[string]string `json:"product_names"`
	NextSendAt   *time.Time        `json:"next_send_at"` // nil when switched off
	LastDelivery *Delivery         `json:"last_delivery"`
	UpdatedBy    string            `json:"updated_by"`
	UpdatedAt    time.Time         `json:"updated_at"`

	merchantID  string
	activeSince time.Time
}

// Delivery is one sending of a report.
type Delivery struct {
	Kind       string    `json:"kind"` // SCHEDULED | TEST
	PeriodFrom string    `json:"period_from"`
	PeriodTo   string    `json:"period_to"`
	Status     string    `json:"status"` // SENDING | SENT | FAILED
	SentTo     []string  `json:"sent_to"`
	FailedTo   []string  `json:"failed_to"`
	Error      string    `json:"error"`
	At         time.Time `json:"at"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

// normalized validates c and returns its canonical form.
func (c Config) normalized() (Config, error) {
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	switch {
	case c.Name == "":
		return c, invalid("isi nama laporan")
	case utf8.RuneCountInString(c.Name) > maxNameLen:
		return c, invalid("nama laporan maksimal %d karakter", maxNameLen)
	case c.Frequency != Daily && c.Frequency != Weekly && c.Frequency != Monthly:
		return c, invalid("pilih jadwal harian, mingguan, atau bulanan")
	case c.SendHour < 0 || c.SendHour > 23:
		return c, invalid("jam kirim harus 0-23")
	}
	if c.Weekday < 1 || c.Weekday > 7 {
		if c.Frequency == Weekly {
			return c, invalid("pilih hari pengiriman")
		}
		c.Weekday = 1 // unused, but the column wants a day
	}

	if c.LossStreakDays == 0 {
		c.LossStreakDays = defaultLossStreak
	}
	if c.LossStreakDays < minLossStreak || c.LossStreakDays > maxLossStreak {
		return c, invalid("alert rugi beruntun harus %d-%d hari", minLossStreak, maxLossStreak)
	}

	chosen := map[string]bool{}
	for _, key := range c.Items {
		if itemByKey[key] == nil {
			return c, invalid("isi laporan %q tidak dikenal", key)
		}
		chosen[key] = true
	}
	if len(chosen) == 0 {
		return c, invalid("pilih minimal satu isi laporan")
	}
	c.StoreIDs, c.ProductIDs = uniqueIDs(c.StoreIDs), uniqueIDs(c.ProductIDs)
	if len(c.ProductIDs) > maxProducts {
		return c, invalid("maksimal %d produk per laporan", maxProducts)
	}
	c.Items = []string{} // catalog order, without duplicates
	for _, s := range catalog {
		if s.key == productSection && len(c.ProductIDs) == 0 {
			continue
		}
		for _, it := range s.items {
			if chosen[it.key] {
				c.Items = append(c.Items, it.key)
			}
		}
	}

	if len(c.Items) == 0 {
		return c, invalid("Product Profitability hanya untuk laporan dengan produk tertentu; pilih isi laporan lain")
	}

	seen := map[string]bool{}
	recipients := []string{}
	for _, raw := range c.Recipients {
		addr := strings.ToLower(strings.TrimSpace(raw))
		if addr == "" || seen[addr] {
			continue
		}
		parsed, err := mail.ParseAddress(addr)
		if err != nil || parsed.Address != addr || len(addr) > 254 || !strings.Contains(addr[strings.LastIndexByte(addr, '@')+1:], ".") {
			return c, invalid("alamat email %q tidak valid", raw)
		}
		seen[addr] = true
		recipients = append(recipients, addr)
	}
	if len(recipients) == 0 {
		return c, invalid("tambahkan minimal satu email penerima")
	}
	if len(recipients) > maxRecipients {
		return c, invalid("maksimal %d email penerima per laporan", maxRecipients)
	}
	c.Recipients = recipients
	return c, nil
}

func uniqueIDs(ids []string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, id := range ids {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Period is the reported days and the days they are compared with, inclusive.
type Period struct {
	From, To, CompFrom, CompTo time.Time // UTC midnights of WIB dates
}

func dateOf(t time.Time) time.Time {
	t = t.In(wib)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func isoWeekday(d time.Time) int { return (int(d.Weekday())+6)%7 + 1 }

// periodAt is the period of a report sent at that moment. Sent on the 10th, a
// daily report covers the 9th and a weekly one the 3rd to the 9th; a monthly
// report covers the calendar month before.
func periodAt(f Frequency, at time.Time) Period {
	today := dateOf(at)
	if f == Monthly {
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		return Period{first.AddDate(0, -1, 0), first.AddDate(0, 0, -1), first.AddDate(0, -2, 0), first.AddDate(0, -1, -1)}
	}
	n := 1
	if f == Weekly {
		n = 7
	}
	return Period{today.AddDate(0, 0, -n), today.AddDate(0, 0, -1), today.AddDate(0, 0, -2*n), today.AddDate(0, 0, -n-1)}
}

// PeriodsToday are the days each frequency covers in a report made now, for
// the settings page.
func PeriodsToday(now time.Time) map[Frequency]string {
	out := map[Frequency]string{}
	for _, f := range []Frequency{Daily, Weekly, Monthly} {
		p := periodAt(f, now)
		out[f] = rangeLabel(p.From, p.To)
	}
	return out
}

// slotOn is the sending moment on the WIB date d.
func (c Config) slotOn(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), c.SendHour, 0, 0, 0, wib)
}

func (c Config) sendsOn(d time.Time) bool {
	switch c.Frequency {
	case Weekly:
		return isoWeekday(d) == c.Weekday
	case Monthly:
		return d.Day() == 1
	default:
		return true
	}
}

// lastSlot is the latest sending moment at or before now.
func (c Config) lastSlot(now time.Time) time.Time {
	for d := dateOf(now); ; d = d.AddDate(0, 0, -1) {
		if c.sendsOn(d) && !c.slotOn(d).After(now) {
			return c.slotOn(d)
		}
	}
}

// nextSlot is the first sending moment after now.
func (c Config) nextSlot(now time.Time) time.Time {
	for d := dateOf(now); ; d = d.AddDate(0, 0, 1) {
		if c.sendsOn(d) && c.slotOn(d).After(now) {
			return c.slotOn(d)
		}
	}
}

// due returns the slot to send now, if any.
func (c SavedConfig) due(now time.Time) (time.Time, bool) {
	slot := c.lastSlot(now)
	return slot, c.Enabled && !slot.Before(c.activeSince) && now.Sub(slot) <= sendGrace
}
