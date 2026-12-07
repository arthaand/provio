package postgres

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestInventoryEngineIsTheOnlyStockWriter keeps audit fix F-06 in place: only
// the Inventory Engine (stock.go: postInTx, lockBalance, SetSafetyStock)
// writes inventory_balances and inventory_ledger. Every other source of
// change (orders, returns, channel catalogs, reservations) calls the engine.
func TestInventoryEngineIsTheOnlyStockWriter(t *testing.T) {
	write := regexp.MustCompile(`(?i)(INSERT\s+INTO|UPDATE|DELETE\s+FROM)\s+inventory_(balances|ledger)\b`)
	roots := []string{".", filepath.Join("..", "..", "..", "application"), filepath.Join("..", "..", "..", "..", "cmd")}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			if filepath.Clean(path) == "stock.go" || strings.Contains(path, "sentrixctl") {
				return nil // the engine itself; sentrixctl purges a merchant's data on request
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if loc := write.FindIndex(src); loc != nil {
				line := strings.Count(string(src[:loc[0]]), "\n") + 1
				t.Errorf("%s:%d writes stock outside the Inventory Engine: %q", path, line, src[loc[0]:loc[1]])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
