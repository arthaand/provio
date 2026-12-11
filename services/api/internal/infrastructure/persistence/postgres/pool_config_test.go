package postgres

import "testing"

func TestPoolConfig(t *testing.T) {
	const dsn = "postgres://u:p@localhost:5432/db?sslmode=disable"
	for in, want := range map[string]int32{dsn: minPoolConns, dsn + "&pool_max_conns=3": 3} {
		cfg, err := poolConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		if in == dsn && cfg.MaxConns < want || in != dsn && cfg.MaxConns != want {
			t.Errorf("%s: %d connections", in, cfg.MaxConns)
		}
	}
}
