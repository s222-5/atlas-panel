package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	c := DefaultConfig()

	if c.ListenAddr != ":2024" {
		t.Errorf("ListenAddr = %q, want :2024", c.ListenAddr)
	}
	if c.SessionLifetime != 12*time.Hour {
		t.Errorf("SessionLifetime = %v, want 12h", c.SessionLifetime)
	}
	if c.InactivityTimeout != 30*time.Minute {
		t.Errorf("InactivityTimeout = %v, want 30m", c.InactivityTimeout)
	}
	if c.RootModeDefaultDuration != 10*time.Minute {
		t.Errorf("RootModeDefaultDuration = %v, want 10m", c.RootModeDefaultDuration)
	}
	if c.UndoRetentionDays != 7 {
		t.Errorf("UndoRetentionDays = %d, want 7", c.UndoRetentionDays)
	}
	if c.UndoMaxSizeBytes != 5*1024*1024*1024 {
		t.Errorf("UndoMaxSizeBytes = %d, want 5GB", c.UndoMaxSizeBytes)
	}
	if c.LogLevel != "info" || c.Language != "en" {
		t.Errorf("LogLevel/Language = %q/%q, want info/en", c.LogLevel, c.Language)
	}

	if runtime.GOOS == "linux" {
		if c.DataDir != "/var/lib/atlas-panel" {
			t.Errorf("DataDir = %q, want /var/lib/atlas-panel", c.DataDir)
		}
		if c.SocketPath != "/var/run/atlas-panel.sock" {
			t.Errorf("SocketPath = %q, want /var/run/atlas-panel.sock", c.SocketPath)
		}
	} else {
		if c.DataDir != "./data" {
			t.Errorf("DataDir = %q, want ./data", c.DataDir)
		}
		if c.SocketPath != "./data/atlas-panel.sock" {
			t.Errorf("SocketPath = %q, want ./data/atlas-panel.sock", c.SocketPath)
		}
	}
}

func TestLoadYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `# Atlas test config
listen_addr: ":8080"
session_lifetime: 2h
inactivity_timeout: 5m
root_mode_default_duration: 15m
undo_retention_days: 30
undo_max_size_bytes: 1048576
log_level: debug
language: tr
data_dir: "/srv/atlas"
tls_cert_file: 'cert.pem'
unknown_key: ignored
this line has no colon
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	c := DefaultConfig()
	if err := c.loadYAML(path); err != nil {
		t.Fatalf("loadYAML: %v", err)
	}

	if c.ListenAddr != ":8080" {
		t.Errorf("ListenAddr = %q, want :8080", c.ListenAddr)
	}
	if c.SessionLifetime != 2*time.Hour {
		t.Errorf("SessionLifetime = %v, want 2h", c.SessionLifetime)
	}
	if c.InactivityTimeout != 5*time.Minute {
		t.Errorf("InactivityTimeout = %v, want 5m", c.InactivityTimeout)
	}
	if c.RootModeDefaultDuration != 15*time.Minute {
		t.Errorf("RootModeDefaultDuration = %v, want 15m", c.RootModeDefaultDuration)
	}
	if c.UndoRetentionDays != 30 {
		t.Errorf("UndoRetentionDays = %d, want 30", c.UndoRetentionDays)
	}
	if c.UndoMaxSizeBytes != 1048576 {
		t.Errorf("UndoMaxSizeBytes = %d, want 1048576", c.UndoMaxSizeBytes)
	}
	if c.LogLevel != "debug" || c.Language != "tr" {
		t.Errorf("LogLevel/Language = %q/%q, want debug/tr", c.LogLevel, c.Language)
	}
	if c.DataDir != "/srv/atlas" {
		t.Errorf("DataDir = %q, want /srv/atlas (quotes stripped)", c.DataDir)
	}
	if c.TLSCertFile != "cert.pem" {
		t.Errorf("TLSCertFile = %q, want cert.pem (quotes stripped)", c.TLSCertFile)
	}
}

func TestLoadYAMLInvalidValuesKeepDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `session_lifetime: notaduration
undo_retention_days: abc
undo_max_size_bytes: xyz
log_level: warn
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	want := DefaultConfig()
	c := DefaultConfig()
	if err := c.loadYAML(path); err != nil {
		t.Fatalf("loadYAML: %v", err)
	}

	if c.SessionLifetime != want.SessionLifetime {
		t.Errorf("SessionLifetime = %v, want default %v", c.SessionLifetime, want.SessionLifetime)
	}
	if c.UndoRetentionDays != want.UndoRetentionDays {
		t.Errorf("UndoRetentionDays = %d, want default %d", c.UndoRetentionDays, want.UndoRetentionDays)
	}
	if c.UndoMaxSizeBytes != want.UndoMaxSizeBytes {
		t.Errorf("UndoMaxSizeBytes = %d, want default %d", c.UndoMaxSizeBytes, want.UndoMaxSizeBytes)
	}
	// Valid keys in the same file are still applied.
	if c.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn", c.LogLevel)
	}
}

func TestLoadYAMLMissingFile(t *testing.T) {
	c := DefaultConfig()
	if err := c.loadYAML(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("loadYAML(missing) = nil, want error")
	}
}

func TestApplyEnv(t *testing.T) {
	env := map[string]string{
		"ATLAS_LISTEN_ADDR":         ":9999",
		"ATLAS_TLS_CERT":            "/c.pem",
		"ATLAS_TLS_KEY":             "/k.pem",
		"ATLAS_DATA_DIR":            "/tmp/atlas-test",
		"ATLAS_SOCKET_PATH":         "/tmp/atlas.sock",
		"ATLAS_SESSION_LIFETIME":    "3h",
		"ATLAS_INACTIVITY_TIMEOUT":  "7m",
		"ATLAS_ROOT_MODE_DURATION":  "4m",
		"ATLAS_UNDO_RETENTION_DAYS": "14",
		"ATLAS_UNDO_MAX_SIZE":       "2048",
		"ATLAS_LOG_LEVEL":           "warn",
		"ATLAS_LANGUAGE":            "tr",
	}
	for k, v := range env {
		t.Setenv(k, v)
	}

	c := DefaultConfig()
	c.applyEnv()

	if c.ListenAddr != ":9999" {
		t.Errorf("ListenAddr = %q, want :9999", c.ListenAddr)
	}
	if c.TLSCertFile != "/c.pem" || c.TLSKeyFile != "/k.pem" {
		t.Errorf("TLS files = %q/%q", c.TLSCertFile, c.TLSKeyFile)
	}
	if c.DataDir != "/tmp/atlas-test" || c.SocketPath != "/tmp/atlas.sock" {
		t.Errorf("paths = %q/%q", c.DataDir, c.SocketPath)
	}
	if c.SessionLifetime != 3*time.Hour || c.InactivityTimeout != 7*time.Minute {
		t.Errorf("durations = %v/%v", c.SessionLifetime, c.InactivityTimeout)
	}
	if c.RootModeDefaultDuration != 4*time.Minute {
		t.Errorf("RootModeDefaultDuration = %v, want 4m", c.RootModeDefaultDuration)
	}
	if c.UndoRetentionDays != 14 || c.UndoMaxSizeBytes != 2048 {
		t.Errorf("undo = %d/%d", c.UndoRetentionDays, c.UndoMaxSizeBytes)
	}
	if c.LogLevel != "warn" || c.Language != "tr" {
		t.Errorf("LogLevel/Language = %q/%q", c.LogLevel, c.Language)
	}
}

func TestSetIgnoresUnknownKey(t *testing.T) {
	c := DefaultConfig()
	want := *c
	c.set("bogus_key", "value")
	if !reflect.DeepEqual(*c, want) {
		t.Fatal("unknown key changed the config")
	}
}

func TestLoadWithoutConfigFile(t *testing.T) {
	// Skip if a candidate config file exists in the working directory.
	for _, p := range configFilePaths() {
		if _, err := os.Stat(p); err == nil {
			t.Skipf("candidate config file present: %s", p)
		}
	}
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ListenAddr != ":2024" {
		t.Fatalf("ListenAddr = %q, want default :2024", c.ListenAddr)
	}
}
