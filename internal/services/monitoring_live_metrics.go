package services

import (
	"context"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/core/domain"
)

type hostMetricCollector struct {
	hosts  []*hostMetricData
	byIP   map[string]*hostMetricData
	byHost map[string]*hostMetricData
	byInst map[string]*hostMetricData
}

func newHostMetricCollector() *hostMetricCollector {
	return &hostMetricCollector{
		byIP:   make(map[string]*hostMetricData),
		byHost: make(map[string]*hostMetricData),
		byInst: make(map[string]*hostMetricData),
	}
}

type hostMetricData struct {
	ipAddress        string
	hostname         string
	instanceTarget   string
	agentVersion     string
	isOnline         bool
	hasOTel          bool
	cpuPct           *float64
	cpuCount         int
	cpuPhysicalCount int
	cpuLoad1m        *float64
	cpuLoad5m        *float64
	cpuLoad15m       *float64
	memPct           *float64
	memUsed          float64
	memFree          float64
	memTotal         float64
	disks            map[string]*domain.InstanceDiskMetric
	netDown          float64
	netUp            float64
	uptimeSeconds    *float64
	osVersion        string
}

func (c *hostMetricCollector) getOrCreate(labels map[string]string) *hostMetricData {
	ip := strings.TrimSpace(labels["ip_address"])
	host := strings.TrimSpace(labels["hostname"])
	if host == "" {
		host = strings.TrimSpace(labels["nodename"])
	}
	inst := strings.TrimSpace(labels["instance"])

	// Parse host/IP from instance label (e.g. "10.20.3.6:9100" -> IP="10.20.3.6")
	instHost := ""
	if inst != "" {
		if h, _, err := net.SplitHostPort(inst); err == nil {
			instHost = strings.TrimSpace(h)
		} else {
			instHost = inst
		}
		if ip == "" && instHost != "" {
			if net.ParseIP(instHost) != nil {
				ip = instHost
			}
		}
		if host == "" && instHost != "" && net.ParseIP(instHost) == nil {
			host = instHost
		}
	}

	var h *hostMetricData
	if inst != "" {
		h = c.byInst[inst]
		if h == nil && instHost != "" {
			h = c.byInst[instHost]
		}
	}
	if h == nil && ip != "" {
		h = c.byIP[ip]
	}
	if h == nil && host != "" {
		h = c.byHost[strings.ToLower(host)]
	}

	if h != nil {
		if ip != "" && h.ipAddress == "" {
			h.ipAddress = ip
			c.byIP[ip] = h
		}
		if host != "" && (h.hostname == "" || h.hostname == "-") {
			h.hostname = host
			c.byHost[strings.ToLower(host)] = h
		}
		if inst != "" && h.instanceTarget == "" {
			h.instanceTarget = inst
			c.byInst[inst] = h
		}
		if instHost != "" {
			c.byInst[instHost] = h
		}
		if ver := labels["otel_scope_version"]; ver != "" && (h.agentVersion == "" || h.agentVersion == "N/A") {
			h.agentVersion = ver
		}
		return h
	}

	h = &hostMetricData{
		ipAddress:      ip,
		hostname:       host,
		instanceTarget: inst,
		agentVersion:   labels["otel_scope_version"],
		disks:          make(map[string]*domain.InstanceDiskMetric),
	}
	if ip != "" {
		c.byIP[ip] = h
	}
	if host != "" {
		c.byHost[strings.ToLower(host)] = h
	}
	if inst != "" {
		c.byInst[inst] = h
	}
	if instHost != "" {
		c.byInst[instHost] = h
	}
	c.hosts = append(c.hosts, h)
	return h
}

func (s *MonitoringInstanceService) BatchGetLiveMetrics(ctx context.Context, instances []*domain.MonitoringInstance) {
	if len(instances) == 0 {
		return
	}

	collector := newHostMetricCollector()

	type qJob struct {
		key string
		q   string
	}

	jobs := []qJob{
		{"up", "up"},
		{"node_uname", "node_uname_info"},

		// CPU Utilization
		{"cpu_util_otel_1", `(1 - avg by (ip_address, hostname, instance) (host_system_cpu_utilization_ratio{state="idle"})) * 100`},
		{"cpu_util_otel_2", `(1 - avg by (ip_address, hostname, instance) (system_cpu_utilization_ratio{state="idle"})) * 100`},
		{"cpu_util_otel_3", `(1 - (sum by (ip_address, hostname, instance) (rate(host_system_cpu_time_seconds_total{state="idle"}[2m])) / sum by (ip_address, hostname, instance) (rate(host_system_cpu_time_seconds_total[2m])))) * 100`},
		{"cpu_util_otel_4", `(1 - (sum by (instance) (rate(system_cpu_time_seconds_total{state="idle"}[2m])) / sum by (instance) (rate(system_cpu_time_seconds_total[2m])))) * 100`},
		{"cpu_util_node", `(1 - avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[2m]))) * 100`},

		// CPU Cores Logical
		{"cpu_cores_otel_1", `host_system_cpu_logical_count`},
		{"cpu_cores_otel_2", `system_cpu_logical_count`},
		{"cpu_cores_otel_3", `count by (ip_address, hostname, instance) (host_system_cpu_time_seconds_total{state="idle"})`},
		{"cpu_cores_otel_4", `count by (instance) (system_cpu_time_seconds_total{state="idle"})`},
		{"cpu_cores_otel_5", `count by (instance) (host_system_cpu_time_seconds_total{state="idle"})`},
		{"cpu_cores_otel_6", `count without (cpu, state) (host_system_cpu_time_seconds_total{state="idle"})`},
		{"cpu_cores_otel_7", `count without (cpu, state) (system_cpu_time_seconds_total{state="idle"})`},
		{"cpu_cores_node", `count by (instance) (node_cpu_seconds_total{mode="idle"})`},
		{"cpu_cores_node_without", `count without (cpu, mode) (node_cpu_seconds_total{mode="idle"})`},
		{"cpu_cores_machine", `machine_cpu_cores`},
		{"cpu_cores_info", `count without (cpu, core, socket, package) (node_cpu_info)`},

		// CPU Cores Physical
		{"cpu_phys_otel_1", `host_system_cpu_physical_count`},
		{"cpu_phys_otel_2", `system_cpu_physical_count`},

		// CPU Load Averages
		{"cpu_load1_otel", `host_system_cpu_load_average_1m`},
		{"cpu_load5_otel", `host_system_cpu_load_average_5m`},
		{"cpu_load15_otel", `host_system_cpu_load_average_15m`},
		{"cpu_load1_sys", `system_cpu_load_average_1m`},
		{"cpu_load5_sys", `system_cpu_load_average_5m`},
		{"cpu_load15_sys", `system_cpu_load_average_15m`},
		{"cpu_load1_node", `node_load1`},
		{"cpu_load5_node", `node_load5`},
		{"cpu_load15_node", `node_load15`},

		// Memory %
		{"mem_pct_otel_1", `host_system_memory_utilization_ratio{state="used"} * 100`},
		{"mem_pct_otel_2", `system_memory_utilization_ratio{state="used"} * 100`},
		{"mem_pct_node", `(1 - ((node_memory_MemAvailable_bytes or (node_memory_MemFree_bytes + node_memory_Buffers_bytes + node_memory_Cached_bytes)) / node_memory_MemTotal_bytes)) * 100`},

		// Memory Bytes
		{"mem_used_otel_1", `sum by (ip_address, hostname, instance) (host_system_memory_usage_bytes{state="used"})`},
		{"mem_used_otel_2", `sum by (instance) (system_memory_usage_bytes{state="used"})`},
		{"mem_free_otel_1", `sum by (ip_address, hostname, instance) (host_system_memory_usage_bytes{state="free"})`},
		{"mem_free_otel_2", `sum by (instance) (system_memory_usage_bytes{state="free"})`},
		{"mem_total_otel_limit_1", `host_system_memory_limit_bytes`},
		{"mem_total_otel_limit_2", `system_memory_limit_bytes`},
		{"mem_total_otel_1", `sum by (ip_address, hostname, instance) (host_system_memory_usage_bytes{state!~"slab.*"})`},
		{"mem_total_otel_2", `sum by (instance) (system_memory_usage_bytes{state!~"slab.*"})`},
		{"mem_total_node", `node_memory_MemTotal_bytes`},
		{"mem_avail_node", `node_memory_MemAvailable_bytes or (node_memory_MemFree_bytes + node_memory_Buffers_bytes + node_memory_Cached_bytes)`},
		{"mem_free_node", `node_memory_MemFree_bytes`},

		// Filesystem
		{"fs_pct_otel_1", `host_system_filesystem_utilization_ratio * 100`},
		{"fs_pct_otel_2", `system_filesystem_utilization_ratio * 100`},
		{"fs_used_otel_1", `host_system_filesystem_usage_bytes{state="used"}`},
		{"fs_used_otel_2", `system_filesystem_usage_bytes{state="used"}`},
		{"fs_free_otel_1", `host_system_filesystem_usage_bytes{state="free"}`},
		{"fs_free_otel_2", `system_filesystem_usage_bytes{state="free"}`},
		{"fs_total_node", `node_filesystem_size_bytes{fstype!~"tmpfs|fuse.lxcfs|overlay|autofs"}`},
		{"fs_free_node", `node_filesystem_free_bytes{fstype!~"tmpfs|fuse.lxcfs|overlay|autofs"}`},

		// Network IO (MB/s)
		{"net_down_otel_1", `sum by (ip_address, hostname, instance) (rate(host_system_network_io_bytes_total{direction="receive"}[2m])) / 1048576`},
		{"net_down_otel_2", `sum by (instance) (rate(system_network_io_bytes_total{direction="receive"}[2m])) / 1048576`},
		{"net_up_otel_1", `sum by (ip_address, hostname, instance) (rate(host_system_network_io_bytes_total{direction="transmit"}[2m])) / 1048576`},
		{"net_up_otel_2", `sum by (instance) (rate(system_network_io_bytes_total{direction="transmit"}[2m])) / 1048576`},
		{"net_down_node", `sum by (instance) (rate(node_network_receive_bytes_total{device!~"lo|veth.*|docker.*"}[2m])) / 1048576`},
		{"net_up_node", `sum by (instance) (rate(node_network_transmit_bytes_total{device!~"lo|veth.*|docker.*"}[2m])) / 1048576`},

		// Uptime
		{"uptime_otel_1", `max by (ip_address, hostname, instance) (host_process_uptime_seconds)`},
		{"uptime_otel_2", `max by (instance) (host_process_uptime_seconds)`},
		{"uptime_node", `time() - node_boot_time_seconds`},
	}

	results := make(map[string]*promVectorResponse)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, job := range jobs {
		wg.Add(1)
		go func(j qJob) {
			defer wg.Done()
			res, err := s.executeInstantQuery(ctx, j.q)
			if err == nil && res != nil && res.Status == "success" {
				mu.Lock()
				results[j.key] = res
				mu.Unlock()
			}
		}(job)
	}

	wg.Wait()

	// 1. Process "up" status
	upMap := make(map[string]bool)
	if res, ok := results["up"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					inst := item.Metric["instance"]
					if inst != "" {
						upMap[inst] = true
						if h, _, err := net.SplitHostPort(inst); err == nil {
							upMap[h] = true
						}
					}
					h := collector.getOrCreate(item.Metric)
					h.isOnline = true
				}
			}
		}
	}

	// 2. Process node_uname_info (real hostname & OS info)
	if res, ok := results["node_uname"]; ok {
		for _, item := range res.Data.Result {
			h := collector.getOrCreate(item.Metric)
			h.isOnline = true
			if nodename := item.Metric["nodename"]; nodename != "" {
				h.hostname = nodename
			}
			sys := item.Metric["sysname"]
			rel := item.Metric["release"]
			mach := item.Metric["machine"]
			if sys != "" || rel != "" {
				h.osVersion = strings.TrimSpace(fmt.Sprintf("%s %s %s", sys, rel, mach))
			}
			if h.agentVersion == "" || h.agentVersion == "N/A" {
				h.agentVersion = "node_exporter"
			}
		}
	}

	// 3. Process CPU Utilization %
	// OTel Queries
	for _, k := range []string{"cpu_util_otel_1", "cpu_util_otel_2", "cpu_util_otel_3", "cpu_util_otel_4"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
						pct := math.Round(math.Max(0, math.Min(100, v))*10) / 10
						h := collector.getOrCreate(item.Metric)
						h.cpuPct = &pct
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	// Node Exporter CPU
	if res, ok := results["cpu_util_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					pct := math.Round(math.Max(0, math.Min(100, v))*10) / 10
					h := collector.getOrCreate(item.Metric)
					if h.cpuPct == nil {
						h.cpuPct = &pct
					}
					h.isOnline = true
				}
			}
		}
	}

	// 4. Process CPU Cores Logical
	for _, k := range []string{"cpu_cores_otel_1", "cpu_cores_otel_2", "cpu_cores_otel_3", "cpu_cores_otel_4", "cpu_cores_otel_5", "cpu_cores_otel_6", "cpu_cores_otel_7"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						cores := int(v)
						if cores > h.cpuCount {
							h.cpuCount = cores
						}
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	for _, k := range []string{"cpu_cores_node", "cpu_cores_node_without", "cpu_cores_machine", "cpu_cores_info"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						cores := int(v)
						if cores > h.cpuCount {
							h.cpuCount = cores
						}
						h.isOnline = true
					}
				}
			}
		}
	}

	// 4b. Process CPU Cores Physical
	for _, k := range []string{"cpu_phys_otel_1", "cpu_phys_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						h.cpuPhysicalCount = int(v)
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}

	// 5. Process CPU Load Averages
	for _, k := range []string{"cpu_load1_otel", "cpu_load1_sys", "cpu_load1_node"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						val := math.Round(v*100) / 100
						h := collector.getOrCreate(item.Metric)
						if h.cpuLoad1m == nil {
							h.cpuLoad1m = &val
						}
						h.isOnline = true
					}
				}
			}
		}
	}
	for _, k := range []string{"cpu_load5_otel", "cpu_load5_sys", "cpu_load5_node"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						val := math.Round(v*100) / 100
						h := collector.getOrCreate(item.Metric)
						if h.cpuLoad5m == nil {
							h.cpuLoad5m = &val
						}
						h.isOnline = true
					}
				}
			}
		}
	}
	for _, k := range []string{"cpu_load15_otel", "cpu_load15_sys", "cpu_load15_node"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						val := math.Round(v*100) / 100
						h := collector.getOrCreate(item.Metric)
						if h.cpuLoad15m == nil {
							h.cpuLoad15m = &val
						}
						h.isOnline = true
					}
				}
			}
		}
	}

	// 6. Process Memory %
	for _, k := range []string{"mem_pct_otel_1", "mem_pct_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
						pct := math.Round(math.Max(0, math.Min(100, v))*10) / 10
						h := collector.getOrCreate(item.Metric)
						h.memPct = &pct
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	if res, ok := results["mem_pct_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					pct := math.Round(math.Max(0, math.Min(100, v))*10) / 10
					h := collector.getOrCreate(item.Metric)
					if h.memPct == nil {
						h.memPct = &pct
					}
					h.isOnline = true
				}
			}
		}
	}

	// 7. Process Memory Bytes
	for _, k := range []string{"mem_used_otel_1", "mem_used_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						h.memUsed = v
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	for _, k := range []string{"mem_free_otel_1", "mem_free_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						h.memFree = v
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	for _, k := range []string{"mem_total_otel_limit_1", "mem_total_otel_limit_2", "mem_total_otel_1", "mem_total_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						if h.memTotal == 0 {
							h.memTotal = v
						}
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	// Gold standard: node_memory_MemTotal_bytes is the true physical /proc/meminfo capacity
	if res, ok := results["mem_total_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					h := collector.getOrCreate(item.Metric)
					h.memTotal = v
					h.isOnline = true
				}
			}
		}
	}
	if res, ok := results["mem_avail_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					h := collector.getOrCreate(item.Metric)
					h.memFree = v
					if h.memTotal > 0 {
						h.memUsed = math.Max(0, h.memTotal-v)
					}
					h.isOnline = true
				}
			}
		}
	} else if res, ok := results["mem_free_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					h := collector.getOrCreate(item.Metric)
					if h.memFree == 0 {
						h.memFree = v
					}
					if h.memTotal > 0 {
						h.memUsed = math.Max(0, h.memTotal-v)
					}
					h.isOnline = true
				}
			}
		}
	}

	// Calculate memory percentages or used/free bytes consistency
	for _, h := range collector.hosts {
		if h.memTotal > 0 {
			if h.memUsed > 0 {
				calc := math.Round((h.memUsed/h.memTotal)*1000) / 10
				h.memPct = &calc
			} else if h.memPct != nil && h.memUsed == 0 {
				h.memUsed = (*h.memPct / 100.0) * h.memTotal
				h.memFree = math.Max(0, h.memTotal-h.memUsed)
			}
		}
	}

	// 8. Process Filesystem
	for _, k := range []string{"fs_pct_otel_1", "fs_pct_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				mp := item.Metric["mountpoint"]
				if mp == "" {
					mp = "/"
				}
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						pct := math.Round(math.Max(0, math.Min(100, v))*10) / 10
						h := collector.getOrCreate(item.Metric)
						h.hasOTel = true
						h.isOnline = true
						d, exists := h.disks[mp]
						if !exists {
							d = &domain.InstanceDiskMetric{
								Mountpoint: mp,
								Device:     item.Metric["device"],
								FSType:     item.Metric["type"],
							}
							h.disks[mp] = d
						}
						d.UsagePct = pct
					}
				}
			}
		}
	}
	for _, k := range []string{"fs_used_otel_1", "fs_used_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				mp := item.Metric["mountpoint"]
				if mp == "" {
					mp = "/"
				}
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok {
						h := collector.getOrCreate(item.Metric)
						h.hasOTel = true
						h.isOnline = true
						d, exists := h.disks[mp]
						if !exists {
							d = &domain.InstanceDiskMetric{
								Mountpoint: mp,
								Device:     item.Metric["device"],
								FSType:     item.Metric["type"],
							}
							h.disks[mp] = d
						}
						d.UsedBytes = v
					}
				}
			}
		}
	}
	for _, k := range []string{"fs_free_otel_1", "fs_free_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				mp := item.Metric["mountpoint"]
				if mp == "" {
					mp = "/"
				}
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok {
						h := collector.getOrCreate(item.Metric)
						h.hasOTel = true
						h.isOnline = true
						d, exists := h.disks[mp]
						if !exists {
							d = &domain.InstanceDiskMetric{
								Mountpoint: mp,
								Device:     item.Metric["device"],
								FSType:     item.Metric["type"],
							}
							h.disks[mp] = d
						}
						d.FreeBytes = v
					}
				}
			}
		}
	}
	// Node Exporter Filesystem
	if res, ok := results["fs_total_node"]; ok {
		for _, item := range res.Data.Result {
			mp := item.Metric["mountpoint"]
			if mp == "" {
				mp = "/"
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					h := collector.getOrCreate(item.Metric)
					h.isOnline = true
					d, exists := h.disks[mp]
					if !exists {
						d = &domain.InstanceDiskMetric{
							Mountpoint: mp,
							Device:     item.Metric["device"],
							FSType:     item.Metric["fstype"],
						}
						h.disks[mp] = d
					}
					d.TotalBytes = v
				}
			}
		}
	}
	if res, ok := results["fs_free_node"]; ok {
		for _, item := range res.Data.Result {
			mp := item.Metric["mountpoint"]
			if mp == "" {
				mp = "/"
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					h := collector.getOrCreate(item.Metric)
					h.isOnline = true
					d, exists := h.disks[mp]
					if !exists {
						d = &domain.InstanceDiskMetric{
							Mountpoint: mp,
							Device:     item.Metric["device"],
							FSType:     item.Metric["fstype"],
						}
						h.disks[mp] = d
					}
					d.FreeBytes = v
					if d.TotalBytes > 0 {
						d.UsedBytes = math.Max(0, d.TotalBytes-d.FreeBytes)
						d.UsagePct = math.Round((d.UsedBytes/d.TotalBytes)*1000) / 10
					}
				}
			}
		}
	}

	// Format disk sizes and human strings
	for _, h := range collector.hosts {
		for _, d := range h.disks {
			total := d.TotalBytes
			if total == 0 {
				total = d.UsedBytes + d.FreeBytes
				d.TotalBytes = total
			}
			if total > 0 {
				if d.UsedBytes == 0 && d.FreeBytes > 0 && d.FreeBytes < total {
					d.UsedBytes = total - d.FreeBytes
				}
				d.UsageHuman = fmt.Sprintf("%s / %s", formatBytes(d.UsedBytes), formatBytes(total))
				if d.UsagePct == 0 && d.UsedBytes > 0 {
					d.UsagePct = math.Round((d.UsedBytes/total)*1000) / 10
				}
			} else if d.UsagePct > 0 {
				d.UsageHuman = fmt.Sprintf("%.1f%%", d.UsagePct)
			}
		}
	}

	// 9. Process Network (MB/s)
	for _, k := range []string{"net_down_otel_1", "net_down_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						h := collector.getOrCreate(item.Metric)
						h.netDown = math.Round(math.Max(0, v)*100) / 100
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	if res, ok := results["net_down_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
					h := collector.getOrCreate(item.Metric)
					if h.netDown == 0 {
						h.netDown = math.Round(math.Max(0, v)*100) / 100
					}
					h.isOnline = true
				}
			}
		}
	}

	for _, k := range []string{"net_up_otel_1", "net_up_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
						h := collector.getOrCreate(item.Metric)
						h.netUp = math.Round(math.Max(0, v)*100) / 100
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	if res, ok := results["net_up_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) {
					h := collector.getOrCreate(item.Metric)
					if h.netUp == 0 {
						h.netUp = math.Round(math.Max(0, v)*100) / 100
					}
					h.isOnline = true
				}
			}
		}
	}

	// 10. Process Uptime (seconds)
	for _, k := range []string{"uptime_otel_1", "uptime_otel_2"} {
		if res, ok := results[k]; ok {
			for _, item := range res.Data.Result {
				if len(item.Value) > 1 {
					if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
						h := collector.getOrCreate(item.Metric)
						h.uptimeSeconds = &v
						h.hasOTel = true
						h.isOnline = true
					}
				}
			}
		}
	}
	if res, ok := results["uptime_node"]; ok {
		for _, item := range res.Data.Result {
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && v > 0 {
					h := collector.getOrCreate(item.Metric)
					if h.uptimeSeconds == nil {
						h.uptimeSeconds = &v
					}
					h.isOnline = true
				}
			}
		}
	}

	now := time.Now()

	for _, inst := range instances {
		// Never query or match Prometheus metrics for instances explicitly designated for SSH
		if inst.MetricSource == "ssh" {
			continue
		}

		var matched *hostMetricData
		instIP := strings.TrimSpace(inst.IPAddress)
		if instIP == "" {
			instIP = strings.TrimSpace(inst.Host)
		}
		instTarget := strings.TrimSpace(inst.PrometheusTarget)
		instNameLower := strings.ToLower(inst.Name)
		instHostLower := strings.ToLower(inst.Host)

		instTargetHost := ""
		if instTarget != "" {
			if th, _, err := net.SplitHostPort(instTarget); err == nil {
				instTargetHost = strings.TrimSpace(th)
			} else {
				instTargetHost = instTarget
			}
		}

		// Tier 1: Exact PrometheusTarget match (e.g. 10.20.3.36:8889 or 10.20.3.6:9100)
		if instTarget != "" {
			for _, h := range collector.hosts {
				if strings.EqualFold(h.instanceTarget, instTarget) || strings.HasPrefix(h.instanceTarget, instTarget+":") {
					matched = h
					break
				}
			}
		}

		// Tier 1b: Target host match without port (e.g. 10.20.3.36:8889 matches 10.20.3.36:9100)
		if matched == nil && instTargetHost != "" {
			for _, h := range collector.hosts {
				hTargetHost := ""
				if th, _, err := net.SplitHostPort(h.instanceTarget); err == nil {
					hTargetHost = strings.TrimSpace(th)
				} else {
					hTargetHost = h.instanceTarget
				}
				if hTargetHost != "" && strings.EqualFold(instTargetHost, hTargetHost) {
					matched = h
					break
				}
			}
		}

		// Tier 2: IP match (matches across any scraped port, e.g. 10.20.3.6 matches 10.20.3.6:9100)
		if matched == nil && instIP != "" {
			for _, h := range collector.hosts {
				if h.ipAddress == instIP || strings.HasPrefix(h.instanceTarget, instIP+":") || h.instanceTarget == instIP {
					matched = h
					break
				}
			}
		}

		// Tier 3: Hostname + IP match
		if matched == nil {
			for _, h := range collector.hosts {
				hLower := strings.ToLower(h.hostname)
				if hLower != "" && (hLower == instHostLower || strings.EqualFold(hLower, instNameLower) || (inst.Hostname != "" && strings.EqualFold(hLower, strings.ToLower(inst.Hostname)))) {
					if instIP != "" && (h.ipAddress == instIP || strings.HasPrefix(h.instanceTarget, instIP+":")) {
						matched = h
						break
					}
				}
			}
		}

		// Tier 4: Exact Hostname match alone (ONLY if IPs do not contradict each other)
		if matched == nil {
			for _, h := range collector.hosts {
				hLower := strings.ToLower(h.hostname)
				if hLower == "" {
					continue
				}
				// CRITICAL: If instance has an explicit IP address, and the Prometheus host has a different non-empty IP address, they CANNOT be the same machine!
				if instIP != "" && h.ipAddress != "" && !strings.EqualFold(instIP, h.ipAddress) {
					continue
				}
				if instIP != "" && h.instanceTarget != "" {
					hTargetHost := h.instanceTarget
					if th, _, err := net.SplitHostPort(h.instanceTarget); err == nil {
						hTargetHost = th
					}
					if net.ParseIP(hTargetHost) != nil && !strings.EqualFold(instIP, hTargetHost) {
						continue
					}
				}

				// Exact hostname match only! Loose substring matching (such as "whale-shark" matching "whale") is forbidden
				isExact := strings.EqualFold(hLower, instHostLower) || (inst.Hostname != "" && strings.EqualFold(hLower, strings.ToLower(inst.Hostname))) || strings.EqualFold(hLower, instNameLower)
				if isExact {
					matched = h
					break
				}
			}
		}

		// Tier 5: IP match fallback
		if matched == nil && instIP != "" {
			for _, h := range collector.hosts {
				if h.ipAddress == instIP || strings.HasPrefix(h.instanceTarget, instIP+":") {
					matched = h
					break
				}
			}
		}

		targetWithPort := fmt.Sprintf("%s:%d", instIP, inst.Port)
		isOnline := false
		if matched != nil {
			if upMap[matched.instanceTarget] || (instTarget != "" && upMap[instTarget]) || upMap[targetWithPort] || upMap[instIP] || matched.isOnline || matched.hasOTel {
				isOnline = true
			}
		}

		hasMetrics := matched != nil && (isOnline || matched.cpuPct != nil || matched.memPct != nil || len(matched.disks) > 0)

		if !hasMetrics {
			// If instance is linked to Remote Host, do NOT set an offline placeholder yet;
			// allow pollSSHInstances to collect telemetry via SSH!
			if inst.RemoteHostID != nil && *inst.RemoteHostID != "" {
				continue
			}
			inst.LiveMetrics = &domain.InstanceLiveMetrics{
				IsOnline:         false,
				AgentVersion:     "N/A",
				HasOTel:          false,
				CPUPct:           nil,
				CPUCount:         0,
				CPUPhysicalCount: 0,
				MemPct:           nil,
				MemUsedBytes:     0,
				MemFreeBytes:     0,
				MemTotalBytes:    0,
				DiskPct:          nil,
				Disks:            []domain.InstanceDiskMetric{},
				NetDownloadMB:    0,
				NetUploadMB:      0,
				NetTotalMB:       0,
				UptimeHuman:      "N/A",
				OSVersion:        "N/A",
				LastUpdated:      now,
			}
			continue
		}

		// Save detected hostname if inst doesn't have an explicit hostname
		if inst.Hostname == "" && matched.hostname != "" {
			inst.Hostname = matched.hostname
		}

		ver := matched.agentVersion
		if ver == "" {
			if matched.hasOTel {
				ver = "0.159.0"
			} else {
				ver = "node_exporter"
			}
		}

		// Overall disk calculation across real storage partitions (filtering loop, snap, boot, and docker overlay)
		var overallDiskPct *float64
		var diskList []domain.InstanceDiskMetric
		var sumUsed, sumTotal float64
		for _, d := range matched.disks {
			if isIgnoredMountPoint(d.Mountpoint, d.Device, d.FSType) {
				continue
			}
			if d.TotalBytes <= 0 {
				continue
			}
			diskList = append(diskList, *d)
			sumUsed += d.UsedBytes
			sumTotal += d.TotalBytes
		}
		// Fallback: if all disks were filtered, include root "/" or all available
		if sumTotal == 0 && len(matched.disks) > 0 {
			for _, d := range matched.disks {
				diskList = append(diskList, *d)
				if d.Mountpoint == "/" || sumTotal == 0 {
					sumUsed = d.UsedBytes
					sumTotal = d.TotalBytes
				}
			}
		}
		if sumTotal > 0 {
			pct := math.Round((sumUsed/sumTotal)*1000) / 10
			overallDiskPct = &pct
		} else if len(diskList) > 0 {
			pct := diskList[0].UsagePct
			overallDiskPct = &pct
		}

		cpuCount := matched.cpuCount
		if cpuCount == 0 && matched.cpuPct != nil {
			cpuCount = 1
		}

		netTotal := math.Round((matched.netDown+matched.netUp)*100) / 100

		// Format Uptime Human
		uptimeHuman := "N/A"
		if matched.uptimeSeconds != nil && *matched.uptimeSeconds > 0 {
			uptimeHuman = formatUptimeHuman(*matched.uptimeSeconds)
		}

		// Detect OS Version / Platform
		osVer := matched.osVersion
		if osVer == "" {
			isLinux := false
			isWindows := false
			for _, d := range matched.disks {
				if d.FSType == "ext4" || d.FSType == "xfs" || strings.HasPrefix(d.Mountpoint, "/") {
					isLinux = true
				}
				if d.FSType == "ntfs" || strings.HasPrefix(d.Mountpoint, "C:") {
					isWindows = true
				}
			}
			if isLinux {
				osVer = "Linux"
			} else if isWindows {
				osVer = "Windows"
			} else if matched.hasOTel {
				osVer = "Linux"
			} else {
				osVer = "N/A"
			}
		}

		inst.LiveMetrics = &domain.InstanceLiveMetrics{
			IsOnline:         isOnline,
			DetectedHostname: matched.hostname,
			AgentVersion:     ver,
			HasOTel:          matched.hasOTel,
			CPUPct:           matched.cpuPct,
			CPUCount:         cpuCount,
			CPUPhysicalCount: matched.cpuPhysicalCount,
			CPULoad1m:        matched.cpuLoad1m,
			CPULoad5m:        matched.cpuLoad5m,
			CPULoad15m:       matched.cpuLoad15m,
			MemPct:           matched.memPct,
			MemUsedBytes:     matched.memUsed,
			MemFreeBytes:     matched.memFree,
			MemTotalBytes:    matched.memTotal,
			DiskPct:          overallDiskPct,
			DiskUsedBytes:    sumUsed,
			DiskFreeBytes:    math.Max(0, sumTotal-sumUsed),
			DiskTotalBytes:   sumTotal,
			Disks:            diskList,
			NetDownloadMB:    matched.netDown,
			NetUploadMB:      matched.netUp,
			NetTotalMB:       netTotal,
			UptimeSeconds:    matched.uptimeSeconds,
			UptimeHuman:      uptimeHuman,
			OSVersion:        osVer,
			LastUpdated:      now,
		}
	}
}
