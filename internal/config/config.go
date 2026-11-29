// Package config provides YAML/env configuration loading for Atlas Panel.
package config

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration values.
type Config struct {
	// Network
	ListenAddr string `json:"listen_addr"`

	// TLS — leave empty to auto-generate a self-signed certificate.
	TLSCertFile string `json:"tls_cert_file"`
	TLSKeyFile  string `json:"tls_key_file"`

	// Paths
	DataDir    string `json:"data_dir"`
	SocketPath string `json:"socket_path"`

	// File manager (design doc §8.2) — absolute roots the panel may browse.
	// Empty means "/": the panel process's OS permissions are the boundary.
	// YAML/env value is comma-separated (e.g. "/srv,/home").
	FileRoots []string `json:"file_roots"`

	// Sessions
	SessionLifetime   time.Duration `json:"session_lifetime"`
	InactivityTimeout time.Duration `json:"inactivity_timeout"`

	// Root mode
	RootModeDefaultDuration time.Duration `json:"root_mode_default_duration"`

	// Undo engine
	UndoRetentionDays int   `json:"undo_retention_days"`
	UndoMaxSizeBytes  int64 `json:"undo_max_size_bytes"`

	SystemEventsEnabled   bool
	MonitoredPaths        []string
	ExcludePaths          []string
	UndoRequestExpiryDays int
	AllowSelfUndo         bool
	RequireSecondApprover bool
	// Logging
	LogLevel string `json:"log_level"` // debug, info, warn, error

	// i18n
	Language string `json:"language"` // "en", "tr"
}

// DefaultConfig returns sensible defaults based on the current OS.
func DefaultConfig() *Config {
	c := &Config{
		ListenAddr:              ":2024",
		SessionLifetime:         12 * time.Hour,
		InactivityTimeout:       30 * time.Minute,
		RootModeDefaultDuration: 10 * time.Minute,
		UndoRetentionDays:       7,
		UndoMaxSizeBytes:        5 * 1024 * 1024 * 1024, // 5 GB
		UndoRequestExpiryDays:   14,
		LogLevel:                "info",
		Language:                "en",
	}

	if runtime.GOOS == "linux" {
		c.DataDir = "/var/lib/atlas-panel"
		c.SocketPath = "/var/run/atlas-panel.sock"
	} else {
		c.DataDir = "./data"
		c.SocketPath = "./data/atlas-panel.sock"
	}

	return c
}

// configFilePaths returns candidate config file locations in priority order.
func configFilePaths() []string {
	paths := []string{"./config.yaml", "./config.yml"}
	if runtime.GOOS == "linux" {
		paths = append([]string{"/etc/atlas-panel/config.yaml", "/etc/atlas-panel/config.yml"}, paths...)
	}
	return paths
}

// Load reads configuration from the first available YAML file, then applies
// environment variable overrides (ATLAS_*).
func Load() (*Config, error) {
	c := DefaultConfig()

	// Try each candidate path.
	for _, p := range configFilePaths() {
		if _, err := os.Stat(p); err == nil {
			if err := c.loadYAML(p); err != nil {
				return nil, fmt.Errorf("config: parse %s: %w", p, err)
			}
			break
		}
	}

	// Environment overrides.
	c.applyEnv()
	return c, nil
}

// loadYAML is a minimal "key: value" parser — enough for flat YAML configs
// without nested objects. Lines starting with '#' are comments.
func (c *Config) loadYAML(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// Strip surrounding quotes.
		val = strings.Trim(val, `"'`)
		c.set(key, val)
	}
	return scanner.Err()
}

// applyEnv reads ATLAS_* environment variables and applies them.
func (c *Config) applyEnv() {
	envMap := map[string]string{
		"ATLAS_LISTEN_ADDR":         "listen_addr",
		"ATLAS_TLS_CERT":            "tls_cert_file",
		"ATLAS_TLS_KEY":             "tls_key_file",
		"ATLAS_DATA_DIR":            "data_dir",
		"ATLAS_SOCKET_PATH":         "socket_path",
		"ATLAS_FILE_ROOTS":          "file_roots",
		"ATLAS_SESSION_LIFETIME":    "session_lifetime",
		"ATLAS_INACTIVITY_TIMEOUT":  "inactivity_timeout",
		"ATLAS_ROOT_MODE_DURATION":  "root_mode_default_duration",
		"ATLAS_UNDO_RETENTION_DAYS": "undo_retention_days",
		"ATLAS_UNDO_MAX_SIZE":       "undo_max_size_bytes",
		"ATLAS_LOG_LEVEL":           "log_level",
		"ATLAS_LANGUAGE":            "language",
	}
	for env, key := range envMap {
		if v := os.Getenv(env); v != "" {
			c.set(key, v)
		}
	}
}

// set applies a single key/value pair to the config.
func (c *Config) set(key, val string) {
	switch key {
	case "listen_addr":
		c.ListenAddr = val
	case "tls_cert_file":
		c.TLSCertFile = val
	case "tls_key_file":
		c.TLSKeyFile = val
	case "data_dir":
		c.DataDir = val
	case "socket_path":
		c.SocketPath = val
	case "file_roots":
		c.FileRoots = nil
		for _, r := range strings.Split(val, ",") {
			if r = strings.TrimSpace(r); r != "" {
				c.FileRoots = append(c.FileRoots, r)
			}
		}
	case "session_lifetime":
		if d, err := time.ParseDuration(val); err == nil {
			c.SessionLifetime = d
		}
	case "inactivity_timeout":
		if d, err := time.ParseDuration(val); err == nil {
			c.InactivityTimeout = d
		}
	case "root_mode_default_duration":
		if d, err := time.ParseDuration(val); err == nil {
			c.RootModeDefaultDuration = d
		}
	case "undo_retention_days":
		if n, err := strconv.Atoi(val); err == nil {
			c.UndoRetentionDays = n
		}
	case "undo_max_size_bytes":
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			c.UndoMaxSizeBytes = n
		}
	case "log_level":
		c.LogLevel = val
	case "language":
		c.Language = val
	}
}
