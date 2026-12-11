package postgres

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	appidentity "sentrix/api/internal/application/identity"
)

type inviteLink struct{ token string }

func (l *inviteLink) SendInvitationEmail(_ context.Context, _, _, _, _, _ string, _, _ []string, verifyURL string, _ time.Time) error {
	u, err := url.Parse(verifyURL)
	if err == nil {
		l.token = u.Query().Get("token")
	}
	return err
}

// A member invited to Diamonic Mall keeps their access, and their open session, when the
// API starts again.
func TestInvitedMemberSurvivesRestart(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var merchant, owner string
	err := pool.QueryRow(ctx, `
		SELECT m.id::text, u.id::text FROM merchants m JOIN merchant_users mu ON mu.merchant_id = m.id AND mu.status = 'ACTIVE' JOIN users u ON u.id = mu.user_id
		WHERE m.name = 'Diamonic Mall' AND lower(u.email) = $1 ORDER BY m.created_at LIMIT 1`, PrimaryOwnerEmail).Scan(&merchant, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		t.Skip("no Diamonic Mall in this database")
	}
	if err != nil {
		t.Fatal(err)
	}
	store := NewIdentityStore(pool)
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	link := &inviteLink{}
	svc.WithInvitations(link, "https://example.test").WithInviteOnlyAccess(store, PrimaryOwnerEmail)

	email, password := "member-"+newID(t)+"@example.test", "Kata-Sandi-Panjang-2026!"
	member, err := svc.InviteMerchantMember(ctx, appidentity.InviteMemberRequest{MerchantID: merchant, ActorUserID: owner, Email: email, RoleCode: "AUDITOR", StoreAccessScope: "ALL_STORES"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.RevokeMember(ctx, merchant, member.UserID, owner) })
	restart := func() {
		t.Helper()
		if err := EnsureTenantOwnershipIsolation(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}

	restart() // the link in the email must outlive it too
	accepted, err := svc.AcceptInvitation(ctx, appidentity.AcceptInvitationRequest{RawToken: link.token, Password: password})
	if err != nil {
		t.Fatalf("accept after a restart: %v", err)
	}
	for i := range 3 {
		restart()
		if _, err := svc.Authenticate(ctx, accepted.SessionToken); err != nil {
			t.Fatalf("restart %d ended the session: %v", i+1, err)
		}
		token, _, err := svc.Login(ctx, email, password, "")
		if err != nil {
			t.Fatalf("login after restart %d: %v", i+1, err)
		}
		if p, err := svc.Authenticate(ctx, token); err != nil || p.MerchantID != merchant {
			t.Fatalf("login after restart %d opened %q, want Diamonic Mall: %v", i+1, p.MerchantID, err)
		}
	}

	// Taking the access away still works.
	if err := store.RevokeMember(ctx, merchant, member.UserID, owner); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Login(ctx, email, password, ""); !errors.Is(err, appidentity.ErrAccountNotAllowed) {
		t.Fatalf("login after the access was revoked: %v", err)
	}
}
