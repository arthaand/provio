package postgres

import (
	"context"
	"strings"
	"testing"

	"PROVIO/api/internal/ports/repositories"
)

// The features turned off for a member are stored on add, kept when an update
// leaves them out, replaced when it sends them, and loaded with the membership.
func TestMemberDeniedFeaturesOnPostgres(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchantID := newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'Feature test merchant')`, merchantID)
	email := "features-" + merchantID + "@example.test"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})
	store := NewIdentityStore(pool)

	added, err := store.AddMember(ctx, repositories.AddMemberInput{
		MerchantID: merchantID, Email: email, RoleCode: "INVENTORY_MANAGER", StoreAccessScope: "ALL_STORES",
		AllowedModules: []string{"COMMERCE"}, DeniedFeatures: []string{"orders.profit", "menu:/returns", "dashboard"},
	})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if got := strings.Join(added.DeniedFeatures, ","); got != "dashboard,menu:/returns,orders.profit" {
		t.Fatalf("added denied = %q", got)
	}
	m, err := store.Find(ctx, added.UserID, merchantID)
	if err != nil || strings.Join(m.DeniedFeatures, ",") != "dashboard,menu:/returns,orders.profit" {
		t.Fatalf("Find = %v %v", m.DeniedFeatures, err)
	}

	update := repositories.UpdateMemberInput{MerchantID: merchantID, TargetUserID: added.UserID, RoleCode: "INVENTORY_MANAGER",
		StoreAccessScope: "ALL_STORES", AllowedModules: []string{"COMMERCE"}}
	if u, err := store.UpdateMember(ctx, update); err != nil || len(u.DeniedFeatures) != 3 {
		t.Fatalf("update without features must keep them: %v %v", u.DeniedFeatures, err)
	}
	update.DeniedFeatures = []string{"menu:/orders"}
	if u, err := store.UpdateMember(ctx, update); err != nil || strings.Join(u.DeniedFeatures, ",") != "menu:/orders" {
		t.Fatalf("update with features: %v %v", u.DeniedFeatures, err)
	}
	update.DeniedFeatures = []string{"menu:/../x"}
	if _, err := store.UpdateMember(ctx, update); err == nil {
		t.Fatal("an unknown feature must be refused")
	}
	list, err := store.ListMembers(ctx, merchantID)
	if err != nil || len(list) != 1 || strings.Join(list[0].DeniedFeatures, ",") != "menu:/orders" {
		t.Fatalf("ListMembers = %+v %v", list, err)
	}
}
