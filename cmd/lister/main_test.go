package main

import (
	"strings"
	"testing"

	"lister/internal/mail"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestConfigDevUsesLogMailer(t *testing.T) {
	c, err := loadConfig(envOf(map[string]string{"LISTER_DEV": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.mailer.(mail.Log); !ok {
		t.Fatalf("mailer = %T", c.mailer)
	}
}

func TestConfigProductionNeedsResend(t *testing.T) {
	_, err := loadConfig(envOf(map[string]string{"LISTER_BASE_URL": "https://li.uselister.com"}))
	if err == nil || !strings.Contains(err.Error(), "LISTER_RESEND_API_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigProductionNeedsHTTPSOrigin(t *testing.T) {
	for _, base := range []string{"", "http://li.uselister.com", "https://", "https://li.uselister.com/app", "https://u@li.uselister.com"} {
		_, err := loadConfig(envOf(map[string]string{"LISTER_BASE_URL": base, "LISTER_RESEND_API_KEY": "k", "LISTER_MAIL_FROM": "a@example.com"}))
		if err == nil || !strings.Contains(err.Error(), "LISTER_BASE_URL") {
			t.Errorf("base %q: err = %v", base, err)
		}
	}
}

func TestConfigProduction(t *testing.T) {
	c, err := loadConfig(envOf(map[string]string{
		"LISTER_BASE_URL": "https://li.uselister.com/", "LISTER_RESEND_API_KEY": "k",
		"LISTER_MAIL_FROM": "lister <signin@uselister.com>", "LISTER_CLIENT_IP_HEADER": "Fly-Client-IP",
	}))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := c.mailer.(*mail.Resend)
	if !ok || r.APIKey != "k" || c.baseURL != "https://li.uselister.com" || c.clientIPHeader != "Fly-Client-IP" {
		t.Fatalf("config = %+v", c)
	}
	if c.canonicalHost != "li.uselister.com" {
		t.Fatalf("canonical host = %q", c.canonicalHost)
	}
}

func TestConfigDevHasNoCanonicalHost(t *testing.T) {
	c, _ := loadConfig(envOf(map[string]string{"LISTER_DEV": "1"}))
	if c.canonicalHost != "" {
		t.Fatalf("canonical host = %q", c.canonicalHost)
	}
}

func TestConfigLogKey(t *testing.T) {
	c, _ := loadConfig(envOf(map[string]string{"LISTER_DEV": "1", "LISTER_LOG_KEY": "secret"}))
	if string(c.logKey) != "secret" {
		t.Fatalf("log key = %q", c.logKey)
	}
	a, _ := loadConfig(envOf(map[string]string{"LISTER_DEV": "1"}))
	b, _ := loadConfig(envOf(map[string]string{"LISTER_DEV": "1"}))
	if len(a.logKey) != 32 || string(a.logKey) == string(b.logKey) {
		t.Fatalf("a missing key isn't random: %x, %x", a.logKey, b.logKey)
	}
}

func TestConfigRejectsNewlineInFrom(t *testing.T) {
	_, err := loadConfig(envOf(map[string]string{
		"LISTER_BASE_URL": "https://li.uselister.com", "LISTER_RESEND_API_KEY": "k", "LISTER_MAIL_FROM": "a@example.com\r\nBcc: x@example.com",
	}))
	if err == nil {
		t.Fatal("accepted a newline")
	}
}

func TestConfigRefusesDevOnFly(t *testing.T) {
	_, err := loadConfig(envOf(map[string]string{"LISTER_DEV": "1", "FLY_APP_NAME": "lister"}))
	if err == nil {
		t.Fatal("dev mode allowed on Fly")
	}
}

func TestConfigFlyNeedsClientIPHeader(t *testing.T) {
	_, err := loadConfig(envOf(map[string]string{
		"FLY_APP_NAME": "uselister", "LISTER_BASE_URL": "https://li.uselister.com", "LISTER_RESEND_API_KEY": "k", "LISTER_MAIL_FROM": "a@example.com",
	}))
	if err == nil || !strings.Contains(err.Error(), "LISTER_CLIENT_IP_HEADER") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigAlertEmailAndSiteOrigin(t *testing.T) {
	c, err := loadConfig(envOf(map[string]string{"LISTER_DEV": "1", "LISTER_ALERT_EMAIL": " Owner@Example.com ", "LISTER_SITE_ORIGIN": "https://uselister.com"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.alertEmail != "owner@example.com" || c.siteOrigin != "https://uselister.com" {
		t.Fatalf("config = %+v", c)
	}
	if _, err := loadConfig(envOf(map[string]string{"LISTER_DEV": "1", "LISTER_ALERT_EMAIL": "not an address"})); err == nil || !strings.Contains(err.Error(), "LISTER_ALERT_EMAIL") {
		t.Fatalf("bad alert address: err = %v", err)
	}
	for _, o := range []string{"http://uselister.com", "https://", "https://uselister.com/", "https://uselister.com/x", "https://u@uselister.com", "*"} {
		_, err := loadConfig(envOf(map[string]string{"LISTER_SITE_ORIGIN": o, "LISTER_BASE_URL": "https://li.uselister.com", "LISTER_RESEND_API_KEY": "k", "LISTER_MAIL_FROM": "a@example.com"}))
		if err == nil || !strings.Contains(err.Error(), "LISTER_SITE_ORIGIN") {
			t.Errorf("origin %q: err = %v", o, err)
		}
	}
}
