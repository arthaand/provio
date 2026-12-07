// Package config holds the tuning knobs of the PROViO Insight data pipeline.
package config

import "time"

// Config mirrors the settings the PROViO ETL service used for bulk loading.
type Config struct {
	BatchSize   int
	WorkerCount int
	MaxRetries  int
	RetryDelay  time.Duration
	CacheTTL    time.Duration
}

// Default returns the settings used in production by the PROViO ETL service.
func Default() *Config {
	return &Config{
		BatchSize:   5000,
		WorkerCount: 5,
		MaxRetries:  3,
		RetryDelay:  2 * time.Second,
		CacheTTL:    time.Hour,
	}
}
