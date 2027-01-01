package insight

// RFM Analysis (Recency, Frequency, Monetary): PROViO Insight > Customer Intelligence.
//
// Source: Insight's own read model, insight.fact_order_lines (loaded from
// Commerce by the Insight batch and its order events), so RFM does not read
// other contexts' tables. A customer is one fact_order_lines.customer_key
// (migration 0101):
//   - POS orders with a customer record:  "cus-<customer id>"
//   - POS orders with a phone number:     "tel-<hash of phone>"
//   - marketplace orders:                 "usr-<hash of username>"
// The marketplace key is the same pseudonym the PII retention job writes into
// buyer_username after 90 days, so a buyer's recent (plain) and old (scrubbed)
// orders group together, and the key never exposes the username. Orders
// without any buyer identity are left out (reported as anonymous orders).
//
// Valid orders: not cancelled, unpaid, returned or fully refunded, and not a
// voided POS sale. Monetary is the order's item value (deal price × quantity;
// buyer_paid_amount from marketplaces is often only a partial settlement
// figure); frequency counts distinct orders; recency is measured in WIB days
// from the last valid order to the reference date (the end of the window).
//
// Scores (PERCENTILE method): R and M are quintiles (percent_rank × 5), R
// reversed so recent buyers score high. F is 1 for a single order and 2–5 for
// repeat buyers by their percentile among repeat buyers, at most orders + 1
// (F 5 needs 4+ orders): most marketplace buyers order once, and a plain
// quintile would jump from F 1 straight to F 5.
// Ties share a score. The THRESHOLD method uses the merchant's fixed ranges.
//
// A computation ("run") is stored per filter set and reused for six hours, so
// opening the dashboard does not rescan orders. A daily job computes the
// default run (all stores, the configured window) and records segment sizes
// for the trend chart.
//
// Files: rfm_settings.go (scoring parameters), rfm_run.go (computation),
// rfm_dashboard.go, rfm_customers.go, rfm_campaigns.go, rfm_daily.go.

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RFM is the RFM Analysis service of PROViO Insight. It is separate from
// Module so the Insight facade keeps its size; it reads and writes only the
// insight schema.
type RFM struct {
	pool *pgxpool.Pool
}

// NewRFM returns the RFM service on the Insight module's database.
func NewRFM(m *Module) *RFM { return &RFM{pool: m.pool} }

// ErrRFMRequest is a bad RFM request (dates, filters, settings).
var ErrRFMRequest = errors.New("rfm: invalid request")

// ErrRFMNotFound is an unknown run, customer or campaign.
var ErrRFMNotFound = errors.New("rfm: not found")

const rfmRunTTL = 6 * time.Hour

// RFM segments, in rule order (the first matching rule wins).
const (
	SegChampions      = "CHAMPIONS"
	SegLoyal          = "LOYAL"
	SegCannotLose     = "CANNOT_LOSE"
	SegAtRisk         = "AT_RISK"
	SegPotentialLoyal = "POTENTIAL_LOYALIST"
	SegRecent         = "RECENT"
	SegPromising      = "PROMISING"
	SegNeedAttention  = "NEED_ATTENTION"
	SegAboutToSleep   = "ABOUT_TO_SLEEP"
	SegHibernating    = "HIBERNATING"
	SegLost           = "LOST"
)

// RFMSegmentOrder lists every segment from best to worst for display.
var RFMSegmentOrder = []string{
	SegChampions, SegLoyal, SegPotentialLoyal, SegRecent, SegPromising, SegNeedAttention,
	SegAboutToSleep, SegAtRisk, SegCannotLose, SegHibernating, SegLost,
}

// RFMSegmentRule is a transparent segment rule shown to users next to the data.
type RFMSegmentRule struct {
	Segment string `json:"segment"`
	Rule    string `json:"rule"`
}

// RFMSegmentRules mirrors rfmSegmentSQL, in evaluation order.
var RFMSegmentRules = []RFMSegmentRule{
	{SegChampions, "R ≥ 4, F ≥ 4, M ≥ 4"},
	{SegLoyal, "R ≥ 3, F ≥ 4"},
	{SegCannotLose, "R ≤ 2, F ≥ 4, M ≥ 4"},
	{SegAtRisk, "R ≤ 2 dan (F ≥ 3 atau M ≥ 4)"},
	{SegPotentialLoyal, "R ≥ 4, F 2–3"},
	{SegRecent, "R = 5, F = 1"},
	{SegPromising, "R = 4, F = 1"},
	{SegNeedAttention, "R = 3 dan (F 2–3 atau M ≥ 4)"},
	{SegAboutToSleep, "R = 3, F = 1"},
	{SegHibernating, "R = 2 (lainnya)"},
	{SegLost, "R = 1 (lainnya)"},
}

// rfmSegmentSQL assigns the segment from columns r, f, m (see RFMSegmentRules).
const rfmSegmentSQL = `CASE
	WHEN r >= 4 AND f >= 4 AND m >= 4 THEN 'CHAMPIONS'
	WHEN r >= 3 AND f >= 4 THEN 'LOYAL'
	WHEN r <= 2 AND f >= 4 AND m >= 4 THEN 'CANNOT_LOSE'
	WHEN r <= 2 AND (f >= 3 OR m >= 4) THEN 'AT_RISK'
	WHEN r >= 4 AND f BETWEEN 2 AND 3 THEN 'POTENTIAL_LOYALIST'
	WHEN r = 5 AND f = 1 THEN 'RECENT'
	WHEN r = 4 AND f = 1 THEN 'PROMISING'
	WHEN r = 3 AND (f BETWEEN 2 AND 3 OR m >= 4) THEN 'NEED_ATTENTION'
	WHEN r = 3 THEN 'ABOUT_TO_SLEEP'
	WHEN r = 2 THEN 'HIBERNATING'
	ELSE 'LOST' END`

// rfmLifecycle groups segments into customer lifecycle stages.
var rfmLifecycle = []struct {
	Stage    string
	Segments []string
}{
	{"NEW", []string{SegRecent, SegPromising}},
	{"GROWING", []string{SegPotentialLoyal}},
	{"LOYAL", []string{SegChampions, SegLoyal}},
	{"COOLING", []string{SegNeedAttention, SegAboutToSleep}},
	{"AT_RISK", []string{SegAtRisk, SegCannotLose}},
	{"LOST", []string{SegHibernating, SegLost}},
}

func validSegment(s string) bool {
	for _, x := range RFMSegmentOrder {
		if x == s {
			return true
		}
	}
	return false
}
