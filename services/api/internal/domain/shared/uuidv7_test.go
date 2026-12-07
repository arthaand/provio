package shared

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestNewUUIDv7Format(t *testing.T) {
	id, err := NewUUIDv7()
	if err != nil {
		t.Fatalf("NewUUIDv7: %v", err)
	}
	if len(id) != 36 {
		t.Fatalf("length = %d, want 36", len(id))
	}
	if id[14] != '7' {
		t.Errorf("version nibble = %q, want '7' (id=%s)", id[14], id)
	}
	if !strings.ContainsRune("89ab", rune(id[19])) {
		t.Errorf("variant nibble = %q, want one of 89ab (id=%s)", id[19], id)
	}
}

func TestNewUUIDv7IsTimeOrdered(t *testing.T) {
	early, err := newUUIDv7(time.UnixMilli(1_700_000_000_000), bytes.NewReader(make([]byte, 10)))
	if err != nil {
		t.Fatal(err)
	}
	late, err := newUUIDv7(time.UnixMilli(1_700_000_001_000), bytes.NewReader(make([]byte, 10)))
	if err != nil {
		t.Fatal(err)
	}
	if !(early < late) {
		t.Errorf("expected %s < %s lexicographically", early, late)
	}
}
