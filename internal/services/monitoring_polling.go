package services

import (
	"context"
	"encoding/json"
	"fmt"
	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (s *MonitoringInstanceService) pollAllMetricsOnce(ctx context.Context) {
	s.pollMu.Lock()
	defer s.pollMu.Unlock()

	s.cacheMu.Lock()
	s.isPolling = true
	s.cacheMu.Unlock()

	defer func() {
		s.cacheMu.Lock()
		s.isPolling = false
		s.cacheMu.Unlock()
	}()

	// Query with 30-second timeout context to accommodate both Prometheus queries and SSH roundtrips
	pollCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)

	// 1. Poll Docker Containers concurrently
	go func() {
		defer wg.Done()
		s.pollDockerContainersOnce(pollCtx)
	}()

	// 2. Poll Server Instances concurrently
	go func() {
		defer wg.Done()
		instances, err := s.instRepo.List(pollCtx, 0, "ADMIN", "", "")
		if err != nil || len(instances) == 0 {
			return
		}

		start := time.Now()

		// Step A: Poll Prometheus metrics with dedicated 14-second context
		promCtx, promCancel := context.WithTimeout(pollCtx, 14*time.Second)
		s.BatchGetLiveMetrics(promCtx, instances)
		promCancel()

		// Step B: Poll SSH metrics with dedicated 15-second context (never starved by Prometheus queries)
		// Targets SSH instances and acts as seamless fallback for Prometheus instances with no telemetry
		sshCtx, sshCancel := context.WithTimeout(pollCtx, 15*time.Second)
		s.pollSSHInstances(sshCtx, instances)
		sshCancel()

		// Step C: Poll instances whose telemetry comes from the active Zabbix server
		zabbixCtx, zabbixCancel := context.WithTimeout(pollCtx, 12*time.Second)
		s.pollZabbixInstances(zabbixCtx, instances)
		zabbixCancel()

		now := time.Now()
		s.cacheMu.Lock()
		for _, inst := range instances {
			if inst.LiveMetrics == nil {
				// Clean N/A placeholder if both Prometheus and SSH failed or were unconfigured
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
			}

			s.metricsCache[inst.ID] = inst.LiveMetrics

			// Persist live metrics snapshot to DB for quick cold restarts
			_ = s.instRepo.SaveLiveMetrics(pollCtx, inst.ID, inst.LiveMetrics)

			// Save history point into DB
			var cpuVal, memVal, diskVal, netVal float64
			if inst.LiveMetrics.CPUPct != nil {
				cpuVal = *inst.LiveMetrics.CPUPct
			}
			if inst.LiveMetrics.MemPct != nil {
				memVal = *inst.LiveMetrics.MemPct
			}
			if inst.LiveMetrics.DiskPct != nil {
				diskVal = *inst.LiveMetrics.DiskPct
			}
			netVal = inst.LiveMetrics.NetTotalMB

			src := "prometheus"
			if inst.MetricSource == "zabbix" {
				src = "zabbix"
			} else if inst.MetricSource == "ssh" || (inst.MetricSource != "prometheus" && inst.Port == 22 && inst.RemoteHostID != nil && *inst.RemoteHostID != "") {
				src = "ssh"
			} else if inst.LiveMetrics.AgentVersion == "SSH (Fallback)" || inst.LiveMetrics.AgentVersion == "SSH (Agentless)" {
				src = "ssh"
			}
			_ = s.instRepo.SaveMetricsHistory(pollCtx, inst.ID, cpuVal, memVal, diskVal, netVal, inst.LiveMetrics.NetDownloadMB, inst.LiveMetrics.NetUploadMB, src)
		}
		s.lastPolledAt = time.Now()
		s.pollCycleCount++
		// Run DB pruning once every 120 polling cycles (~1 hour if 30s interval)
		if s.pollCycleCount%120 == 0 {
			go func() {
				pruneCtx, pruneCancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer pruneCancel()
				_ = s.instRepo.PruneMetricsHistory(pruneCtx, 7)
			}()
		}
		s.cacheMu.Unlock()

		logger.Info("MonitoringEngine", fmt.Sprintf("Polled metrics for %d instances in %v", len(instances), time.Since(start)))
	}()

	wg.Wait()
}

func (s *MonitoringInstanceService) pollDockerContainersOnce(ctx context.Context) {
	start := time.Now()

	type qJob struct {
		key string
		q   string
	}

	jobs := []qJob{
		{"cpu_util", "container_cpu_utilization_ratio"},
		{"cpu_ns", "container_cpu_usage_nanoseconds_total"},
		{"cpu_kernel_ns", "container_cpu_usage_kernelmode_nanoseconds_total"},
		{"cpu_user_ns", "container_cpu_usage_usermode_nanoseconds_total"},
		{"mem_pct", "container_memory_percent_ratio"},
		{"mem_usage", "container_memory_usage_total_bytes"},
		{"mem_limit", "container_memory_usage_limit_bytes"},
		{"mem_file", "container_memory_file_bytes"},
		{"net_rx", "container_network_io_usage_rx_bytes_total"},
		{"net_tx", "container_network_io_usage_tx_bytes_total"},
		{"net_rx_rate", "rate(container_network_io_usage_rx_bytes_total[2m])"},
		{"net_tx_rate", "rate(container_network_io_usage_tx_bytes_total[2m])"},
		{"net_rx_dropped", "container_network_io_usage_rx_dropped_total"},
		{"net_tx_dropped", "container_network_io_usage_tx_dropped_total"},
		{"block_io", "container_blockio_io_service_bytes_recursive_total"},
		{"block_io_rate", "rate(container_blockio_io_service_bytes_recursive_total[2m])"},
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

	containersMap := make(map[string]*domain.DockerContainerMetric)

	getOrCreate := func(labels map[string]string) *domain.DockerContainerMetric {
		cid := strings.TrimSpace(labels["container_id"])
		cname := strings.TrimSpace(labels["container_name"])
		host := strings.TrimSpace(labels["hostname"])
		ip := strings.TrimSpace(labels["ip_address"])

		key := cid
		if key == "" {
			key = host + ":" + cname
		}
		if key == ":" || key == "" {
			return nil
		}

		c, exists := containersMap[key]
		if !exists {
			c = &domain.DockerContainerMetric{
				ID:                key,
				ContainerID:       cid,
				ContainerName:     cname,
				ContainerHostname: labels["container_hostname"],
				ImageName:         labels["container_image_name"],
				Runtime:           labels["container_runtime"],
				Hostname:          host,
				IPAddress:         ip,
				Environment:       labels["environment"],
				IsOnline:          true,
				LastUpdated:       time.Now(),
			}
			if c.Runtime == "" {
				c.Runtime = "docker"
			}
			containersMap[key] = c
		} else {
			if c.ContainerName == "" && cname != "" {
				c.ContainerName = cname
			}
			if c.ImageName == "" && labels["container_image_name"] != "" {
				c.ImageName = labels["container_image_name"]
			}
			if c.Hostname == "" && host != "" {
				c.Hostname = host
			}
			if c.IPAddress == "" && ip != "" {
				c.IPAddress = ip
			}
			if c.ContainerHostname == "" && labels["container_hostname"] != "" {
				c.ContainerHostname = labels["container_hostname"]
			}
		}
		return c
	}

	// 1. Process CPU Util
	if res, ok := results["cpu_util"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					pct := math.Round(math.Max(0, v)*100) / 100
					c.CPUPct = &pct
				}
			}
		}
	}

	// 2. Process Mem Pct
	if res, ok := results["mem_pct"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					pct := math.Round(math.Max(0, math.Min(100, v))*100) / 100
					c.MemPct = &pct
				}
			}
		}
	}

	// 3. Process Mem Usage
	if res, ok := results["mem_usage"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.MemUsageBytes = v
				}
			}
		}
	}

	// 4. Process Mem Limit
	if res, ok := results["mem_limit"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.MemLimitBytes = v
				}
			}
		}
	}

	// 5. Process Mem File (Cache)
	if res, ok := results["mem_file"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.MemCacheBytes = v
				}
			}
		}
	}

	// 6. Process Net Rx & Tx Total
	if res, ok := results["net_rx"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.NetRxBytes += v
				}
			}
		}
	}
	if res, ok := results["net_tx"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.NetTxBytes += v
				}
			}
		}
	}

	// 7. Process Net Rx & Tx Rate
	if res, ok := results["net_rx_rate"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					c.NetRxRateMB += math.Round((v/(1024*1024))*100) / 100
				}
			}
		}
	}
	if res, ok := results["net_tx_rate"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					c.NetTxRateMB += math.Round((v/(1024*1024))*100) / 100
				}
			}
		}
	}

	// 8. Process Net Dropped
	if res, ok := results["net_rx_dropped"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.NetRxDropped += v
				}
			}
		}
	}
	if res, ok := results["net_tx_dropped"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.NetTxDropped += v
				}
			}
		}
	}

	// 9. Process Block I/O Total
	if res, ok := results["block_io"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			op := strings.ToLower(item.Metric["operation"])
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					if op == "read" {
						c.BlockReadBytes += v
					} else if op == "write" {
						c.BlockWriteBytes += v
					}
				}
			}
		}
	}

	// 10. Process Block I/O Rate
	if res, ok := results["block_io_rate"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			op := strings.ToLower(item.Metric["operation"])
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					mb := math.Round((v/(1024*1024))*100) / 100
					if op == "read" {
						c.BlockReadRateMB += mb
					} else if op == "write" {
						c.BlockWriteRateMB += mb
					}
				}
			}
		}
	}

	// 11. Process CPU nanoseconds
	if res, ok := results["cpu_ns"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.CPUTotalNs = v
				}
			}
		}
	}
	if res, ok := results["cpu_kernel_ns"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.CPUKernelNs = v
				}
			}
		}
	}
	if res, ok := results["cpu_user_ns"]; ok {
		for _, item := range res.Data.Result {
			c := getOrCreate(item.Metric)
			if c == nil {
				continue
			}
			if len(item.Value) > 1 {
				if v, ok := parseFloat(item.Value[1]); ok {
					c.CPUUserNs = v
				}
			}
		}
	}

	// Convert map to slice and sort
	var list []*domain.DockerContainerMetric
	for _, c := range containersMap {
		list = append(list, c)
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].Hostname != list[j].Hostname {
			return list[i].Hostname < list[j].Hostname
		}
		return strings.ToLower(list[i].ContainerName) < strings.ToLower(list[j].ContainerName)
	})

	s.dockerCacheMu.Lock()
	s.dockerCache = list
	s.dockerLastPolled = time.Now()
	s.dockerCacheMu.Unlock()

	logger.Info("MonitoringEngine", fmt.Sprintf("Polled metrics for %d docker containers in %v", len(list), time.Since(start)))
}

func (s *MonitoringInstanceService) ListDockerContainers(ctx context.Context, hostFilter string) ([]*domain.DockerContainerMetric, error) {
	s.dockerCacheMu.RLock()
	cacheLen := len(s.dockerCache)
	var result []*domain.DockerContainerMetric
	for _, c := range s.dockerCache {
		if hostFilter != "" && !strings.EqualFold(c.Hostname, hostFilter) && !strings.EqualFold(c.IPAddress, hostFilter) {
			continue
		}
		result = append(result, c)
	}
	s.dockerCacheMu.RUnlock()

	if cacheLen == 0 {
		pollCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		s.pollDockerContainersOnce(pollCtx)

		s.dockerCacheMu.RLock()
		result = nil
		for _, c := range s.dockerCache {
			if hostFilter != "" && !strings.EqualFold(c.Hostname, hostFilter) && !strings.EqualFold(c.IPAddress, hostFilter) {
				continue
			}
			result = append(result, c)
		}
		s.dockerCacheMu.RUnlock()
	}

	return result, nil
}

// Prometheus API response structures
type promVectorResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"` // [unix_timestamp, "value_string"]
		} `json:"result"`
	} `json:"data"`
}

type promMatrixResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Values [][]interface{}   `json:"values"` // [[unix_timestamp, "value_string"], ...]
		} `json:"result"`
	} `json:"data"`
}

func (s *MonitoringInstanceService) executeInstantQuery(ctx context.Context, promQL string) (*promVectorResponse, error) {
	raw, err := s.promService.QueryPromQLRaw(ctx, promQL)
	if err != nil {
		return nil, err
	}

	var res promVectorResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *MonitoringInstanceService) executeRangeQuery(ctx context.Context, promQL string, start, end time.Time, step string) (*promMatrixResponse, error) {
	raw, err := s.promService.QueryRangePromQL(ctx, promQL, start, end, step)
	if err != nil {
		return nil, err
	}

	var res promMatrixResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func parseFloat(val interface{}) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func formatBytes(bytes float64) string {
	const unit = 1024.0
	if bytes < unit {
		return fmt.Sprintf("%.0f B", bytes)
	}
	div, exp := unit, 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	if exp < len(units) {
		return fmt.Sprintf("%.1f %s", bytes/div, units[exp])
	}
	return fmt.Sprintf("%.1f GB", bytes/(1024*1024*1024))
}

func getInstancePattern(inst *domain.MonitoringInstance) string {
	if strings.TrimSpace(inst.PrometheusTarget) != "" {
		t := strings.TrimSpace(inst.PrometheusTarget)
		if h, _, err := net.SplitHostPort(t); err == nil {
			return fmt.Sprintf(`^(%s|%s(:[0-9]+)?)$`, regexp.QuoteMeta(t), regexp.QuoteMeta(h))
		}
		return fmt.Sprintf(`^(%s|%s(:[0-9]+)?)$`, regexp.QuoteMeta(t), regexp.QuoteMeta(t))
	}
	targetHost := strings.TrimSpace(inst.IPAddress)
	if targetHost == "" {
		targetHost = strings.TrimSpace(inst.Host)
	}
	if targetHost == "" {
		return ".*"
	}
	return fmt.Sprintf(`^%s(:[0-9]+)?$`, regexp.QuoteMeta(targetHost))
}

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

func (s *MonitoringInstanceService) pollZabbixInstances(ctx context.Context, instances []*domain.MonitoringInstance) {
	if s.zabbixSvc == nil || s.zabbixRepo == nil {
		return
	}
	var targets []*domain.MonitoringInstance
	for _, inst := range instances {
		if inst.MetricSource == "zabbix" {
			targets = append(targets, inst)
		}
	}
	if len(targets) == 0 {
		return
	}

	cfg, err := s.zabbixRepo.GetActive(ctx)
	if err != nil {
		logger.Warn("MonitoringEngine", fmt.Sprintf("Zabbix polling skipped: %v", err))
		return
	}
	hosts, err := s.zabbixSvc.GetHosts(ctx, cfg)
	if err != nil {
		logger.Warn("MonitoringEngine", fmt.Sprintf("Zabbix host lookup failed: %v", err))
		return
	}

	resolved := make(map[string]*domain.ZabbixHost, len(targets))
	var hostIDs []string
	seen := make(map[string]bool)
	for _, inst := range targets {
		h := matchZabbixHost(hosts, inst.IPAddress, inst.Host, inst.Name)
		if h == nil {
			continue
		}
		resolved[inst.ID] = h
		if !seen[h.ID] {
			seen[h.ID] = true
			hostIDs = append(hostIDs, h.ID)
		}
	}
	if len(hostIDs) == 0 {
		return
	}

	items, err := s.zabbixSvc.GetItemValues(ctx, cfg, hostIDs)
	if err != nil {
		logger.Warn("MonitoringEngine", fmt.Sprintf("Zabbix item fetch failed: %v", err))
		return
	}
	byHost := make(map[string][]ZabbixItemValue, len(hostIDs))
	for _, it := range items {
		byHost[it.HostID] = append(byHost[it.HostID], it)
	}
	for _, inst := range targets {
		h := resolved[inst.ID]
		if h == nil {
			continue
		}
		inst.LiveMetrics = applyZabbixItemValues(inst, h.ID, byHost[h.ID])
	}
}

// getZabbixHistory builds the standard instance history charts from Zabbix item history.

func (s *MonitoringInstanceService) pollSSHInstances(ctx context.Context, instances []*domain.MonitoringInstance) {
	if s.vpsService == nil {
		return
	}

	var allRH []domain.RemoteHostConfig
	if s.remoteHostRepo != nil {
		allRH, _ = s.remoteHostRepo.ListAll(ctx)
	}

	var targets []*domain.MonitoringInstance
	for _, inst := range instances {
		if inst.MetricSource == "zabbix" {
			continue
		}
		// If unlinked to Remote Host, attempt auto-resolution from registered remote hosts by IP, host, or name
		if (inst.RemoteHostID == nil || *inst.RemoteHostID == "") && len(allRH) > 0 {
			instIP := strings.TrimSpace(inst.IPAddress)
			if instIP == "" {
				instIP = strings.TrimSpace(inst.Host)
			}
			for _, rh := range allRH {
				if (instIP != "" && strings.EqualFold(rh.Host, instIP)) ||
					(inst.Host != "" && strings.EqualFold(rh.Host, inst.Host)) ||
					(inst.Name != "" && strings.EqualFold(rh.Name, inst.Name)) {
					rhID := rh.ID
					inst.RemoteHostID = &rhID
					_ = s.instRepo.Update(ctx, inst)
					break
				}
			}
		}

		if inst.RemoteHostID == nil || *inst.RemoteHostID == "" {
			continue
		}
		// Target 1: Configured specifically for SSH
		if inst.MetricSource == "ssh" {
			targets = append(targets, inst)
			continue
		}
		// Target 2: Configured for Prometheus (or empty), but Prometheus returned no data or is offline
		if inst.MetricSource == "prometheus" || inst.MetricSource == "" {
			if inst.LiveMetrics == nil || !inst.LiveMetrics.IsOnline || inst.LiveMetrics.CPUPct == nil {
				targets = append(targets, inst)
			}
		}
	}

	if len(targets) == 0 {
		return
	}

	// Concurrency limiter: dynamic concurrent SSH handshakes to protect local daemon and remote targets
	maxSSH := config.GetConfig().GetServiceThreads().SSHTelemetry
	if maxSSH <= 0 {
		maxSSH = 10
	}
	sem := make(chan struct{}, maxSSH)
	var wg sync.WaitGroup

	for _, inst := range targets {
		wg.Add(1)
		go func(target *domain.MonitoringInstance) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			// Strict 10-second context timeout per host
			hostCtx, hostCancel := context.WithTimeout(ctx, 10*time.Second)
			defer hostCancel()

			liveMetrics, err := s.fetchInstanceSSHMetrics(hostCtx, target)
			if err == nil && liveMetrics != nil {
				if target.MetricSource == "prometheus" {
					liveMetrics.AgentVersion = "SSH (Fallback)"
				}
				target.LiveMetrics = liveMetrics
			} else if err != nil {
				logger.Warn("MonitoringSSH", fmt.Sprintf("Failed to fetch SSH metrics for %s (%s): %v", target.Name, target.Host, err))
			}
		}(inst)
	}

	wg.Wait()
}

// fetchInstanceSSHMetrics fetches system utilization from remote host via SSH and maps to InstanceLiveMetrics

func (s *MonitoringInstanceService) fetchInstanceSSHMetrics(ctx context.Context, inst *domain.MonitoringInstance) (*domain.InstanceLiveMetrics, error) {
	if s.vpsService == nil || inst.RemoteHostID == nil || *inst.RemoteHostID == "" {
		return nil, fmt.Errorf("no remote host linked")
	}

	data, err := s.vpsService.GetMetrics(ctx, *inst.RemoteHostID)
	if err != nil {
		return nil, err
	}

	lm := s.mapVpsMetricsToLiveMetrics(data)
	if lm.DetectedHostname == "" {
		lm.DetectedHostname = inst.Name
	}
	return lm, nil
}

// FetchSSHMetricsNow forces an immediate SSH telemetry pull for a single instance

func (s *MonitoringInstanceService) FetchSSHMetricsNow(ctx context.Context, id string, userID int, userRole string) (*domain.InstanceLiveMetrics, error) {
	inst, err := s.instRepo.GetByID(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}
	if inst.RemoteHostID == nil || *inst.RemoteHostID == "" {
		return nil, fmt.Errorf("instance is not linked to any Remote Host SSH connection")
	}

	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	metrics, err := s.fetchInstanceSSHMetrics(callCtx, inst)
	if err != nil {
		return nil, err
	}

	// Update memory cache
	s.cacheMu.Lock()
	s.metricsCache[inst.ID] = metrics
	s.cacheMu.Unlock()

	// Persist live snapshot
	_ = s.instRepo.SaveLiveMetrics(ctx, inst.ID, metrics)

	// Persist history point
	var cpuVal, memVal, diskVal, netVal float64
	if metrics.CPUPct != nil {
		cpuVal = *metrics.CPUPct
	}
	if metrics.MemPct != nil {
		memVal = *metrics.MemPct
	}
	if metrics.DiskPct != nil {
		diskVal = *metrics.DiskPct
	}
	netVal = metrics.NetTotalMB
	_ = s.instRepo.SaveMetricsHistory(ctx, inst.ID, cpuVal, memVal, diskVal, netVal, metrics.NetDownloadMB, metrics.NetUploadMB, "ssh")

	return metrics, nil
}

// mapVpsMetricsToLiveMetrics transforms raw VPS metrics map into standard InstanceLiveMetrics

func (s *MonitoringInstanceService) mapVpsMetricsToLiveMetrics(data map[string]interface{}) *domain.InstanceLiveMetrics {
	lm := &domain.InstanceLiveMetrics{
		IsOnline:     true,
		AgentVersion: "SSH (Agentless)",
		HasOTel:      false,
		LastUpdated:  time.Now(),
		Disks:        []domain.InstanceDiskMetric{},
	}

	if h, ok := data["hostname"].(string); ok {
		lm.DetectedHostname = h
	}

	if osName, ok := data["osName"].(string); ok {
		kernel, _ := data["kernel"].(string)
		if kernel != "" && kernel != "-" {
			lm.OSVersion = fmt.Sprintf("%s (%s)", osName, kernel)
		} else {
			lm.OSVersion = osName
		}
	}

	if upt, ok := data["uptime"].(string); ok {
		lm.UptimeHuman = upt
	}

	if cores, ok := data["cpuCores"].(int); ok {
		lm.CPUCount = cores
	}

	if cpu, ok := data["cpuUsage"].(float64); ok {
		val := math.Round(cpu*10) / 10
		lm.CPUPct = &val
	}

	if loadStr, ok := data["loadAverage"].(string); ok && loadStr != "" {
		l1, l5, l15 := parseLoadAverage(loadStr)
		lm.CPULoad1m = l1
		lm.CPULoad5m = l5
		lm.CPULoad15m = l15
	}

	if memPct, ok := data["memPercent"].(float64); ok {
		val := math.Round(memPct*10) / 10
		lm.MemPct = &val
	}
	if memUsed, ok := data["memUsed"].(string); ok {
		lm.MemUsedBytes = parseHumanBytes(memUsed)
	}
	if memTotal, ok := data["memTotal"].(string); ok {
		lm.MemTotalBytes = parseHumanBytes(memTotal)
	}
	if memFree, ok := data["memFree"].(string); ok {
		lm.MemFreeBytes = parseHumanBytes(memFree)
	}

	if rawDisks, ok := data["disks"].([]map[string]interface{}); ok {
		var maxUsage float64
		var totalUsed, totalCap, totalFree float64
		foundRoot := false

		for _, d := range rawDisks {
			mount, _ := d["mount"].(string)
			fs, _ := d["filesystem"].(string)

			// Skip virtual, loop, snap, and docker overlay mounts
			if strings.HasPrefix(fs, "/dev/loop") || strings.HasPrefix(mount, "/snap") || strings.HasPrefix(mount, "/var/lib/snapd") {
				continue
			}
			if fs == "tmpfs" || fs == "devtmpfs" || fs == "squashfs" || fs == "udev" || fs == "none" || fs == "shm" || fs == "overlay" {
				continue
			}
			if strings.Contains(mount, "/docker/overlay2") || strings.Contains(mount, "/docker/containers") {
				continue
			}

			totStr, _ := d["total"].(string)
			usedStr, _ := d["used"].(string)
			availStr, _ := d["avail"].(string)

			pctVal := 0.0
			switch p := d["percent"].(type) {
			case int:
				pctVal = float64(p)
			case float64:
				pctVal = p
			}

			totBytes := parseHumanBytes(totStr)
			usedBytes := parseHumanBytes(usedStr)
			availBytes := parseHumanBytes(availStr)

			totalUsed += usedBytes
			totalCap += totBytes
			totalFree += availBytes

			diskMetric := domain.InstanceDiskMetric{
				Mountpoint: mount,
				Device:     fs,
				UsagePct:   pctVal,
				UsedBytes:  usedBytes,
				TotalBytes: totBytes,
				FreeBytes:  availBytes,
				UsageHuman: fmt.Sprintf("%s / %s (%.0f%%)", usedStr, totStr, pctVal),
			}
			lm.Disks = append(lm.Disks, diskMetric)

			if mount == "/" {
				foundRoot = true
				rootPct := pctVal
				lm.DiskPct = &rootPct
				lm.DiskUsedBytes = usedBytes
				lm.DiskTotalBytes = totBytes
				lm.DiskFreeBytes = availBytes
			} else if !foundRoot && pctVal > maxUsage {
				maxUsage = pctVal
			}
		}

		if !foundRoot && len(lm.Disks) > 0 {
			if totalCap > 0 {
				calcPct := math.Round((totalUsed/totalCap)*1000) / 10
				lm.DiskPct = &calcPct
				lm.DiskUsedBytes = totalUsed
				lm.DiskTotalBytes = totalCap
				lm.DiskFreeBytes = totalFree
			} else {
				lm.DiskPct = &maxUsage
			}
		}
	}

	if down, ok := data["netDownloadMb"].(float64); ok {
		lm.NetDownloadMB = down
	}
	if up, ok := data["netUploadMb"].(float64); ok {
		lm.NetUploadMB = up
	}
	if tot, ok := data["netTotalMb"].(float64); ok {
		lm.NetTotalMB = tot
	} else {
		lm.NetTotalMB = math.Round((lm.NetDownloadMB+lm.NetUploadMB)*100) / 100
	}

	return lm
}

// parseHumanBytes converts human readable strings like '15.2 GB', '500 MB', '15G', '2.0 TB' to bytes

func parseLoadAverage(loadStr string) (*float64, *float64, *float64) {
	cleaned := strings.ReplaceAll(loadStr, "/", " ")
	cleaned = strings.ReplaceAll(cleaned, ",", " ")
	fields := strings.Fields(cleaned)
	var l1, l5, l15 *float64
	if len(fields) > 0 {
		if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
			l1 = &v
		}
	}
	if len(fields) > 1 {
		if v, err := strconv.ParseFloat(fields[1], 64); err == nil {
			l5 = &v
		}
	}
	if len(fields) > 2 {
		if v, err := strconv.ParseFloat(fields[2], 64); err == nil {
			l15 = &v
		}
	}
	return l1, l5, l15
}
