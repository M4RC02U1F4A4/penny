package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":8080" || c.DBPath != "penny.db" || c.StaticDir != "" {
		t.Errorf("listen/db/static: %q %q %q", c.Listen, c.DBPath, c.StaticDir)
	}
	if c.Location.String() != "Europe/Rome" {
		t.Errorf("location: %s", c.Location)
	}
	if c.RecurringAt.Hour != 6 || c.RecurringAt.Minute != 0 {
		t.Errorf("recurring at: %+v", c.RecurringAt)
	}
	if !c.SecureCookies || c.ClientIPHeader != "" {
		t.Errorf("cookies/ip header: %v %q", c.SecureCookies, c.ClientIPHeader)
	}
	if c.SessionTTL != 168*time.Hour {
		t.Errorf("session ttl: %s", c.SessionTTL)
	}
	if c.LogLevel != slog.LevelInfo {
		t.Errorf("log level: %s", c.LogLevel)
	}
}

func TestLoadValues(t *testing.T) {
	c, err := Load(env(map[string]string{
		"PENNY_LISTEN":           "127.0.0.1:9000",
		"PENNY_DB_PATH":          "/tmp/x.db",
		"PENNY_TIMEZONE":         "UTC",
		"PENNY_RECURRING_TIME":   "23:45",
		"PENNY_SECURE_COOKIES":   "false",
		"PENNY_CLIENT_IP_HEADER": "X-Forwarded-For",
		"PENNY_SESSION_TTL":      "12h",
		"PENNY_STATIC_DIR":       "/app/static",
		"PENNY_LOG_LEVEL":        "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:9000" || c.DBPath != "/tmp/x.db" || c.Location.String() != "UTC" ||
		c.RecurringAt.Hour != 23 || c.RecurringAt.Minute != 45 || c.SecureCookies ||
		c.ClientIPHeader != "X-Forwarded-For" || c.SessionTTL != 12*time.Hour ||
		c.StaticDir != "/app/static" || c.LogLevel != slog.LevelDebug {
		t.Errorf("got %+v", c)
	}
}

func TestLoadInvalid(t *testing.T) {
	for name, value := range map[string]string{
		"PENNY_LISTEN":         "8080",
		"PENNY_TIMEZONE":       "Mars/Base",
		"PENNY_RECURRING_TIME": "25:00",
		"PENNY_SESSION_TTL":    "-1h",
		"PENNY_SECURE_COOKIES": "maybe",
		"PENNY_LOG_LEVEL":      "loud",
	} {
		_, err := Load(env(map[string]string{name: value}))
		if err == nil || !strings.HasPrefix(err.Error(), name+":") {
			t.Errorf("%s=%s: error %v does not name the variable", name, value, err)
		}
	}
}
