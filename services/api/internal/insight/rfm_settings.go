package insight

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// RFMSettings are the scoring parameters of a merchant.
type RFMSettings struct {
	Method       string    `json:"method"` // PERCENTILE | THRESHOLD
	WindowDays   int       `json:"window_days"`
	RecencyDays  []int     `json:"recency_days"`  // THRESHOLD: max days for R = 5, 4, 3, 2
	FrequencyMin []int     `json:"frequency_min"` // THRESHOLD: min orders for F = 2, 3, 4, 5
	MonetaryMin  []float64 `json:"monetary_min"`  // THRESHOLD: min rupiah for M = 2, 3, 4, 5
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    string    `json:"updated_by"`
}

func defaultRFMSettings() RFMSettings {
	return RFMSettings{
		Method: "PERCENTILE", WindowDays: 365,
		RecencyDays: []int{30, 60, 120, 240}, FrequencyMin: []int{2, 3, 5, 8},
		MonetaryMin: []float64{100000, 300000, 750000, 2000000},
	}
}

// Settings returns the merchant's scoring parameters (defaults when unset).
func (s *RFM) Settings(ctx context.Context, merchantID string) (RFMSettings, error) {
	st := defaultRFMSettings()
	err := s.pool.QueryRow(ctx, `
		SELECT method, window_days, recency_days, frequency_min, monetary_min::float8[], updated_at, updated_by
		FROM insight.rfm_settings WHERE merchant_id = $1`, merchantID).
		Scan(&st.Method, &st.WindowDays, &st.RecencyDays, &st.FrequencyMin, &st.MonetaryMin, &st.UpdatedAt, &st.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultRFMSettings(), nil
	}
	return st, err
}

func ascendingInts(v []int) bool {
	for i := 1; i < len(v); i++ {
		if v[i] <= v[i-1] {
			return false
		}
	}
	return true
}

// validateRFMSettings checks the parameters a merchant may save.
func validateRFMSettings(in RFMSettings) (RFMSettings, error) {
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method != "PERCENTILE" && in.Method != "THRESHOLD" {
		return in, fmt.Errorf("%w: metode harus PERCENTILE atau THRESHOLD", ErrRFMRequest)
	}
	if in.WindowDays < 30 || in.WindowDays > 1095 {
		return in, fmt.Errorf("%w: periode analisis 30–1095 hari", ErrRFMRequest)
	}
	if len(in.RecencyDays) != 4 || len(in.FrequencyMin) != 4 || len(in.MonetaryMin) != 4 {
		return in, fmt.Errorf("%w: setiap ambang batas berisi 4 nilai", ErrRFMRequest)
	}
	if !ascendingInts(in.RecencyDays) || in.RecencyDays[0] < 1 {
		return in, fmt.Errorf("%w: ambang Recency harus naik dan minimal 1 hari", ErrRFMRequest)
	}
	if !ascendingInts(in.FrequencyMin) || in.FrequencyMin[0] < 2 {
		return in, fmt.Errorf("%w: ambang Frequency harus naik dan minimal 2 transaksi", ErrRFMRequest)
	}
	for i, v := range in.MonetaryMin {
		if v <= 0 || (i > 0 && v <= in.MonetaryMin[i-1]) {
			return in, fmt.Errorf("%w: ambang Monetary harus positif dan naik", ErrRFMRequest)
		}
	}
	return in, nil
}

// SaveSettings validates and stores the merchant's scoring parameters.
func (s *RFM) SaveSettings(ctx context.Context, merchantID, actor string, in RFMSettings) (RFMSettings, error) {
	in, err := validateRFMSettings(in)
	if err != nil {
		return in, err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO insight.rfm_settings (merchant_id, method, window_days, recency_days, frequency_min, monetary_min, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, now(), $7)
		ON CONFLICT (merchant_id) DO UPDATE SET method = EXCLUDED.method, window_days = EXCLUDED.window_days,
			recency_days = EXCLUDED.recency_days, frequency_min = EXCLUDED.frequency_min,
			monetary_min = EXCLUDED.monetary_min, updated_at = now(), updated_by = EXCLUDED.updated_by`,
		merchantID, in.Method, in.WindowDays, in.RecencyDays, in.FrequencyMin, in.MonetaryMin, actor); err != nil {
		return in, err
	}
	return s.Settings(ctx, merchantID)
}
