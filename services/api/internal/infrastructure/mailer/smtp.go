// Package mailer delivers transactional security emails (such as new-device
// login OTP verification codes) using PROViO's SMTP gateway configuration.
package mailer

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"html"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Config holds non-leaking SMTP credentials loaded from environment variables.
type Config struct {
	Host     string
	Port     string
	Username string
	password string
	From     string
	FromName string
}

// LoadConfigFromEnv loads SMTP settings matching PROViO's mailer convention.
func LoadConfigFromEnv() Config {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		host = "smtp.hostinger.com"
	}
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "465"
	}
	user := strings.TrimSpace(os.Getenv("SMTP_USERNAME"))
	pass := os.Getenv("SMTP_PASSWORD")
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		from = user
	}
	fromName := strings.TrimSpace(os.Getenv("SMTP_FROM_NAME"))
	if fromName == "" {
		fromName = "PROViO"
	}
	return Config{
		Host:     host,
		Port:     port,
		Username: user,
		password: pass,
		From:     from,
		FromName: fromName,
	}
}

func (c Config) Configured() bool {
	return c.Host != "" && c.Port != "" && c.Username != "" && c.password != ""
}

func (c Config) String() string {
	return fmt.Sprintf("SMTPConfig{Host:%s Port:%s Username:%s From:%s Password:[REDACTED]}",
		c.Host, c.Port, c.Username, c.From)
}

func (c Config) GoString() string { return c.String() }

// plainAuth implements SASL PLAIN over already-encrypted SSL/TLS connections (port 465).
type plainAuth struct {
	identity, username, password string
}

func (a *plainAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	payload := []byte(a.identity + "\x00" + a.username + "\x00" + a.password)
	return "PLAIN", payload, nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, fmt.Errorf("unexpected smtp server challenge")
	}
	return nil, nil
}

// Mailer sends security emails over SMTPS (465) or STARTTLS (587).
type Mailer struct {
	cfg Config
}

func New(cfg Config) *Mailer {
	return &Mailer{cfg: cfg}
}

func NewFromEnv() *Mailer {
	cfg := LoadConfigFromEnv()
	if !cfg.Configured() {
		return nil
	}
	return New(cfg)
}

func (m *Mailer) FromAddress() string {
	if m == nil {
		return ""
	}
	if m.cfg.From != "" {
		return m.cfg.From
	}
	return m.cfg.Username
}

// SendLoginOTP sends a 6-digit login verification code when a login occurs on a new/different device.
func (m *Mailer) SendLoginOTP(ctx context.Context, toEmail, otpCode, deviceLabel, clientIP string) error {
	if m == nil || !m.cfg.Configured() {
		return fmt.Errorf("mailer: SMTP credentials are not configured")
	}
	wib := time.FixedZone("WIB", 7*3600)
	timestampStr := time.Now().In(wib).Format("02 Jan 2006 · 15:04 WIB")
	if strings.TrimSpace(deviceLabel) == "" {
		deviceLabel = "Perangkat / Browser Baru"
	}
	if strings.TrimSpace(clientIP) == "" {
		clientIP = "-"
	}

	subject := fmt.Sprintf("[%s] Kode OTP Verifikasi Login PROViO", otpCode)
	htmlBody := buildLoginOTPHTML(toEmail, otpCode, deviceLabel, clientIP, timestampStr, m.FromAddress())

	err := m.sendHTML(ctx, m.cfg.From, toEmail, subject, htmlBody)
	if err != nil && !strings.EqualFold(m.cfg.From, m.cfg.Username) && m.cfg.Username != "" {
		// Fallback if the SMTP relay enforces strict From == authenticated mailbox alignment.
		err = m.sendHTML(ctx, m.cfg.Username, toEmail, subject, htmlBody)
	}
	return err
}

// InviteEmailInput describes a member invitation email to be sent via PROViO SMTP.
type InviteEmailInput struct {
	ToEmail           string
	MerchantName      string
	InviterEmail      string
	RoleName          string
	StoreAccessScope  string
	AllowedStoreCodes []string
	AllowedModules    []string
	VerifyURL         string
	ExpiresAt         time.Time
}

// SendInvitationEmail satisfies application/identity.InvitationMailer without coupling application to infrastructure.
func (m *Mailer) SendInvitationEmail(
	ctx context.Context,
	toEmail, merchantName, inviterEmail, roleName, storeScope string,
	storeCodes, allowedModules []string,
	verifyURL string,
	expiresAt time.Time,
) error {
	return m.SendMemberInvitation(ctx, InviteEmailInput{
		ToEmail:           toEmail,
		MerchantName:      merchantName,
		InviterEmail:      inviterEmail,
		RoleName:          roleName,
		StoreAccessScope:  storeScope,
		AllowedStoreCodes: storeCodes,
		AllowedModules:    allowedModules,
		VerifyURL:         verifyURL,
		ExpiresAt:         expiresAt,
	})
}

// SendMemberInvitation sends an invitation email containing a single-use verification link.
func (m *Mailer) SendMemberInvitation(ctx context.Context, in InviteEmailInput) error {
	if m == nil || !m.cfg.Configured() {
		return fmt.Errorf("mailer: SMTP credentials are not configured")
	}
	seller := strings.TrimSpace(in.MerchantName)
	if seller == "" {
		seller = "Organisasi Seller PROViO"
	}
	subject := fmt.Sprintf("Undangan Akses %s · PROViO Platform", seller)
	htmlBody := buildMemberInvitationHTML(in, seller, m.FromAddress())

	err := m.sendHTML(ctx, m.cfg.From, in.ToEmail, subject, htmlBody)
	if err != nil && !strings.EqualFold(m.cfg.From, m.cfg.Username) && m.cfg.Username != "" {
		err = m.sendHTML(ctx, m.cfg.Username, in.ToEmail, subject, htmlBody)
	}
	return err
}

// SendPasswordResetEmail delivers a single-use password recovery link to an authorized PROViO account.
func (m *Mailer) SendPasswordResetEmail(ctx context.Context, toEmail, resetURL, clientIP string, expiresAt time.Time) error {
	if m == nil || !m.cfg.Configured() {
		return fmt.Errorf("mailer: SMTP credentials are not configured")
	}
	now := time.Now()
	mins := int(expiresAt.Sub(now).Round(time.Minute).Minutes())
	if mins <= 0 {
		mins = 30
	}
	wib := time.FixedZone("WIB", 7*3600)
	reqAt := now.In(wib).Format("02 Jan 2006 · 15:04 WIB")
	expStr := expiresAt.In(wib).Format("02 Jan 2006 · 15:04 WIB")
	if strings.TrimSpace(clientIP) == "" {
		clientIP = "-"
	}
	subject := fmt.Sprintf("Atur Ulang Kata Sandi Akun PROViO (Berlaku %d Menit)", mins)
	htmlBody := buildPasswordResetHTML(toEmail, resetURL, clientIP, reqAt, expStr, mins, m.FromAddress())
	textBody := fmt.Sprintf(
		"Halo %s,\n\nKami menerima permintaan untuk mengatur ulang kata sandi akun PROViO Anda.\nBuka tautan sekali pakai berikut untuk membuat kata sandi baru (berlaku %d menit hingga %s):\n\n%s\n\nWaktu Permintaan: %s\nAlamat IP: %s\n\nJika Anda tidak meminta pengaturan ulang kata sandi, abaikan email ini.\n\n-- PROViO (%s)",
		toEmail, mins, expStr, resetURL, reqAt, clientIP, m.FromAddress(),
	)

	err := m.sendMultipart(ctx, m.cfg.From, toEmail, subject, htmlBody, textBody)
	if err != nil && !strings.EqualFold(m.cfg.From, m.cfg.Username) && m.cfg.Username != "" {
		err = m.sendMultipart(ctx, m.cfg.Username, toEmail, subject, htmlBody, textBody)
	}
	return err
}

func buildPasswordResetHTML(toEmail, resetURL, clientIP, requestedAt, expiresAt string, validMins int, footerEmail string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="id">
<head><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;">
  <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:36px 12px;">
    <tr><td align="center">
      <table width="560" cellpadding="0" cellspacing="0" style="max-width:560px;width:100%%;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0;box-shadow:0 6px 24px rgba(15,23,42,0.06);">
        <tr>
          <td style="background:#0f172a;padding:24px 36px;">
            <span style="display:inline-block;color:#ffffff;font-size:19px;font-weight:800;letter-spacing:0.4px;">PROViO</span>
            <span style="color:#94a3b8;font-size:12px;margin-left:8px;">· Pemulihan Kata Sandi Akun</span>
          </td>
        </tr>
        <tr>
          <td style="padding:34px 36px 28px;">
            <h2 style="margin:0 0 10px;color:#0f172a;font-size:20px;font-weight:700;">Atur Ulang Kata Sandi Anda</h2>
            <p style="margin:0 0 18px;color:#475569;font-size:14.5px;line-height:1.65;">
              Halo <strong>%s</strong>,<br>
              Kami menerima permintaan untuk mengatur ulang kata sandi akun PROViO Anda. Klik tombol di bawah untuk membuat kata sandi baru (tautan ini <strong>sekali pakai</strong> dan hanya berlaku <strong>%d menit</strong>):
            </p>
            <div style="text-align:center;margin:26px 0;">
              <a href="%s" style="display:inline-block;background:#007aff;color:#ffffff;text-decoration:none;font-size:14.5px;font-weight:700;padding:13px 28px;border-radius:10px;">
                Buat Kata Sandi Baru
              </a>
            </div>
            <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;padding:14px 16px;margin-bottom:20px;font-size:12.5px;color:#334155;">
              <tr><td style="padding:3px 0;color:#64748b;width:140px;">Waktu Permintaan</td><td style="padding:3px 0;font-weight:600;">%s</td></tr>
              <tr><td style="padding:3px 0;color:#64748b;">Kedaluwarsa Pada</td><td style="padding:3px 0;font-weight:600;color:#dc2626;">%s</td></tr>
              <tr><td style="padding:3px 0;color:#64748b;">Alamat IP Peminta</td><td style="padding:3px 0;font-family:ui-monospace,monospace;">%s</td></tr>
            </table>
            <p style="margin:0 0 8px;color:#64748b;font-size:12px;line-height:1.6;">
              Jika tombol di atas tidak dapat diklik, salin dan buka tautan berikut di browser Anda:
            </p>
            <p style="margin:0 0 18px;word-break:break-all;font-family:ui-monospace,monospace;font-size:11.5px;color:#1d4ed8;background:#eff6ff;padding:10px 12px;border-radius:8px;border:1px solid #dbeafe;">
              %s
            </p>
            <p style="margin:0;color:#64748b;font-size:12px;line-height:1.6;">
              🔒 Tim PROViO tidak pernah meminta kata sandi atau tautan reset Anda. Jika Anda tidak meminta pengaturan ulang kata sandi, abaikan email ini — kata sandi Anda tetap aman.
            </p>
          </td>
        </tr>
        <tr>
          <td style="background:#f8fafc;padding:18px 36px;border-top:1px solid #e2e8f0;text-align:center;">
            <p style="margin:0;color:#94a3b8;font-size:12px;">
              © 2026 PROViO · %s<br>
              Email keamanan otomatis — mohon tidak membalas pesan ini.
            </p>
          </td>
        </tr>
      </table>
    </td></tr>
  </table>
</body>
</html>`,
		html.EscapeString(toEmail),
		validMins,
		html.EscapeString(resetURL),
		html.EscapeString(requestedAt),
		html.EscapeString(expiresAt),
		html.EscapeString(clientIP),
		html.EscapeString(resetURL),
		html.EscapeString(footerEmail),
	)
}

func (m *Mailer) sendMultipart(ctx context.Context, headerFromAddr, toEmail, subject, htmlBody, textBody string) error {
	return m.deliver(ctx, headerFromAddr, toEmail, buildReportMessage(m.cfg.FromName, headerFromAddr, toEmail, subject, htmlBody, textBody))
}

func (m *Mailer) sendHTML(ctx context.Context, headerFromAddr, toEmail, subject, htmlBody string) error {
	return m.deliver(ctx, headerFromAddr, toEmail, buildMIMEMessage(m.cfg.FromName, headerFromAddr, m.cfg.Host, toEmail, subject, htmlBody))
}

// deliver sends one complete MIME message to one recipient.
func (m *Mailer) deliver(ctx context.Context, headerFromAddr, toEmail, msg string) error {
	addr := net.JoinHostPort(m.cfg.Host, m.cfg.Port)
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: m.cfg.Host,
	}
	dialer := &net.Dialer{Timeout: 12 * time.Second}

	var (
		client *smtp.Client
		conn   net.Conn
		err    error
	)
	if m.cfg.Port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
		if err != nil {
			return fmt.Errorf("mailer: tls dial %s failed: %w", addr, err)
		}
		defer conn.Close()
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		} else {
			_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
		}
		client, err = smtp.NewClient(conn, m.cfg.Host)
		if err != nil {
			return fmt.Errorf("mailer: smtp client failed: %w", err)
		}
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("mailer: dial %s failed: %w", addr, err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
		client, err = smtp.NewClient(conn, m.cfg.Host)
		if err != nil {
			return fmt.Errorf("mailer: smtp client failed: %w", err)
		}
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				_ = client.Close()
				return fmt.Errorf("mailer: starttls failed: %w", err)
			}
		}
	}
	defer func() { _ = client.Quit() }()

	auth := &plainAuth{username: m.cfg.Username, password: m.cfg.password}
	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("mailer: smtp auth failed: %w", err)
	}

	envelopeSender := m.cfg.Username
	if envelopeSender == "" {
		envelopeSender = headerFromAddr
	}
	if err := client.Mail(envelopeSender); err != nil {
		return fmt.Errorf("mailer: MAIL FROM failed: %w", err)
	}
	if err := client.Rcpt(strings.TrimSpace(toEmail)); err != nil {
		return fmt.Errorf("mailer: RCPT TO failed: %w", err)
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA failed: %w", err)
	}
	if _, err := fmt.Fprint(wc, msg); err != nil {
		_ = wc.Close()
		return fmt.Errorf("mailer: write body failed: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("mailer: finalize DATA failed: %w", err)
	}
	return nil
}

func buildMIMEMessage(fromName, fromAddr, host, toAddr, subject, htmlBody string) string {
	msgIDBytes := make([]byte, 12)
	_, _ = rand.Read(msgIDBytes)
	domain := host
	if at := strings.IndexByte(fromAddr, '@'); at > 0 && at+1 < len(fromAddr) {
		domain = fromAddr[at+1:]
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("From: %s <%s>\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeader(fromName)), sanitizeHeader(fromAddr)))
	sb.WriteString(fmt.Sprintf("To: <%s>\r\n", sanitizeHeader(toAddr)))
	sb.WriteString(fmt.Sprintf("Subject: %s\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeader(subject))))
	sb.WriteString(fmt.Sprintf("Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z)))
	sb.WriteString(fmt.Sprintf("Message-ID: <%s@%s>\r\n", hex.EncodeToString(msgIDBytes), sanitizeHeader(domain)))
	sb.WriteString("MIME-Version: 1.0\r\n")
	sb.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
	sb.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	sb.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&sb)
	_, _ = qp.Write([]byte(htmlBody))
	_ = qp.Close()
	sb.WriteString("\r\n")
	return sb.String()
}

func sanitizeHeader(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(s))
}

func buildLoginOTPHTML(toEmail, otpCode, deviceLabel, clientIP, timestampStr, footerEmail string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="id">
<head><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;">
  <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:36px 12px;">
    <tr><td align="center">
      <table width="560" cellpadding="0" cellspacing="0" style="max-width:560px;width:100%%;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0;box-shadow:0 6px 24px rgba(15,23,42,0.06);">
        <tr>
          <td style="background:#0f172a;padding:24px 36px;">
            <span style="display:inline-block;color:#ffffff;font-size:19px;font-weight:800;letter-spacing:0.4px;">PROViO</span>
            <span style="color:#94a3b8;font-size:12px;margin-left:8px;">· PROVIO Security</span>
          </td>
        </tr>
        <tr>
          <td style="padding:34px 36px 28px;">
            <h2 style="margin:0 0 10px;color:#0f172a;font-size:21px;font-weight:700;">Verifikasi Perangkat Baru</h2>
            <p style="margin:0 0 20px;color:#475569;font-size:14.5px;line-height:1.65;">
              Halo <strong>%s</strong>,<br>
              Kami mendeteksi permintaan masuk ke akun PROViO Anda menggunakan kata sandi dari perangkat atau browser yang belum dikenali. Masukkan kode OTP 6 digit berikut untuk melanjutkan:
            </p>
            <div style="margin:24px 0;padding:20px;background:#eff6ff;border:1px solid #bfdbfe;border-radius:14px;text-align:center;">
              <div style="font-size:11px;font-weight:700;letter-spacing:0.12em;text-transform:uppercase;color:#1d4ed8;margin-bottom:6px;">Kode Verifikasi Sekali Pakai (OTP)</div>
              <div style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:34px;font-weight:800;letter-spacing:9px;color:#0f172a;">%s</div>
            </div>
            <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:10px;padding:14px 18px;margin-bottom:18px;font-size:13px;color:#334155;">
              <tr><td style="padding:3px 0;color:#64748b;width:110px;">Perangkat</td><td style="padding:3px 0;font-weight:600;">%s</td></tr>
              <tr><td style="padding:3px 0;color:#64748b;">Alamat IP</td><td style="padding:3px 0;font-family:ui-monospace,monospace;">%s</td></tr>
              <tr><td style="padding:3px 0;color:#64748b;">Waktu</td><td style="padding:3px 0;">%s</td></tr>
            </table>
            <p style="margin:0;color:#64748b;font-size:12.5px;line-height:1.6;">
              ⏱ Kode ini berlaku selama <strong>5 menit</strong>.<br>
              🔒 Jika Anda tidak merasa melakukan login ini, segera ganti kata sandi akun Anda dan jangan bagikan kode ini kepada siapa pun.
            </p>
          </td>
        </tr>
        <tr>
          <td style="background:#f8fafc;padding:18px 36px;border-top:1px solid #e2e8f0;text-align:center;">
            <p style="margin:0;color:#94a3b8;font-size:12px;">
              © 2026 PROViO · %s<br>
              Email keamanan otomatis — mohon tidak membalas pesan ini.
            </p>
          </td>
        </tr>
      </table>
    </td></tr>
  </table>
</body>
</html>`,
		html.EscapeString(toEmail),
		html.EscapeString(otpCode),
		html.EscapeString(deviceLabel),
		html.EscapeString(clientIP),
		html.EscapeString(timestampStr),
		html.EscapeString(footerEmail),
	)
}

func formatModuleBadges(mods []string) string {
	labels := map[string]string{
		"PROVIO":   "PROViO Inventory (Central Inventory & Warehouse)",
		"COMMERCE": "PROViO Commerce (PROVIO Omnichannel & Mini POS)",
		"PROCURE":  "PROViO Procure (Purchasing & HPP)",
		"INSIGHT":  "PROViO Insight (Analytics & BI)",
		"GROWTH":   "PROViO Growth (Marketing & Ads Automation)",
		"FINANCE":  "PROViO Finance (Financial & Cost Management)",
	}
	var items []string
	for _, m := range mods {
		up := strings.ToUpper(strings.TrimSpace(m))
		if lbl, ok := labels[up]; ok {
			items = append(items, lbl)
		} else if up != "" {
			items = append(items, up)
		}
	}
	if len(items) == 0 {
		return "PROViO Inventory"
	}
	return strings.Join(items, " · ")
}

func buildMemberInvitationHTML(in InviteEmailInput, sellerName, footerEmail string) string {
	wib := time.FixedZone("WIB", 7*3600)
	expStr := in.ExpiresAt.In(wib).Format("02 Jan 2006 · 15:04 WIB")
	storeDesc := "Semua Store pada Seller"
	if strings.EqualFold(strings.TrimSpace(in.StoreAccessScope), "SELECTED_STORES") && len(in.AllowedStoreCodes) > 0 {
		storeDesc = "Store Terpilih: " + strings.Join(in.AllowedStoreCodes, ", ")
	}
	inviter := strings.TrimSpace(in.InviterEmail)
	if inviter == "" {
		inviter = "Business Owner"
	}
	roleName := strings.TrimSpace(in.RoleName)
	if roleName == "" {
		roleName = "Member"
	}
	modText := formatModuleBadges(in.AllowedModules)

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="id">
<head><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;">
  <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:36px 12px;">
    <tr><td align="center">
      <table width="580" cellpadding="0" cellspacing="0" style="max-width:580px;width:100%%;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0;box-shadow:0 6px 24px rgba(15,23,42,0.06);">
        <tr>
          <td style="background:#0f172a;padding:24px 36px;">
            <span style="display:inline-block;color:#ffffff;font-size:19px;font-weight:800;letter-spacing:0.4px;">PROViO</span>
            <span style="color:#94a3b8;font-size:12px;margin-left:8px;">· Undangan Akses Member</span>
          </td>
        </tr>
        <tr>
          <td style="padding:34px 36px 28px;">
            <h2 style="margin:0 0 10px;color:#0f172a;font-size:21px;font-weight:700;">Anda Diundang Bergabung ke %s</h2>
            <p style="margin:0 0 20px;color:#475569;font-size:14.5px;line-height:1.65;">
              Halo <strong>%s</strong>,<br>
              <strong>%s</strong> telah mengundang Anda sebagai anggota tim pada organisasi <strong>%s</strong> di ekosistem <strong>PROViO</strong>. Klik tombol verifikasi di bawah untuk mengaktifkan akun dan mengatur kata sandi Anda:
            </p>
            <table width="100%%" cellpadding="0" cellspacing="0" style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;padding:16px 18px;margin-bottom:24px;font-size:13px;color:#334155;">
              <tr><td style="padding:4px 0;color:#64748b;width:130px;">Organisasi Seller</td><td style="padding:4px 0;font-weight:700;color:#0f172a;">%s</td></tr>
              <tr><td style="padding:4px 0;color:#64748b;">Role Jabatan</td><td style="padding:4px 0;font-weight:600;color:#1d4ed8;">%s</td></tr>
              <tr><td style="padding:4px 0;color:#64748b;">Akses Fitur</td><td style="padding:4px 0;font-weight:600;">%s</td></tr>
              <tr><td style="padding:4px 0;color:#64748b;">Cakupan Store</td><td style="padding:4px 0;">%s</td></tr>
              <tr><td style="padding:4px 0;color:#64748b;">Berlaku Hingga</td><td style="padding:4px 0;">%s</td></tr>
            </table>
            <div style="text-align:center;margin:26px 0;">
              <a href="%s" style="display:inline-block;background:#2563eb;color:#ffffff;text-decoration:none;font-size:14.5px;font-weight:700;padding:13px 28px;border-radius:10px;">
                Verifikasi Email &amp; Aktifkan Akun
              </a>
            </div>
            <p style="margin:0 0 8px;color:#64748b;font-size:12px;line-height:1.6;">
              Jika tombol di atas tidak dapat diklik, salin dan buka tautan berikut di browser Anda:
            </p>
            <p style="margin:0 0 18px;word-break:break-all;font-family:ui-monospace,monospace;font-size:11.5px;color:#1d4ed8;background:#eff6ff;padding:10px 12px;border-radius:8px;border:1px solid #dbeafe;">
              %s
            </p>
            <p style="margin:0;color:#64748b;font-size:12px;line-height:1.6;">
              🔒 Tautan verifikasi ini hanya berlaku satu kali. Jika Anda tidak mengenali organisasi pengundang ini, abaikan email ini.
            </p>
          </td>
        </tr>
        <tr>
          <td style="background:#f8fafc;padding:18px 36px;border-top:1px solid #e2e8f0;text-align:center;">
            <p style="margin:0;color:#94a3b8;font-size:12px;">
              © 2026 PROViO · %s<br>
              Email undangan otomatis — mohon tidak membalas pesan ini.
            </p>
          </td>
        </tr>
      </table>
    </td></tr>
  </table>
</body>
</html>`,
		html.EscapeString(sellerName),
		html.EscapeString(in.ToEmail),
		html.EscapeString(inviter),
		html.EscapeString(sellerName),
		html.EscapeString(sellerName),
		html.EscapeString(roleName),
		html.EscapeString(modText),
		html.EscapeString(storeDesc),
		html.EscapeString(expStr),
		html.EscapeString(in.VerifyURL),
		html.EscapeString(in.VerifyURL),
		html.EscapeString(footerEmail),
	)
}
