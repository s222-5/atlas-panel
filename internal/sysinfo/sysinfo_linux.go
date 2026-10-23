//go:build linux

// Package sysinfo collects live system metrics (CPU, memory, disk, network)
// for the dashboard resource monitor (design doc §8.4).
//
// On Linux every value comes from /proc, readable by any local user.
package sysinfo

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"strings"
)

// kernelVersion returns the kernel release from /proc/sys/kernel/osrelease.
func kernelVersion() string {
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// uptimeSeconds returns the time since boot from the first field of /proc/uptime.
func uptimeSeconds() float64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return v
}

// loadAvg returns the 1, 5 and 15 minute load averages from /proc/loadavg.
func loadAvg() (float64, float64, float64, bool) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0, false
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return 0, 0, 0, false
	}
	a, e1 := strconv.ParseFloat(fields[0], 64)
	c, e2 := strconv.ParseFloat(fields[1], 64)
	d, e3 := strconv.ParseFloat(fields[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, 0, 0, false
	}
	return a, c, d, true
}

// cpuSample holds the raw jiffy counters from one /proc/stat "cpu" line.
type cpuSample struct {
	total float64
	idle  float64
}

// cpuTicksSample reads the aggregate "cpu" line from /proc/stat.
func cpuTicksSample() (cpuTicks, bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTicks{}, false
	}
	br := bufio.NewReader(bytes.NewReader(b))
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			break
		}
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return cpuTicks{}, false
		}
		var total, idle float64
		for i := 1; i < len(fields); i++ {
			v, e := strconv.ParseFloat(fields[i], 64)
			if e != nil {
				continue
			}
			total += v
			// idle is field 4, iowait field 5 (both count as idle).
			if i == 4 || i == 5 {
				idle += v
			}
		}
		return cpuTicks{total: total, idle: idle}, true
	}
	return cpuTicks{}, false
}

// meminfo parses key: value kB entries from /proc/meminfo.
func meminfo() map[string]uint64 {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return nil
	}
	out := make(map[string]uint64)
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := sc.Text()
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		valFields := strings.Fields(parts[1])
		if len(valFields) < 1 {
			continue
		}
		v, e := strconv.ParseUint(valFields[0], 10, 64)
		if e != nil {
			continue
		}
		out[key] = v * 1024 // convert kB to bytes
	}
	return out
}

// collectMemory reports RAM and swap usage from /proc/meminfo.
func collectMemory() Memory {
	m := meminfo()
	if m == nil {
		return Memory{}
	}
	total := m["MemTotal"]
	available := m["MemAvailable"]
	if available == 0 {
		// Fallback for older kernels without MemAvailable.
		available = m["MemFree"] + m["Buffers"] + m["Cached"]
	}
	if available > total {
		available = total
	}
	used := total - available
	swapTotal := m["SwapTotal"]
	swapFree := m["SwapFree"]
	swapUsed := swapTotal - swapFree
	if swapUsed > swapTotal {
		swapUsed = swapTotal
	}
	return Memory{
		TotalBytes:     total,
		UsedBytes:      used,
		AvailableBytes: available,
		Percent:        percent(used, total),
		SwapTotalBytes: swapTotal,
		SwapUsedBytes:  swapUsed,
	}
}

// netCounters reads per-interface byte counters from /proc/net/dev.
func networkCounters() (netCounters, bool) {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return nil, false
	}
	out := make(netCounters)
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := sc.Text()
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}
		fields := strings.Fields(parts[1])
		// bytes_rx is field 1, bytes_tx is field 9.
		if len(fields) < 10 {
			continue
		}
		rx, e1 := strconv.ParseUint(fields[0], 10, 64)
		tx, e2 := strconv.ParseUint(fields[8], 10, 64)
		if e1 != nil || e2 != nil {
			continue
		}
		out[name] = [2]uint64{rx, tx}
	}
	return out, true
}
