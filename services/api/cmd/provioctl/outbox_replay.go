package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

// outboxReplayCLI puts dead outbox events back in the relay's queue.
//
//	provioctl outbox-replay                                   dry run: dead events per type
//	provioctl outbox-replay -apply -type OrderStatusChanged   replay up to -limit events
//
// Fix the cause first (the relay logged it). Consumers that already handled
// an event skip it (inbox), so only the failed ones run again.
func outboxReplayCLI(args []string) error {
	fs := flag.NewFlagSet("outbox-replay", flag.ExitOnError)
	apply := fs.Bool("apply", false, "replay (default: dry run)")
	eventType := fs.String("type", "", "event type to replay (empty: every type)")
	limit := fs.Int("limit", 100, "events to replay")
	_ = fs.Parse(args)

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := postgres.NewSyncStore(pool)

	counts, err := store.DeadEventCounts(ctx)
	if err != nil {
		return err
	}
	types := make([]string, 0, len(counts))
	for t := range counts {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		fmt.Printf("%s\t%d dead\n", t, counts[t])
	}
	if !*apply {
		fmt.Println("dry run: add -apply to replay")
		return nil
	}
	n, err := store.ReplayDead(ctx, *eventType, *limit)
	if err != nil {
		return err
	}
	fmt.Printf("replayed %d event(s)\n", n)
	return nil
}
