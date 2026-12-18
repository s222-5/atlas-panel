package services

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestValidUnitName(t *testing.T) {
	valid := []string{"nginx", "nginx.service", "user@1000.service",
		"systemd-journald.service", "a_b-c.d"}
	for _, s := range valid {
		if !ValidUnitName(s) {
			t.Errorf("ValidUnitName(%q) = false, want true", s)
		}
	}
	invalid := []string{"", "nginx service", "nginx;rm -rf /", "../../etc/passwd",
		"a\nb", "unit name", "--now", "-x"}
	for _, s := range invalid {
		if ValidUnitName(s) {
			t.Errorf("ValidUnitName(%q) = true, want false", s)
		}
	}
}

func TestValidActionAndInverse(t *testing.T) {
	for _, a := range []string{"start", "stop", "restart", "enable", "disable"} {
		if !ValidAction(a) {
			t.Errorf("ValidAction(%q) = false, want true", a)
		}
	}
	for _, a := range []string{"", "kill", "Start", "start --now", "mask"} {
		if ValidAction(a) {
			t.Errorf("ValidAction(%q) = true, want false", a)
		}
	}

	wantInverse := map[string]string{
		"start": "stop", "stop": "start",
		"enable": "disable", "disable": "enable",
	}
	for action, want := range wantInverse {
		got, ok := InverseAction(action)
		if !ok || got != want {
			t.Errorf("InverseAction(%q) = %q,%v want %q,true", action, got, ok, want)
		}
	}
	if _, ok := InverseAction("restart"); ok {
		t.Error("InverseAction(restart) must have no inverse (design doc §10)")
	}
	if _, ok := InverseAction("bogus"); ok {
		t.Error("InverseAction(bogus) must have no inverse")
	}
}

func TestParseListLine(t *testing.T) {
	u, ok := parseListLine("nginx.service loaded active running Nginx HTTP Server")
	if !ok {
		t.Fatal("normal line rejected")
	}
	if u.Name != "nginx.service" || !u.Active || u.SubState != "running" ||
		u.Description != "Nginx HTTP Server" {
		t.Fatalf("parsed = %+v", u)
	}

	// Failed units are prefixed with a ● bullet.
	u, ok = parseListLine("● foo.service loaded failed failed Foo service")
	if !ok || u.ActiveState != "failed" || u.Name != "foo.service" {
		t.Fatalf("bullet line: unit=%+v ok=%v", u, ok)
	}

	// Footer/legend lines must be rejected.
	for _, line := range []string{
		"3 loaded units listed.",
		"UNIT LOAD ACTIVE SUB DESCRIPTION",
		"",
		"short line",
	} {
		if _, ok := parseListLine(line); ok {
			t.Errorf("parseListLine(%q) accepted non-unit line", line)
		}
	}
}

// fakeRunner simulates systemctl for list/show/action tests.
type fakeRunner struct {
	active  bool
	enabled bool
	calls   [][]string
}

func (f *fakeRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	if name != "systemctl" {
		return nil, fmt.Errorf("unexpected command %q", name)
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("no args")
	}
	switch args[0] {
	case "list-units":
		activeState, sub := "inactive", "dead"
		if f.active {
			activeState, sub = "active", "running"
		}
		return []byte(fmt.Sprintf(
			"nginx.service loaded %s %s Nginx HTTP Server\n3 loaded units listed.\n",
			activeState, sub)), nil
	case "list-unit-files":
		st := "disabled"
		if f.enabled {
			st = "enabled"
		}
		return []byte(fmt.Sprintf("nginx.service %s enabled\n", st)), nil
	case "show":
		return f.show(args[1])
	case "start", "restart":
		f.active = true
		return []byte{}, nil
	case "stop":
		f.active = false
		return []byte{}, nil
	case "enable":
		f.enabled = true
		return []byte{}, nil
	case "disable":
		f.enabled = false
		return []byte{}, nil
	}
	return nil, fmt.Errorf("unexpected args %v", args)
}

func (f *fakeRunner) show(unit string) ([]byte, error) {
	if unit == "missing.service" {
		return []byte("Id=missing.service\nLoadState=not-found\n" +
			"ActiveState=inactive\nSubState=dead\nUnitFileState=\n"), nil
	}
	activeState, sub := "inactive", "dead"
	if f.active {
		activeState, sub = "active", "running"
	}
	fileState := "disabled"
	if f.enabled {
		fileState = "enabled"
	}
	return []byte(fmt.Sprintf(
		"Id=%s\nDescription=Nginx HTTP Server\nLoadState=loaded\n"+
			"ActiveState=%s\nSubState=%s\nUnitFileState=%s\n",
		unit, activeState, sub, fileState)), nil
}

func TestList(t *testing.T) {
	f := &fakeRunner{active: true, enabled: true}
	m := NewManager(f.run)

	units, err := m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 1 {
		t.Fatalf("got %d units, want 1 (footer must be filtered)", len(units))
	}
	u := units[0]
	if u.Name != "nginx.service" || !u.Active || !u.Enabled ||
		u.UnitFileState != "enabled" || u.Description != "Nginx HTTP Server" {
		t.Fatalf("unit = %+v", u)
	}
	// Both listings must have been invoked.
	if len(f.calls) != 2 {
		t.Fatalf("calls = %v, want list-units + list-unit-files", f.calls)
	}
}

func TestActionStartStop(t *testing.T) {
	f := &fakeRunner{}
	m := NewManager(f.run)

	before, after, err := m.Action(context.Background(), "nginx.service", "start")
	if err != nil {
		t.Fatal(err)
	}
	if before.Active {
		t.Error("before.Active should be false")
	}
	if !after.Active {
		t.Error("after.Active should be true")
	}

	before, after, err = m.Action(context.Background(), "nginx.service", "disable")
	if err != nil {
		t.Fatal(err)
	}
	if before.Enabled || after.Enabled {
		t.Errorf("enable state: before=%v after=%v, want false/false", before.Enabled, after.Enabled)
	}
}

func TestActionRejectsInvalidInput(t *testing.T) {
	m := NewManager((&fakeRunner{}).run)

	if _, _, err := m.Action(context.Background(), "nginx; rm -rf /", "start"); err == nil {
		t.Error("invalid unit name accepted")
	}
	if _, _, err := m.Action(context.Background(), "nginx.service", "mask"); err == nil {
		t.Error("invalid action accepted")
	}
	if _, _, err := m.Action(context.Background(), "missing.service", "start"); err == nil ||
		!strings.Contains(err.Error(), "not found") {
		t.Errorf("missing unit: err = %v, want not found", err)
	}
}

func TestListKeepsStoppedServiceAfterSystemdUnloadsIt(t *testing.T) {
	m := NewManager(func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "list-units" {
			return []byte("running.service loaded active running Running\n"), nil
		}
		return []byte("running.service enabled enabled\nstopped.service disabled enabled\nstatic.service static -\nalias.service alias -\nworker@.service disabled enabled\n"), nil
	})
	units, err := m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 3 || !units[0].Active || !units[0].Enabled || units[1].Name != "stopped.service" || units[1].ActiveState != "inactive" || units[1].Enabled || units[2].Name != "static.service" || units[2].LoadState != "unloaded" {
		t.Fatalf("unexpected services: %+v", units)
	}
}

func TestUnitFileBusAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		fallback    bool
	}{
		{"native", `{"type":"a(ss)","data":[[["/etc/systemd/system/test.service","enabled"],["/etc/systemd/system/alias.service","alias"]]]}`, false},
		{"unsupported", "", true},
		{"invalid", `{"type":"a(ss)","data":[[["bad"]]]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := 0
			m := NewManager(func(_ context.Context, name string, args ...string) ([]byte, error) {
				if name != "systemctl" {
					t.Fatal(name)
				}
				if args[0] == "list-units" {
					return nil, nil
				}
				files++
				return []byte("test.service enabled"), nil
			})
			m.bus = func(_ context.Context, name string, args ...string) ([]byte, error) {
				if name != "busctl" || args[len(args)-1] != "*.service" {
					t.Fatal("unexpected bus command")
				}
				return []byte(tc.reply), nil
			}
			units, err := m.List(context.Background())
			if err != nil || len(units) != 1 || units[0].Name != "test.service" || !units[0].Enabled || units[0].Active || (files > 0) != tc.fallback {
				t.Fatalf("units=%v fallback calls=%d err=%v", units, files, err)
			}
		})
	}
}
