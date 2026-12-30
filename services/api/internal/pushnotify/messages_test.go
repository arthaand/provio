package pushnotify

import (
	"strings"
	"testing"
)

func TestMessage(t *testing.T) {
	if m := Message(12300, "duit-datang"); m.Title != "Duit Datang! 💸" || !strings.Contains(m.Body, "Rp12.300") {
		t.Errorf("%+v", m)
	}
	if m := Message(-5000, "duit-datang"); !strings.Contains(m.Title, "turun") || !strings.Contains(m.Body, "Rp5.000") {
		t.Errorf("%+v", m)
	}
	if choiceOrDefault("nope") != "yey" || choiceOrDefault("random") != "random" {
		t.Error("choice")
	}
}
