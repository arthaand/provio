// Package shared contains small domain primitives used across bounded contexts.
package shared

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"time"
)

// NewUUIDv7 returns an RFC 9562 UUIDv7 string. The leading 48 bits are a Unix
// millisecond timestamp, so identifiers are roughly time-ordered, which keeps
// B-tree index inserts local for the primary keys in provio-db.
func NewUUIDv7() (string, error) {
	return newUUIDv7(time.Now(), rand.Reader)
}

func newUUIDv7(now time.Time, r io.Reader) (string, error) {
	var b [16]byte

	ms := uint64(now.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)

	if _, err := io.ReadFull(r, b[6:]); err != nil {
		return "", fmt.Errorf("uuidv7 random bytes: %w", err)
	}

	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant

	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32]), nil
}
