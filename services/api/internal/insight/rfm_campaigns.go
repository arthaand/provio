package insight

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// RFMCampaignInput creates a segment campaign from a run.
type RFMCampaignInput struct {
	Name        string `json:"name"`
	Segment     string `json:"segment"`
	RunID       string `json:"run_id"`
	Offer       string `json:"offer"`
	VoucherCode string `json:"voucher_code"`
	ChannelNote string `json:"channel_note"`
	StartsOn    string `json:"starts_on"`
	EndsOn      string `json:"ends_on"`
}

// RFMCampaign is a campaign with its measured results.
type RFMCampaign struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Segment        string    `json:"segment"`
	Offer          string    `json:"offer"`
	VoucherCode    string    `json:"voucher_code"`
	ChannelNote    string    `json:"channel_note"`
	StartsOn       string    `json:"starts_on"`
	EndsOn         string    `json:"ends_on"`
	Audience       int       `json:"audience"`
	CreatedBy      string    `json:"created_by"` // not resolved here: user names belong to Identity
	CreatedAt      time.Time `json:"created_at"`
	Status         string    `json:"status"` // SCHEDULED | RUNNING | ENDED
	Converted      int       `json:"converted"`
	ConversionRate float64   `json:"conversion_rate"`
	Revenue        float64   `json:"revenue"`
	Orders         int       `json:"orders"`
	BaseConverted  int       `json:"baseline_converted"` // same-length window before the start
	BaseRevenue    float64   `json:"baseline_revenue"`
	BaseRate       float64   `json:"baseline_rate"`
	RevenueLift    float64   `json:"revenue_lift"` // % vs baseline
}

func validateRFMCampaign(in RFMCampaignInput) (RFMCampaignInput, time.Time, time.Time, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 160 {
		return in, time.Time{}, time.Time{}, fmt.Errorf("%w: nama campaign wajib (maks. 160 karakter)", ErrRFMRequest)
	}
	if !validSegment(in.Segment) {
		return in, time.Time{}, time.Time{}, fmt.Errorf("%w: segmen tidak valid", ErrRFMRequest)
	}
	start, err1 := wibDate(in.StartsOn)
	end, err2 := wibDate(in.EndsOn)
	if err1 != nil || err2 != nil || end.Before(start) {
		return in, time.Time{}, time.Time{}, fmt.Errorf("%w: tanggal campaign tidak valid", ErrRFMRequest)
	}
	if len(in.VoucherCode) > 60 {
		return in, time.Time{}, time.Time{}, fmt.Errorf("%w: kode voucher maks. 60 karakter", ErrRFMRequest)
	}
	return in, start, end, nil
}

// CreateCampaign snapshots the segment's customers of a run as the audience.
func (s *RFM) CreateCampaign(ctx context.Context, merchantID, actor string, in RFMCampaignInput) (RFMCampaign, error) {
	in, start, end, err := validateRFMCampaign(in)
	if err != nil {
		return RFMCampaign{}, err
	}
	if err := s.ownRun(ctx, merchantID, in.RunID); err != nil {
		return RFMCampaign{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RFMCampaign{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO insight.rfm_campaigns
		(merchant_id, name, segment, offer, voucher_code, channel_note, starts_on, ends_on, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
		merchantID, in.Name, in.Segment, strings.TrimSpace(in.Offer), strings.TrimSpace(in.VoucherCode),
		strings.TrimSpace(in.ChannelNote), start, end, actor).Scan(&id); err != nil {
		return RFMCampaign{}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO insight.rfm_campaign_members (campaign_id, customer_key, customer_name)
		SELECT $1, customer_key, customer_name FROM insight.rfm_customer_scores WHERE run_id = $2 AND segment = $3`, id, in.RunID, in.Segment)
	if err != nil {
		return RFMCampaign{}, err
	}
	if tag.RowsAffected() == 0 {
		return RFMCampaign{}, fmt.Errorf("%w: segmen ini tidak berisi pelanggan", ErrRFMRequest)
	}
	if _, err := tx.Exec(ctx, `UPDATE insight.rfm_campaigns SET audience_count = $2 WHERE id = $1`, id, tag.RowsAffected()); err != nil {
		return RFMCampaign{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RFMCampaign{}, err
	}
	list, err := s.Campaigns(ctx, merchantID, id)
	if err != nil || len(list) == 0 {
		return RFMCampaign{}, err
	}
	return list[0], nil
}

func campaignStatus(startsOn, endsOn string) string {
	today := time.Now().In(wib).Format("2006-01-02")
	switch {
	case today < startsOn:
		return "SCHEDULED"
	case today > endsOn:
		return "ENDED"
	default:
		return "RUNNING"
	}
}

// Campaigns lists the merchant's campaigns (one when id is set) with results:
// audience members who ordered during the campaign vs. the same-length window before it.
func (s *RFM) Campaigns(ctx context.Context, merchantID, id string) ([]RFMCampaign, error) {
	out := []RFMCampaign{}
	q := `SELECT id::text, name, segment, offer, voucher_code, channel_note, starts_on, ends_on, audience_count, created_at
		FROM insight.rfm_campaigns WHERE merchant_id = $1`
	args := []any{merchantID}
	if id != "" {
		if !uuidLike(id) {
			return out, ErrRFMNotFound
		}
		q += ` AND id = $2`
		args = append(args, id)
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY created_at DESC LIMIT 100`, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c RFMCampaign
		var st, en time.Time
		if err := rows.Scan(&c.ID, &c.Name, &c.Segment, &c.Offer, &c.VoucherCode, &c.ChannelNote, &st, &en, &c.Audience, &c.CreatedAt); err != nil {
			rows.Close()
			return out, err
		}
		c.StartsOn, c.EndsOn = rfmDay(st), rfmDay(en)
		c.Status = campaignStatus(c.StartsOn, c.EndsOn)
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for i := range out {
		if err := s.measure(ctx, &out[i], merchantID); err != nil {
			return out, err
		}
	}
	return out, nil
}

// measure fills the campaign's conversion and revenue, and the same-length
// baseline window right before it, from the audience's valid orders.
func (s *RFM) measure(ctx context.Context, c *RFMCampaign, merchantID string) error {
	filter, stores := heatmapStores(ctx)
	start, _ := wibDate(c.StartsOn)
	end, _ := wibDate(c.EndsOn)
	days := int(end.Sub(start).Hours()/24) + 1
	window := func(from, to time.Time) (int, int, float64, error) {
		var buyers, orders int
		var revenue float64
		err := s.pool.QueryRow(ctx, `WITH `+rfmOrdersCTE+`
			SELECT count(DISTINCT r.ckey)::int, count(*)::int, COALESCE(sum(r.amount), 0)::float8
			FROM rfm_orders r JOIN insight.rfm_campaign_members cm ON cm.customer_key = r.ckey AND cm.campaign_id = $8`,
			merchantID, rfmDay(from), rfmDay(to.AddDate(0, 0, 1)), filter, stores, "", "", c.ID).Scan(&buyers, &orders, &revenue)
		return buyers, orders, revenue, err
	}
	var err error
	if c.Converted, c.Orders, c.Revenue, err = window(start, end); err != nil {
		return err
	}
	if c.BaseConverted, _, c.BaseRevenue, err = window(start.AddDate(0, 0, -days), start.AddDate(0, 0, -1)); err != nil {
		return err
	}
	if c.Audience > 0 {
		c.ConversionRate = round1(100 * float64(c.Converted) / float64(c.Audience))
		c.BaseRate = round1(100 * float64(c.BaseConverted) / float64(c.Audience))
	}
	if c.BaseRevenue > 0 {
		c.RevenueLift = round1(100 * (c.Revenue - c.BaseRevenue) / c.BaseRevenue)
	}
	return nil
}

// CampaignMembers streams a campaign's audience (CSV export).
func (s *RFM) CampaignMembers(ctx context.Context, merchantID, id string, fn func(key, name string) error) error {
	if !uuidLike(id) {
		return ErrRFMNotFound
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_campaigns WHERE id = $1 AND merchant_id = $2)`, id, merchantID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrRFMNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT customer_key, customer_name FROM insight.rfm_campaign_members
		WHERE campaign_id = $1 ORDER BY customer_name`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, name string
		if err := rows.Scan(&k, &name); err != nil {
			return err
		}
		if err := fn(k, name); err != nil {
			return err
		}
	}
	return rows.Err()
}
