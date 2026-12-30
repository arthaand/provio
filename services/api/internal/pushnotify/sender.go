package pushnotify

import (
	"context"
	"encoding/base64"
	"errors"
)

// PushSender is the port to the browsers' push services (Web Push). The
// adapter in infrastructure/webpush encrypts and signs the message; the
// module keeps the VAPID key in the database and forgets dead subscriptions.
type PushSender interface {
	// NewKey makes a VAPID key pair as raw bytes for storage.
	NewKey() (PushKey, error)
	// Send delivers payload to one browser, or returns ErrSubscriptionGone
	// when the browser dropped the subscription.
	Send(ctx context.Context, key PushKey, subject string, to PushTarget, payload []byte) error
}

// PushKey is the server's VAPID key pair as stored (uncompressed public
// point, raw private scalar).
type PushKey struct {
	Public  []byte
	Private []byte
}

// PushTarget is a browser subscription.
type PushTarget struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// ErrSubscriptionGone means the browser dropped the subscription; it is deleted.
var ErrSubscriptionGone = errors.New("pushnotify: subscription gone")

// errNoSender means the composition root wired no push sender.
var errNoSender = errors.New("pushnotify: push sender not configured")

var b64 = base64.RawURLEncoding
