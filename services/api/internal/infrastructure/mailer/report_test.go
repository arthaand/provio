package mailer

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func TestReportMessage(t *testing.T) {
	html := "<p>Profit −Rp1.000 · " + strings.Repeat("x", 3000) + "</p>"
	raw := buildReportMessage("PROViO", "noreply@example.com", "boss@example.com", "Laporan · Rabu\r\nBcc: x@example.com", html, "Profit −Rp1.000")
	for _, line := range strings.Split(raw, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("line of %d characters breaks SMTP", len(line))
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Error("subject injected a header")
	}
	if s, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil || !strings.HasPrefix(s, "Laporan · Rabu") {
		t.Errorf("subject %q, %v", s, err)
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	var bodies []string
	for {
		p, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(b))
	}
	if len(bodies) != 2 || bodies[0] != "Profit −Rp1.000" || bodies[1] != html {
		t.Errorf("parts = %d", len(bodies))
	}
}
