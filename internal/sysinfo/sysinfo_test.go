package sysinfo

import (
	"math"
	"runtime"
	"testing"
	"time"
)

func TestClampPercent(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{-10, 0},
		{-0.5, 0},
		{0, 0},
		{33.3, 33.3},
		{100, 100},
		{150, 100},
		{math.NaN(), 0},
	}
	for _, c := range cases {
		got := clampPercent(c.in)
		if got != c.want {
			t.Errorf("clampPercent(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestPercent(t *testing.T) {
	if got := percent(0, 0); got != 0 {
		t.Errorf("percent(0,0) = %v, want 0", got)
	}
	if got := percent(10, 100); got != 10 {
		t.Errorf("percent(10,100) = %v, want 10", got)
	}
	if got := percent(150, 100); got != 100 {
		t.Errorf("percent(150,100) = %v, want 100 (clamped)", got)
	}
}

func TestCollectSmoke(t *testing.T) {
	c := NewCollector("")
	s := c.Collect()

	if s.Hostname == "" {
		t.Error("expected non-empty hostname")
	}
	if runtime.NumCPU() <= 0 || s.CPU.Cores != runtime.NumCPU() {
		t.Errorf("CPU.Cores = %d, want %d", s.CPU.Cores, runtime.NumCPU())
	}
	if s.CollectedAt.IsZero() {
		t.Error("expected CollectedAt to be set")
	}
	if s.CollectedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("CollectedAt = %v is in the future", s.CollectedAt)
	}
	// First sample: CPU percent 0 (no baseline), network rates 0.
	if s.CPU.Percent != 0 {
		t.Errorf("first sample CPU.Percent = %v, want 0", s.CPU.Percent)
	}
	for _, n := range s.Network {
		if n.RxBytesPerSec != 0 || n.TxBytesPerSec != 0 {
			t.Errorf("first sample %s rates should be 0, got %v/%v", n.Name, n.RxBytesPerSec, n.TxBytesPerSec)
		}
	}
	// Memory total must be positive on any real system.
	if s.Memory.TotalBytes == 0 {
		t.Error("expected positive memory total")
	}
	// At least the root disk should be reported.
	var root bool
	for _, d := range s.Disks {
		if d.Path == "/" {
			root = true
			if d.TotalBytes == 0 {
				t.Error("root disk total should be positive")
			}
		}
	}
	if !root {
		t.Error("expected a root (\"/\") disk entry")
	}
}
