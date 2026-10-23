// Package sysinfo collects live system metrics (CPU, memory, disk, network)
// for the dashboard resource monitor (design doc §8.4).
//
// The panel runs unprivileged, so every value comes from information the
// kernel already exposes to any local user: /proc on Linux, sysctl on
// macOS. When a source is unavailable the corresponding field stays at its
// zero value and the "source" marker says so — the UI renders "—" instead
// of inventing a number.
package sysinfo

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// CPU describes processor load.
type CPU struct {
	// Percent is the busy share of all cores (0-100).
	Percent float64 `json:"percent"`
	// Cores is the number of logical CPUs visible to the panel.
	Cores int `json:"cores"`
	// Load1/Load5/Load15 are the 1, 5 and 15 minute load averages.
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
	// Source names the origin of Percent: "proc_stat", "loadavg" or
	// "unavailable".
	Source string `json:"source"`
}

// Memory describes RAM and swap usage.
type Memory struct {
	TotalBytes     uint64  `json:"total_bytes"`
	UsedBytes      uint64  `json:"used_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	Percent        float64 `json:"percent"`
	SwapTotalBytes uint64  `json:"swap_total_bytes"`
	SwapUsedBytes  uint64  `json:"swap_used_bytes"`
}

// Disk describes the usage of one mounted filesystem.
type Disk struct {
	Path       string  `json:"path"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
	Percent    float64 `json:"percent"`
}

// Network describes the byte counters of one network interface.
type Network struct {
	Name string `json:"name"`
	// RxBytes/TxBytes are cumulative counters since boot.
	RxBytes uint64 `json:"rx_bytes"`
	TxBytes uint64 `json:"tx_bytes"`
	// RxBytesPerSec/TxBytesPerSec are rates between two samples. They are
	// zero for the very first sample (no baseline yet).
	RxBytesPerSec float64 `json:"rx_bytes_per_sec"`
	TxBytesPerSec float64 `json:"tx_bytes_per_sec"`
}

// Sample is one complete reading of the system state.
type Sample struct {
	CollectedAt   time.Time `json:"collected_at"`
	Hostname      string    `json:"hostname"`
	Kernel        string    `json:"kernel"`
	UptimeSeconds float64   `json:"uptime_seconds"`
	CPU           CPU       `json:"cpu"`
	Memory        Memory    `json:"memory"`
	Disks         []Disk    `json:"disks"`
	Network       []Network `json:"network"`
}

// cpuTicks holds the raw jiffy counters used to derive the busy share.
type cpuTicks struct {
	total float64
	idle  float64
}

// netCounters holds raw per-interface byte counters.
type netCounters map[string][2]uint64 // interface -> {rx, tx}

// Collector gathers system metrics. It keeps the previous sample so that
// the CPU busy share and the network rates can be derived from two
// readings.
//
// A Collector is safe for concurrent use.
type Collector struct {
	mu       sync.Mutex
	dataDir  string
	prevTick cpuTicks
	hasTick  bool
	prevNet  netCounters
	prevAt   time.Time
	hasNet   bool
}

// NewCollector returns a collector without a previous sample. The first
// Collect call therefore reports a CPU percent of 0 (no baseline) and zero
// network rates.
//
// dataDir is the panel's data directory; it is reported alongside the root
// filesystem when it lives on a different mount.
func NewCollector(dataDir string) *Collector {
	return &Collector{dataDir: dataDir}
}

// Collect gathers a full system sample.
//
// The collector is not cached: every call re-reads the kernel counters so
// that the dashboard always shows current values. CPU percent and network
// rates are derived from the previous call, so a single collector must be
// reused across polls.
func (c *Collector) Collect() Sample {
	now := time.Now()

	host, _ := os.Hostname()
	sample := Sample{
		CollectedAt: now,
		Hostname:    host,
		Kernel:      kernelVersion(),
		CPU:         CPU{Cores: runtime.NumCPU(), Source: "unavailable"},
	}

	sample.UptimeSeconds = uptimeSeconds()
	sample.CPU = c.collectCPU()
	sample.Memory = collectMemory()
	sample.Disks = collectDisks(c.dataDir)
	sample.Network = c.collectNetwork(now)
	return sample
}

// collectCPU derives the busy share from the previous and current tick
// counters.
func (c *Collector) collectCPU() CPU {
	cpu := CPU{Cores: runtime.NumCPU(), Source: "unavailable"}
	if load1, load5, load15, ok := loadAvg(); ok {
		cpu.Load1, cpu.Load5, cpu.Load15 = load1, load5, load15
	}

	tick, ok := cpuTicksSample()
	if !ok {
		return cpu
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hasTick {
		dTotal := tick.total - c.prevTick.total
		dIdle := tick.idle - c.prevTick.idle
		// A counter reset (or a wrap) makes the delta meaningless.
		if dTotal > 0 && dIdle >= 0 && dIdle <= dTotal {
			cpu.Percent = clampPercent((1 - dIdle/dTotal) * 100)
			cpu.Source = "proc_stat"
		}
	}
	c.prevTick = tick
	c.hasTick = true
	return cpu
}

// collectNetwork converts raw interface counters into rates.
func (c *Collector) collectNetwork(now time.Time) []Network {
	counters, ok := networkCounters()
	if !ok {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var elapsed float64
	if c.hasNet && !c.prevAt.IsZero() {
		elapsed = now.Sub(c.prevAt).Seconds()
	}

	out := make([]Network, 0, len(counters))
	for name, cur := range counters {
		n := Network{Name: name, RxBytes: cur[0], TxBytes: cur[1]}
		if elapsed > 0 {
			if prev, ok := c.prevNet[name]; ok {
				// Guard against counter resets (interface recreated).
				if cur[0] >= prev[0] {
					n.RxBytesPerSec = float64(cur[0]-prev[0]) / elapsed
				}
				if cur[1] >= prev[1] {
					n.TxBytesPerSec = float64(cur[1]-prev[1]) / elapsed
				}
			}
		}
		out = append(out, n)
	}

	c.prevNet = counters
	c.prevAt = now
	c.hasNet = true
	return out
}

// clampPercent keeps a percentage inside [0, 100]. NaN maps to 0 so the UI
// never renders an unusable value.
func clampPercent(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// percent computes used/total as a percentage, guarding against a zero
// total.
func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return clampPercent(float64(used) / float64(total) * 100)
}

// diskPaths lists the filesystems reported on the dashboard. "/" is always
// present; the data directory is added as well so the operator sees where
// the panel actually stores its state (it often lives on a separate
// filesystem).
func diskPaths(dataDir string) []string {
	paths := []string{"/"}
	if dataDir == "" {
		return paths
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil || abs == "" {
		return paths
	}
	if abs == "/" {
		return paths
	}
	return append(paths, abs)
}

// diskUsage reports the usage of the filesystem containing path.
//
// statfs(2) is available to every local user, so this needs no privilege.
func diskUsage(path string) (Disk, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Disk{}, false
	}
	// The block size differs per platform: on Linux statfs reports a
	// fragment size and a preferred block size, on BSD/macOS a single
	// block size.
	blockSize := uint64(st.Bsize)
	if blockSize == 0 {
		return Disk{}, false
	}

	total := st.Blocks * blockSize
	// Bavail is what an unprivileged process may actually use; Bfree
	// includes the root reserve.
	free := st.Bavail * blockSize
	if free > total {
		free = total
	}
	used := total - free

	return Disk{
		Path:       path,
		TotalBytes: total,
		UsedBytes:  used,
		FreeBytes:  free,
		Percent:    percent(used, total),
	}, true
}

// collectDisks reports the usage of the filesystems the dashboard shows.
func collectDisks(dataDir string) []Disk {
	out := make([]Disk, 0, 2)
	seen := make(map[string]bool, 2)
	for _, p := range diskPaths(dataDir) {
		if seen[p] {
			continue
		}
		seen[p] = true
		d, ok := diskUsage(p)
		if !ok {
			continue
		}
		out = append(out, d)
	}
	return out
}
