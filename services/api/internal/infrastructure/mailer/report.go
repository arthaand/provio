package mailer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"strings"
	"time"
)

// SendReport delivers a business report (HTML with a plain-text alternative)
// to one recipient, so recipients never see each other's address.
func (m *Mailer) SendReport(ctx context.Context, toEmail, subject, htmlBody, textBody string) error {
	if m == nil || !m.cfg.Configured() {
		return fmt.Errorf("mailer: SMTP credentials are not configured")
	}
	err := m.deliver(ctx, m.cfg.From, toEmail, buildReportMessage(m.cfg.FromName, m.cfg.From, toEmail, subject, htmlBody, textBody))
	if err != nil && (strings.Contains(err.Error(), "MAIL FROM") || strings.Contains(err.Error(), "DATA")) && m.cfg.Username != "" && !strings.EqualFold(m.cfg.From, m.cfg.Username) {
		// Relays that only accept the authenticated mailbox as sender.
		err = m.deliver(ctx, m.cfg.Username, toEmail, buildReportMessage(m.cfg.FromName, m.cfg.Username, toEmail, subject, htmlBody, textBody))
	}
	return err
}

// buildReportMessage writes multipart/alternative with quoted-printable parts:
// report HTML has lines beyond the 998 characters SMTP allows.
func buildReportMessage(fromName, fromAddr, toAddr, subject, htmlBody, textBody string) string {
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	token := hex.EncodeToString(id)
	domain := fromAddr[strings.LastIndexByte(fromAddr, '@')+1:]
	boundary := "provio-" + token

	var b strings.Builder
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", mime.QEncoding.Encode("utf-8", sanitizeHeader(fromName))+" <"+sanitizeHeader(fromAddr)+">")
	header("To", "<"+sanitizeHeader(toAddr)+">")
	header("Subject", mime.QEncoding.Encode("utf-8", sanitizeHeader(subject)))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+token+"@"+sanitizeHeader(domain)+">")
	header("Auto-Submitted", "auto-generated")
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	for _, part := range [][2]string{{"text/plain", textBody}, {"text/html", htmlBody}} { // best format last
		b.WriteString("--" + boundary + "\r\n")
		header("Content-Type", part[0]+`; charset="utf-8"`)
		header("Content-Transfer-Encoding", "quoted-printable")
		b.WriteString("\r\n")
		w := quotedprintable.NewWriter(&b)
		_, _ = w.Write([]byte(part[1]))
		_ = w.Close()
		b.WriteString("\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.String()
}
