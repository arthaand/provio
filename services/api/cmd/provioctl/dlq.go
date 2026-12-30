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

	"PROVIO/api/internal/application/synchub"
)

// dlqTriageCLI classifies OPEN sync DLQ items by error class (T1.7).
//
//	provioctl dlq-triage            dry run: counts per channel and class
//	provioctl dlq-triage -apply     discards items whose class is not RETRYABLE
//
// Non-retryable items have a known fix (mapping, reconnect, configuration) or
// are quarantined listings; the next sync pushes current stock once that is
// done, so their stale DLQ rows carry no information. RETRYABLE items stay
// OPEN for an operator to requeue.
func dlqTriageCLI(args []string) error {
	fs := flag.NewFlagSet("dlq-triage", flag.ExitOnError)
	apply := fs.Bool("apply", false, "discard non-retryable OPEN items (default: dry run)")
	_ = fs.Parse(args)

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT id::text, channel_code, COALESCE(last_error, '')
		FROM inventory.sync_dead_letter_queue WHERE status = 'OPEN'`)
	if err != nil {
		return fmt.Errorf("read DLQ: %w", err)
	}
	counts := map[string]int{}
	var discard []string
	for rows.Next() {
		var id, channel, msg string
		if err := rows.Scan(&id, &channel, &msg); err != nil {
			rows.Close()
			return err
		}
		class := synchub.ClassifyPushErrorMessage(msg)
		counts[channel+"\t"+string(class)]++
		if class != synchub.ErrorRetryable {
			discard = append(discard, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("CHANNEL\tCLASS\tOPEN")
	for _, k := range keys {
		fmt.Printf("%s\t%d\n", k, counts[k])
	}
	fmt.Printf("\nnon-retryable (to discard): %d\n", len(discard))
	if !*apply {
		fmt.Println("dry run: nothing changed (use -apply to discard them)")
		return nil
	}
	tag, err := pool.Exec(ctx, `
		UPDATE inventory.sync_dead_letter_queue SET status = 'DISCARDED', updated_at = now()
		WHERE id = ANY($1::uuid[]) AND status = 'OPEN'`, discard)
	if err != nil {
		return fmt.Errorf("discard: %w", err)
	}
	fmt.Printf("discarded %d item(s)\n", tag.RowsAffected())
	return nil
}
