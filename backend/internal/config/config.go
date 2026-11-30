// Package config reads the configuration of Penny from PENNY_ environment
// variables. This file is the one list of them; .env.example and the README
// repeat it for people.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"
	_ "time/tzdata" // the image has no zoneinfo: embed it
)

// Clock is a time of day.
type Clock struct{ Hour, Minute int }

// Config is the whole configuration of the server.
type Config struct {
	// Listen is the address the HTTP server listens on.
	Listen string
	// DBPath is the SQLite database file.
	DBPath string
	// Location is the zone "today" is computed in.
	Location *time.Location
	// RecurringAt is when the daily run of the recurring series starts.
	RecurringAt Clock
	// SecureCookies sets the Secure flag on the session cookie.
	SecureCookies bool
	// ClientIPHeader names the header with the client address behind a
	// trusted proxy; empty uses the connection's address.
	ClientIPHeader string
	// SessionTTL is the fixed lifetime of a browser session.
	SessionTTL time.Duration
	// StaticDir is the built frontend; empty serves the API only.
	StaticDir string
	LogLevel  slog.Level
}

// Defaults is the configuration with no variable set.
func Defaults() Config {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		panic(err) // embedded with time/tzdata
	}
	return Config{
		Listen:        ":8080",
		DBPath:        "penny.db",
		Location:      rome,
		RecurringAt:   Clock{Hour: 6},
		SecureCookies: true,
		SessionTTL:    168 * time.Hour,
		LogLevel:      slog.LevelInfo,
	}
}

// Load builds the configuration from the environment. An unset or empty
// variable keeps its default; an unusable one is an error that starts with
// the variable's name.
func Load(getenv func(string) string) (Config, error) {
	c := Defaults()
	bad := func(name, value, want string) error {
		return fmt.Errorf("%s: %q is not %s", name, value, want)
	}

	if v := getenv("PENNY_LISTEN"); v != "" {
		if _, port, err := net.SplitHostPort(v); err != nil || port == "" {
			return Config{}, bad("PENNY_LISTEN", v, "an address like :8080 or 127.0.0.1:8080")
		}
		c.Listen = v
	}
	if v := getenv("PENNY_DB_PATH"); v != "" {
		c.DBPath = v
	}
	if v := getenv("PENNY_TIMEZONE"); v != "" {
		loc, err := time.LoadLocation(v)
		if err != nil {
			return Config{}, bad("PENNY_TIMEZONE", v, "a time zone like Europe/Rome")
		}
		c.Location = loc
	}
	if v := getenv("PENNY_RECURRING_TIME"); v != "" {
		t, err := time.Parse("15:04", v)
		if err != nil {
			return Config{}, bad("PENNY_RECURRING_TIME", v, "a time like 06:00")
		}
		c.RecurringAt = Clock{Hour: t.Hour(), Minute: t.Minute()}
	}
	if v := getenv("PENNY_SECURE_COOKIES"); v != "" {
		switch v {
		case "true":
			c.SecureCookies = true
		case "false":
			c.SecureCookies = false
		default:
			return Config{}, bad("PENNY_SECURE_COOKIES", v, "true or false")
		}
	}
	if v := getenv("PENNY_CLIENT_IP_HEADER"); v != "" {
		c.ClientIPHeader = v
	}
	if v := getenv("PENNY_SESSION_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute {
			return Config{}, bad("PENNY_SESSION_TTL", v, "a duration of at least 1m, like 168h")
		}
		c.SessionTTL = d
	}
	if v := getenv("PENNY_STATIC_DIR"); v != "" {
		c.StaticDir = v
	}
	if v := getenv("PENNY_LOG_LEVEL"); v != "" {
		var l slog.Level
		if err := l.UnmarshalText([]byte(strings.ToUpper(v))); err != nil || !validLevel(v) {
			return Config{}, bad("PENNY_LOG_LEVEL", v, "debug, info, warn or error")
		}
		c.LogLevel = l
	}
	return c, nil
}

func validLevel(v string) bool {
	switch strings.ToLower(v) {
	case "debug", "info", "warn", "error":
		return true
	}
	return false
}
