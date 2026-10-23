//go:build darwin

// Package sysinfo collects live system metrics (CPU, memory, disk, network)
// for the dashboard resource monitor (design doc §8.4).
//
// On macOS every value comes from sysctl or routing sockets, both of which are
// readable by any local user. CPU percent has no pure-Go source on Darwin
// (host_statistics requires Mach traps), so it stays "unavailable" rather than
// being fabricated; load averages still come from vm.loadavg.
package sysinfo

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// kernelVersion returns the Darwin kernel release (e.g. "21.6.0").
func kernelVersion() string {
	v, err := unix.Sysctl("kern.osrelease")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// uptimeSeconds returns the time since boot, derived from kern.boottime.
func uptimeSeconds() float64 {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil || tv == nil {
		return 0
	}
	boot := time.Unix(tv.Sec, int64(tv.Usec)*1000)
	return time.Since(boot).Seconds()
}

// loadAvg parses the 1, 5 and 15 minute load averages from vm.loadavg, which
// the kernel formats as "{ 1.23 4.56 7.89 }".
func loadAvg() (float64, float64, float64, bool) {
	v, err := unix.Sysctl("vm.loadavg")
	if err != nil {
		return 0, 0, 0, false
	}
	v = strings.TrimSpace(v)
	v = strings.Trim(v, "{}")
	fields := strings.Fields(v)
	if len(fields) < 3 {
		return 0, 0, 0, false
	}
	a, e1 := strconv.ParseFloat(fields[0], 64)
	b, e2 := strconv.ParseFloat(fields[1], 64)
	c, e3 := strconv.ParseFloat(fields[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, 0, 0, false
	}
	return a, b, c, true
}

// cpuTicksSample is unavailable on Darwin: there is no pure-Go source for per-
// CPU tick counters (host_statistics requires Mach traps). Percent stays
// "unavailable"; load averages are still reported.
func cpuTicksSample() (cpuTicks, bool) {
	return cpuTicks{}, false
}

// collectMemory reports RAM usage from hw.memsize and the vm page counters.
func collectMemory() Memory {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil || total == 0 {
		return Memory{}
	}
	pageSize, err := unix.SysctlUint64("vm.pagesize")
	if err != nil || pageSize == 0 {
		pageSize = 4096
	}
	free, _ := unix.SysctlUint64("vm.page_free_count")
	speculative, _ := unix.SysctlUint64("vm.page_speculative_count")
	available := (free + speculative) * pageSize
	if available > total {
		available = total
	}
	used := total - available
	return Memory{
		TotalBytes:     total,
		UsedBytes:      used,
		AvailableBytes: available,
		Percent:        percent(used, total),
	}
}

// netCounters reads per-interface byte counters from the routing stack via
// syscall.RouteRIB(NET_RT_IFLIST2). Each interface yields an RTM_IFINFO2
// message carrying an if_data64 structure with ibytes/obytes.
func networkCounters() (netCounters, bool) {
	buf, err := syscall.RouteRIB(syscall.NET_RT_IFLIST2, 0)
	if err != nil {
		return nil, false
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, false
	}
	byIndex := make(map[int]string, len(ifaces))
	for _, ifc := range ifaces {
		byIndex[ifc.Index] = ifc.Name
	}

	out := make(netCounters)
	off := 0
	for off+16 <= len(buf) {
		msglen := int(binary.LittleEndian.Uint16(buf[off:]))
		if msglen == 0 || off+msglen > len(buf) {
			break
		}
		// Only interface-information messages carry if_data64 counters.
		if buf[off+3] != byte(syscall.RTM_IFINFO2) {
			off += msglen
			continue
		}
		index := int(binary.LittleEndian.Uint16(buf[off+12:]))
		base := off + 32 // if_msghdr2 header is 32 bytes; if_data64 follows.
		if base+80 > len(buf) {
			off += msglen
			continue
		}
		name := byIndex[index]
		if name == "" {
			name = fmt.Sprintf("if%d", index)
		}
		out[name] = [2]uint64{
			binary.LittleEndian.Uint64(buf[base+64:]), // ibytes
			binary.LittleEndian.Uint64(buf[base+72:]), // obytes
		}
		off += msglen
	}
	return out, true
}
