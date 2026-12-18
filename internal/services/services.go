// Package services implements the helper-side systemd service management
// operations behind the typed IPC protocol (design doc §8.4). The helper is
// the only process that runs systemctl; the panel only ever asks for typed
// operations (design doc §4).
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/models"
)

// Runner executes a command and returns its stdout. Tests inject a fake
// runner so the package is testable on hosts without systemd; production
// uses ExecRunner.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner is the default Runner backed by os/exec. It forces a stable
// locale and disables the pager so output is parseable.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("services: %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.Bytes(), nil
}

// Supported service actions (design doc §8.4).
const (
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionRestart = "restart"
	ActionEnable  = "enable"
	ActionDisable = "disable"
)

// unitNameRe restricts unit names to safe systemctl arguments: no shell
// metacharacters, whitespace or path separators can ever reach the helper.
var unitNameRe = regexp.MustCompile(`^[A-Za-z0-9@_.\-]+$`)

// ValidUnitName reports whether s is acceptable as a systemd unit name.
// Bare names (nginx) and full unit names (nginx.service, user@1000.service)
// are both accepted. Names beginning with "-" are rejected so a crafted
// "unit" can never be parsed as a systemctl flag.
func ValidUnitName(s string) bool {
	return s != "" && len(s) <= 255 &&
		!strings.HasPrefix(s, "-") && unitNameRe.MatchString(s)
}

// ValidAction reports whether action is in the allowed set.
func ValidAction(action string) bool {
	switch action {
	case ActionStart, ActionStop, ActionRestart, ActionEnable, ActionDisable:
		return true
	}
	return false
}

// InverseAction returns the action that reverses a recorded toggle.
// restart has no inverse (design doc §10: restart is irreversible).
func InverseAction(action string) (string, bool) {
	switch action {
	case ActionStart:
		return ActionStop, true
	case ActionStop:
		return ActionStart, true
	case ActionEnable:
		return ActionDisable, true
	case ActionDisable:
		return ActionEnable, true
	}
	return "", false
}

// Known states used to validate list output parsing.
var (
	validLoadStates   = map[string]bool{"loaded": true, "not-found": true, "masked": true, "bad": true, "error": true, "unloaded": true, "unseen": true}
	validActiveStates = map[string]bool{"active": true, "reloading": true, "inactive": true, "failed": true, "activating": true, "deactivating": true}
)

// Manager wraps systemctl for the helper process.
type Manager struct {
	run     Runner
	bus     Runner
	timeout time.Duration
}

// NewManager creates a service manager. A nil runner uses ExecRunner.
func NewManager(run Runner) *Manager {
	if run == nil {
		return &Manager{run: ExecRunner, bus: ExecRunner, timeout: 30 * time.Second}
	}
	return &Manager{run: run, timeout: 30 * time.Second}
}

// exec runs one systemctl invocation with a hard timeout.
func (m *Manager) exec(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	return m.run(ctx, "systemctl", args...)
}

// unitFiles requests the same systemd states without computing the unused
// preset column. Older systems without busctl JSON support use systemctl.
func (m *Manager) unitFiles(ctx context.Context) ([]byte, error) {
	if m.bus != nil {
		bctx, cancel := context.WithTimeout(ctx, m.timeout)
		out, err := m.bus(bctx, "busctl", "--json=short", "call", "org.freedesktop.systemd1", "/org/freedesktop/systemd1", "org.freedesktop.systemd1.Manager", "ListUnitFilesByPatterns", "asas", "0", "1", "*.service")
		cancel()
		if err == nil {
			var reply struct {
				Type string
				Data [][][]string
			}
			if json.Unmarshal(out, &reply) == nil && reply.Type == "a(ss)" && len(reply.Data) == 1 && len(reply.Data[0]) > 0 {
				lines := make([]string, 0, len(reply.Data[0]))
				for _, row := range reply.Data[0] {
					if len(row) != 2 || !strings.HasSuffix(row[0], ".service") || row[1] == "" || strings.ContainsAny(row[0]+row[1], " \t\n\r") {
						break
					}
					lines = append(lines, filepath.Base(row[0])+" "+row[1])
				}
				if len(lines) == len(reply.Data[0]) {
					sort.Strings(lines)
					return []byte(strings.Join(lines, "\n")), nil
				}
			}
		}
	}
	return m.exec(ctx, "list-unit-files", "--type=service", "--no-legend", "--no-pager")
}

// List returns all service units known to systemd together with their
// unit-file states (enabled/disabled/...).
func (m *Manager) List(ctx context.Context) ([]models.ServiceUnit, error) {
	out, err := m.exec(ctx, "list-units", "--type=service", "--all",
		"--no-legend", "--no-pager", "--plain")
	if err != nil {
		return nil, fmt.Errorf("services: list units: %w", err)
	}

	units := make([]models.ServiceUnit, 0, 128)
	for _, line := range strings.Split(string(out), "\n") {
		if u, ok := parseListLine(line); ok {
			units = append(units, u)
		}
	}

	// Unit-file states live in a separate listing; if it fails we still
	// return the runtime states rather than failing the whole list.
	if out2, err := m.unitFiles(ctx); err == nil {
		index := make(map[string]int, len(units))
		for i := range units {
			index[units[i].Name] = i
		}
		for _, line := range strings.Split(string(out2), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			name, state := f[0], f[1]
			i, loaded := index[name]
			if !loaded {
				// systemd can unload a stopped service while its unit file remains installed.
				if !ValidUnitName(name) || !strings.HasSuffix(name, ".service") ||
					strings.HasSuffix(name, "@.service") || state == "alias" {
					continue
				}
				i = len(units)
				index[name] = i
				units = append(units, models.ServiceUnit{
					Name: name, LoadState: "unloaded", ActiveState: "inactive", SubState: "dead",
				})
			}
			units[i].UnitFileState = state
			units[i].Enabled = state == "enabled" || state == "enabled-runtime"
		}
	}
	return units, nil
}

// parseListLine parses one `systemctl list-units` row:
//
//	UNIT LOAD ACTIVE SUB DESCRIPTION...
//
// It rejects legend/footer lines and tolerates the ● bullet systemctl
// prefixes to failed units.
func parseListLine(line string) (models.ServiceUnit, bool) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "●")
	line = strings.TrimSpace(line)
	f := strings.Fields(line)
	if len(f) < 4 {
		return models.ServiceUnit{}, false
	}
	if !validLoadStates[f[1]] || !validActiveStates[f[2]] {
		return models.ServiceUnit{}, false
	}
	u := models.ServiceUnit{
		Name:        f[0],
		LoadState:   f[1],
		ActiveState: f[2],
		SubState:    f[3],
		Active:      f[2] == "active",
	}
	if len(f) > 4 {
		u.Description = strings.Join(f[4:], " ")
	}
	return u, true
}

// Show returns the current state of a single unit. It fails for units
// systemd does not know.
func (m *Manager) Show(ctx context.Context, unit string) (models.ServiceUnit, error) {
	var u models.ServiceUnit
	if !ValidUnitName(unit) {
		return u, errors.New("services: invalid unit name")
	}
	out, err := m.exec(ctx, "show", unit, "--no-pager",
		"--property=Id,Description,LoadState,ActiveState,SubState,UnitFileState")
	if err != nil {
		return u, fmt.Errorf("services: show %s: %w", unit, err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "Id":
			u.Name = v
		case "Description":
			u.Description = v
		case "LoadState":
			u.LoadState = v
		case "ActiveState":
			u.ActiveState = v
		case "SubState":
			u.SubState = v
		case "UnitFileState":
			u.UnitFileState = v
		}
	}
	if u.Name == "" {
		u.Name = unit
	}
	if u.LoadState == "not-found" {
		return u, fmt.Errorf("services: unit %q not found", unit)
	}
	u.Active = u.ActiveState == "active"
	u.Enabled = u.UnitFileState == "enabled" || u.UnitFileState == "enabled-runtime"
	return u, nil
}

// Action performs a service action and reports the state before and after
// so the panel can audit it and record undo data (design doc §9, §10).
func (m *Manager) Action(ctx context.Context, unit, action string) (before, after models.ServiceUnit, err error) {
	if !ValidUnitName(unit) {
		return before, after, errors.New("services: invalid unit name")
	}
	if !ValidAction(action) {
		return before, after, fmt.Errorf("services: invalid action %q", action)
	}
	before, err = m.Show(ctx, unit)
	if err != nil {
		return before, after, err
	}
	if _, err := m.exec(ctx, action, unit); err != nil {
		return before, after, fmt.Errorf("services: %s %s: %w", action, unit, err)
	}
	after, err = m.Show(ctx, unit)
	if err != nil {
		return before, after, err
	}
	return before, after, nil
}
