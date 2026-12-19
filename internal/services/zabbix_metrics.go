package services

import (
	"math"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
)

// ZabbixItemValue is a monitored numeric item plus its latest value.
type ZabbixItemValue struct {
	HostID    string
	ItemID    string
	Name      string
	Key       string
	Units     string
	ValueType int
	LastValue string
}

// matchZabbixHost resolves an instance to a Zabbix host by IP, technical name or visible name.
func matchZabbixHost(hosts []domain.ZabbixHost, ip, host, name string) *domain.ZabbixHost {
	candidates := []string{strings.TrimSpace(ip), strings.TrimSpace(host), strings.TrimSpace(name)}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		for i := range hosts {
			h := &hosts[i]
			if strings.EqualFold(h.IP, c) || strings.EqualFold(h.Host, c) || strings.EqualFold(h.Name, c) {
				return h
			}
		}
	}
	return nil
}

func zabbixKeyBase(key string) string {
	if i := strings.IndexByte(key, '['); i >= 0 {
		return key[:i]
	}
	return key
}

func zabbixParam(key, param string) bool {
	i := strings.IndexByte(key, '[')
	if i < 0 {
		return false
	}
	return strings.Contains(key[i:], param)
}

// zabbixLastParam returns the final bracket parameter, e.g. "pused" from vfs.fs.size[/,pused]
func zabbixLastParam(key string) string {
	i := strings.IndexByte(key, '[')
	j := strings.LastIndexByte(key, ']')
	if i < 0 || j <= i {
		return ""
	}
	parts := strings.Split(key[i+1:j], ",")
	return strings.Trim(strings.ToLower(strings.TrimSpace(parts[len(parts)-1])), `"'`)
}

// applyZabbixItemValues maps standard Zabbix agent/template items onto live metrics.
func applyZabbixItemValues(inst *domain.MonitoringInstance, hostID string, items []ZabbixItemValue) *domain.InstanceLiveMetrics {
	m := &domain.InstanceLiveMetrics{
		IsOnline:     false,
		AgentVersion: "Zabbix",
		HasOTel:      false,
		Disks:        []domain.InstanceDiskMetric{},
		UptimeHuman:  "N/A",
		OSVersion:    "N/A",
		LastUpdated:  time.Now(),
	}

	var cpuCandidates, memCandidates, diskCandidates []float64
	var cpuIdle *float64
	var memTotal, memAvail float64
	var memUsed, memFree float64
	var diskTotal, diskUsed, diskFree float64
	var diskRootPct *float64
	var netInBps, netOutBps float64
	var netInB, netOutB float64
	var uptime float64

	toMB := func(v float64, units string) float64 {
		if strings.EqualFold(units, "bps") {
			return v / 8 / 1048576
		}
		return v / 1048576
	}

	for _, it := range items {
		if it.HostID != "" && hostID != "" && it.HostID != hostID {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(it.LastValue), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		base := strings.ToLower(zabbixKeyBase(it.Key))
		lowerKey := strings.ToLower(it.Key)
		switch base {
		case "system.cpu.util":
			if strings.Contains(lowerKey, "idle") {
				idle := v
				cpuIdle = &idle
			} else {
				cpuCandidates = append(cpuCandidates, v)
			}
			m.IsOnline = true
		case "system.cpu.num":
			m.CPUCount = int(v)
			m.IsOnline = true
		case "system.cpu.load":
			switch {
			case strings.Contains(lowerKey, "avg1]"):
				m.CPULoad1m = floatPtr(v)
			case strings.Contains(lowerKey, "avg5]"):
				m.CPULoad5m = floatPtr(v)
			case strings.Contains(lowerKey, "avg15]"):
				m.CPULoad15m = floatPtr(v)
			}
			m.IsOnline = true
		case "vm.memory.size":
			switch zabbixLastParam(lowerKey) {
			case "total":
				memTotal = v
			case "available":
				memAvail = v
			case "pavailable":
				memCandidates = append(memCandidates, 100-v)
			case "used":
				memUsed = v
			case "free":
				memFree = v
			}
			m.IsOnline = true
		case "vm.memory.util", "vm.memory.utilization":
			memCandidates = append(memCandidates, v)
			m.IsOnline = true
		case "vfs.fs.size", "vfs.fs.dependent.size":
			switch zabbixLastParam(lowerKey) {
			case "pused":
				if zabbixParam(lowerKey, "[/,") {
					diskRootPct = floatPtr(v)
				} else {
					diskCandidates = append(diskCandidates, v)
				}
			case "total":
				diskTotal += v
			case "used":
				diskUsed += v
			case "free":
				diskFree += v
			}
			m.IsOnline = true
		case "net.if.in", "ifhcinoctets", "ifinoctets":
			if zabbixLastParam(lowerKey) != "lo" {
				if strings.EqualFold(it.Units, "bps") {
					netInBps += v
				} else {
					netInB += v
				}
				m.IsOnline = true
			}
		case "net.if.out", "ifhcoutoctets", "ifoutoctets":
			if zabbixLastParam(lowerKey) != "lo" {
				if strings.EqualFold(it.Units, "bps") {
					netOutBps += v
				} else {
					netOutB += v
				}
				m.IsOnline = true
			}
		case "icmpping":
			if v > 0 {
				m.IsOnline = true
			}
		case "ifoperstatus", "net.if.status":
			if v == 1 {
				m.IsOnline = true
			}
		case "system.uptime":
			uptime = v
			m.IsOnline = true
		}
	}

	if len(cpuCandidates) > 0 {
		pct := math.Round(math.Max(0, math.Min(100, cpuCandidates[0]))*10) / 10
		m.CPUPct = &pct
	} else if cpuIdle != nil {
		pct := math.Round(math.Max(0, math.Min(100, 100-*cpuIdle))*10) / 10
		m.CPUPct = &pct
	}

	if len(memCandidates) > 0 {
		pct := math.Round(math.Max(0, math.Min(100, memCandidates[0]))*10) / 10
		m.MemPct = &pct
	} else if memTotal > 0 && memAvail > 0 {
		pct := math.Round(math.Max(0, math.Min(100, (memTotal-memAvail)/memTotal*100))*10) / 10
		m.MemPct = &pct
	}
	m.MemTotalBytes = memTotal
	if memUsed > 0 {
		m.MemUsedBytes = memUsed
	} else if memTotal > 0 && memAvail > 0 {
		m.MemUsedBytes = memTotal - memAvail
	}
	if memFree > 0 {
		m.MemFreeBytes = memFree
	} else if memAvail > 0 {
		m.MemFreeBytes = memAvail
	} else if m.MemTotalBytes > m.MemUsedBytes {
		m.MemFreeBytes = m.MemTotalBytes - m.MemUsedBytes
	}

	if diskRootPct != nil {
		pct := math.Round(math.Max(0, math.Min(100, *diskRootPct))*10) / 10
		m.DiskPct = &pct
	} else if len(diskCandidates) > 0 {
		maxPct := diskCandidates[0]
		for _, c := range diskCandidates {
			if c > maxPct {
				maxPct = c
			}
		}
		pct := math.Round(math.Max(0, math.Min(100, maxPct))*10) / 10
		m.DiskPct = &pct
	}
	m.DiskTotalBytes = diskTotal
	m.DiskUsedBytes = diskUsed
	m.DiskFreeBytes = diskFree

	m.NetDownloadMB = math.Round((toMB(netInB, "")+toMB(netInBps, "bps"))*100) / 100
	m.NetUploadMB = math.Round((toMB(netOutB, "")+toMB(netOutBps, "bps"))*100) / 100
	m.NetTotalMB = math.Round((m.NetDownloadMB+m.NetUploadMB)*100) / 100

	if uptime > 0 {
		m.UptimeSeconds = floatPtr(uptime)
		m.UptimeHuman = formatUptimeHuman(uptime)
	}
	return m
}

func floatPtr(v float64) *float64 {
	return &v
}

// selectZabbixHistoryItems picks the best item per chart series from a host's item list.
func selectZabbixHistoryItems(items []domain.ZabbixItem) (cpu, mem, disk, netIn, netOut *domain.ZabbixItem) {
	for i := range items {
		it := &items[i]
		base := strings.ToLower(zabbixKeyBase(it.Key))
		lowerKey := strings.ToLower(it.Key)
		switch base {
		case "system.cpu.util":
			if cpu == nil && !strings.Contains(lowerKey, "idle") && !strings.Contains(lowerKey, ",") {
				cpu = it
			}
			if cpu == nil && !strings.Contains(lowerKey, "idle") && !zabbixParam(lowerKey, "user") && !zabbixParam(lowerKey, "system") && !zabbixParam(lowerKey, "iowait") {
				cpu = it
			}
		case "vm.memory.utilization", "vm.memory.util":
			if mem == nil {
				mem = it
			}
		case "vfs.fs.size", "vfs.fs.dependent.size":
			if zabbixLastParam(lowerKey) == "pused" && (disk == nil || zabbixParam(lowerKey, "[/,")) {
				disk = it
			}
		case "net.if.in", "ifhcinoctets", "ifinoctets":
			if netIn == nil && zabbixLastParam(lowerKey) != "lo" {
				netIn = it
			}
		case "net.if.out", "ifhcoutoctets", "ifoutoctets":
			if netOut == nil && zabbixLastParam(lowerKey) != "lo" {
				netOut = it
			}
		}
	}
	return cpu, mem, disk, netIn, netOut
}
