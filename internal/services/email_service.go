package services

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/repository"
)

// EmailService sends transactional mail over SMTP; settings live in app_config.
type EmailService struct {
	configRepo *repository.ConfigRepository
}

func NewEmailService(configRepo *repository.ConfigRepository) *EmailService {
	return &EmailService{configRepo: configRepo}
}

type SMTPConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	HasPass  bool   `json:"hasPassword"`
	From     string `json:"from"`
	TLSMode  string `json:"tlsMode"` // tls, starttls, none
}

func (s *EmailService) get(ctx context.Context, key string) string {
	v, _ := s.configRepo.GetAppConfig(ctx, key)
	return v
}

func (s *EmailService) GetConfig(ctx context.Context) SMTPConfig {
	cfg := SMTPConfig{
		Enabled:  s.get(ctx, "smtp_enabled") == "true",
		Host:     s.get(ctx, "smtp_host"),
		Username: s.get(ctx, "smtp_username"),
		From:     s.get(ctx, "smtp_from"),
		TLSMode:  s.get(ctx, "smtp_tls"),
	}
	cfg.Port, _ = strconv.Atoi(s.get(ctx, "smtp_port"))
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = "starttls"
	}
	cfg.HasPass = s.get(ctx, "smtp_password") != ""
	return cfg
}

func (s *EmailService) SaveConfig(ctx context.Context, cfg SMTPConfig) error {
	if cfg.Host == "" || cfg.From == "" {
		return errors.New("SMTP host and sender address are required")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = 587
	}
	if cfg.TLSMode != "tls" && cfg.TLSMode != "starttls" && cfg.TLSMode != "none" {
		cfg.TLSMode = "starttls"
	}
	values := map[string]string{
		"smtp_enabled":  strconv.FormatBool(cfg.Enabled),
		"smtp_host":     cfg.Host,
		"smtp_port":     strconv.Itoa(cfg.Port),
		"smtp_username": cfg.Username,
		"smtp_from":     cfg.From,
		"smtp_tls":      cfg.TLSMode,
	}
	for k, v := range values {
		if err := s.configRepo.SetAppConfig(ctx, k, v); err != nil {
			return err
		}
	}
	if cfg.Password != "" {
		enc, err := config.EncryptText(cfg.Password)
		if err != nil {
			return err
		}
		return s.configRepo.SetAppConfig(ctx, "smtp_password", enc)
	}
	return nil
}

func (s *EmailService) password(ctx context.Context) string {
	enc := s.get(ctx, "smtp_password")
	if enc == "" {
		return ""
	}
	plain, err := config.DecryptText(enc)
	if err != nil {
		return ""
	}
	return plain
}

// Enabled reports whether outgoing mail is configured and switched on.
func (s *EmailService) Enabled(ctx context.Context) bool {
	cfg := s.GetConfig(ctx)
	return cfg.Enabled && cfg.Host != "" && cfg.From != ""
}

type smtpTarget struct {
	host, addr, username, password, tlsMode string
}

func (s *EmailService) target(ctx context.Context) (smtpTarget, SMTPConfig, error) {
	cfg := s.GetConfig(ctx)
	if cfg.Host == "" || cfg.From == "" {
		return smtpTarget{}, cfg, errors.New("SMTP is not configured")
	}
	return smtpTarget{
		host:     cfg.Host,
		addr:     net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		username: cfg.Username,
		password: s.password(ctx),
		tlsMode:  cfg.TLSMode,
	}, cfg, nil
}

func buildMessage(from, to, subject, body string) []byte {
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"Date: " + time.Now().Format(time.RFC1123Z),
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
}

func (s *EmailService) Send(ctx context.Context, to, subject, html string) error {
	t, cfg, err := s.target(ctx)
	if err != nil {
		return err
	}

	conn, err := net.DialTimeout("tcp", t.addr, 10*time.Second)
	if err != nil {
		return err
	}
	if t.tlsMode == "tls" {
		conn = tls.Client(conn, &tls.Config{ServerName: t.host, MinVersion: tls.VersionTLS12})
	}
	client, err := smtp.NewClient(conn, t.host)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()

	if t.tlsMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: t.host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if t.username != "" && t.password != "" {
		if err := client.Auth(smtp.PlainAuth("", t.username, t.password, t.host)); err != nil {
			return err
		}
	}
	if err := client.Mail(cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(buildMessage(cfg.From, to, subject, html)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func (s *EmailService) SendVerification(ctx context.Context, to, username, link string) error {
	body := fmt.Sprintf(`<div style="font-family:Arial,sans-serif;max-width:520px;margin:0 auto;padding:24px;color:#0f172a">
<h2 style="font-size:18px">Verify your Hephaestus Control Panel email</h2>
<p style="font-size:14px;line-height:1.6">Hi <strong>%s</strong>, confirm this address for your HCP account by clicking the button below. The link expires in 24 hours.</p>
<p style="margin:24px 0"><a href="%s" style="background:#2563eb;color:#fff;text-decoration:none;padding:10px 18px;border-radius:8px;font-size:14px;font-weight:bold">Verify Email</a></p>
<p style="font-size:12px;color:#64748b">If the button does not work, open: <br>%s</p>
<p style="font-size:12px;color:#64748b">If you did not expect this email, you can ignore it.</p>
</div>`, username, link, link)
	return s.Send(ctx, to, "Verify your HCP email address", body)
}
