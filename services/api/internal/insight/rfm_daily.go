package insight

import (
	"context"
	"fmt"
	"time"
)

// RunDaily computes today's default run for the merchant (once a day),
// backfills six month-end points of segment history on first use, and prunes
// old runs: filtered runs after two days, default runs after 35 days except
// the last run of each month (kept 13 months for segment changes).
func (s *RFM) RunDaily(ctx context.Context, merchantID string) error {
	p, err := s.params(ctx, merchantID, RFMFilter{})
	if err != nil {
		return err
	}
	var done bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_runs
		WHERE merchant_id = $1 AND is_default AND as_of = $2 AND params_key = $3)`, merchantID, p.To, p.key()).Scan(&done); err != nil {
		return err
	}
	if !done {
		if _, err := s.compute(ctx, merchantID, p, false); err != nil {
			return err
		}
	}
	if err := s.backfillHistory(ctx, merchantID, p); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM insight.rfm_runs r
		WHERE r.merchant_id = $1 AND (
		      (NOT r.is_default AND r.computed_at < now() - interval '2 days')
		   OR (r.is_default AND r.as_of < current_date - 35 AND r.id <> (
		          SELECT x.id FROM insight.rfm_runs x
		          WHERE x.merchant_id = r.merchant_id AND x.is_default AND date_trunc('month', x.as_of) = date_trunc('month', r.as_of)
		          ORDER BY x.as_of DESC, x.computed_at DESC LIMIT 1))
		   OR (r.is_default AND r.as_of < current_date - 400))`, merchantID)
	return err
}

// backfillHistory records segment sizes for the last six month-ends when the
// trend has fewer than three points (aggregates only; no customer rows).
func (s *RFM) backfillHistory(ctx context.Context, merchantID string, p rfmParams) error {
	var points int
	if err := s.pool.QueryRow(ctx, `SELECT count(DISTINCT as_of)::int FROM insight.rfm_segment_history WHERE merchant_id = $1`, merchantID).Scan(&points); err != nil {
		return err
	}
	if points >= 3 {
		return nil
	}
	for i := 6; i >= 1; i-- {
		monthEnd := time.Date(p.To.Year(), p.To.Month()-time.Month(i)+1, 1, 0, 0, 0, 0, wib).AddDate(0, 0, -1)
		bp := p
		bp.To, bp.From = monthEnd, monthEnd.AddDate(0, 0, 1-p.Settings.WindowDays)
		if _, err := s.pool.Exec(ctx, `WITH `+rfmOrdersCTE+`,`+rfmScoredCTE+`
			INSERT INTO insight.rfm_segment_history (merchant_id, as_of, segment, customers, revenue)
			SELECT $1, $8::date, seg, count(*), sum(monetary)
			FROM (SELECT monetary, `+rfmSegmentSQL+` AS seg FROM rfm_scored) x GROUP BY seg
			ON CONFLICT (merchant_id, as_of, segment) DO NOTHING`, bp.args(merchantID)...); err != nil {
			return fmt.Errorf("rfm backfill: %w", err)
		}
	}
	return nil
}
