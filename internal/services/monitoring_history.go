package services

import (
	"context"
	"fmt"
	"go-hephaestus/internal/core/domain"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func formatUptimeHuman(seconds float64) string {
	if seconds <= 0 {
		return "N/A"
	}
	totalSec := int64(seconds)
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	minutes := (totalSec % 3600) / 60
	secs := totalSec % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, secs)
	}
	return fmt.Sprintf("%ds", secs)
}

// isIgnoredMountPoint returns true if a mount point should be excluded from total host storage calculations

func isIgnoredMountPoint(mount, device, fsType string) bool {
	if mount == "" {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(mount))
	d := strings.ToLower(strings.TrimSpace(device))
	t := strings.ToLower(strings.TrimSpace(fsType))

	// 1. Snaps & Loop Devices
	if strings.HasPrefix(m, "/snap") || strings.HasPrefix(m, "/var/lib/snapd") || strings.Contains(m, "/snap/") {
		return true
	}
	if strings.HasPrefix(d, "/dev/loop") || strings.HasPrefix(d, "loop") {
		return true
	}

	// 2. Read-only / Virtual / Ephemeral Filesystems
	if t == "squashfs" || t == "tmpfs" || t == "devtmpfs" || t == "overlay" || t == "iso9660" || t == "udf" || t == "autofs" || t == "fuse.lxcfs" {
		return true
	}
	if d == "tmpfs" || d == "devtmpfs" || d == "udev" || d == "none" || d == "shm" || d == "overlay" {
		return true
	}

	// 3. Boot & EFI partitions (standard Linux kernel rotation leaves /boot at 80-90% without risking system capacity)
	if m == "/boot" || strings.HasPrefix(m, "/boot/") || m == "/efi" || strings.HasPrefix(m, "/efi/") {
		return true
	}

	// 4. Virtual tree mounts & Config/Secret file binds (Docker / LXC / Kubelet)
	if m == "/dev" || strings.HasPrefix(m, "/dev/") || m == "/run" || strings.HasPrefix(m, "/run/") || m == "/sys" || strings.HasPrefix(m, "/sys/") || m == "/proc" || strings.HasPrefix(m, "/proc/") {
		return true
	}
	if m == "/etc" || strings.HasPrefix(m, "/etc/") {
		return true
	}

	// 5. Optical drives / CD-ROM / Media mounts
	if strings.HasPrefix(d, "/dev/sr") || strings.HasPrefix(d, "/dev/cdrom") || strings.HasPrefix(m, "/media") || strings.HasPrefix(m, "/mnt/cdrom") {
		return true
	}

	// 6. Docker internal storage layers and container volumes
	if strings.Contains(m, "/docker/overlay2") || strings.Contains(m, "/docker/containers") || strings.Contains(m, "/var/lib/docker") || strings.Contains(m, "/containerd/") || strings.Contains(m, "/kubelet/") {
		return true
	}

	return false
}

// GetInstanceHistory retrieves historical series data for interactive line charts (View History)

func (s *MonitoringInstanceService) GetInstanceHistory(
	ctx context.Context,
	id string,
	timeRange string,
	userID int,
	userRole string,
) (*domain.InstanceHistoryResponse, error) {
	inst, err := s.instRepo.GetByID(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}

	ip := strings.TrimSpace(inst.IPAddress)
	if ip == "" {
		ip = strings.TrimSpace(inst.Host)
	}
	targetPattern := getInstancePattern(inst)

	now := time.Now()
	var startTime time.Time
	var step string

	switch timeRange {
	case "1h":
		startTime = now.Add(-1 * time.Hour)
		step = "30s"
	case "6h":
		startTime = now.Add(-6 * time.Hour)
		step = "2m"
	case "7d":
		startTime = now.Add(-7 * 24 * time.Hour)
		step = "30m"
	case "24h":
		fallthrough
	default:
		timeRange = "24h"
		startTime = now.Add(-24 * time.Hour)
		step = "5m"
	}

	if inst.MetricSource == "zabbix" {
		return s.getZabbixHistory(ctx, inst, timeRange, inst.ID)
	}

	// For SSH instances, retrieve historical telemetry directly from PostgreSQL table (instance_metrics_history)
	isSSH := inst.MetricSource == "ssh" || (inst.RemoteHostID != nil && *inst.RemoteHostID != "") || (inst.Port == 22 && (inst.PrometheusTarget == "" || inst.MetricSource != "prometheus"))
	if isSSH {
		dbHistory, err := s.instRepo.GetMetricsHistoryFromDB(ctx, inst.ID, startTime)
		if err != nil {
			return nil, err
		}
		if dbHistory != nil {
			dbHistory.TimeRange = timeRange
			return dbHistory, nil
		}
		return &domain.InstanceHistoryResponse{
			InstanceID: inst.ID,
			TimeRange:  timeRange,
			CPU:        []domain.MetricHistoryPoint{},
			Memory:     []domain.MetricHistoryPoint{},
			Disk:       []domain.MetricHistoryPoint{},
			NetIn:      []domain.MetricHistoryPoint{},
			NetOut:     []domain.MetricHistoryPoint{},
		}, nil
	}

	resp := &domain.InstanceHistoryResponse{
		InstanceID: inst.ID,
		TimeRange:  timeRange,
		CPU:        []domain.MetricHistoryPoint{},
		Memory:     []domain.MetricHistoryPoint{},
		Disk:       []domain.MetricHistoryPoint{},
		NetIn:      []domain.MetricHistoryPoint{},
		NetOut:     []domain.MetricHistoryPoint{},
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	parsePoints := func(res *promMatrixResponse) []domain.MetricHistoryPoint {
		var points []domain.MetricHistoryPoint
		if res == nil || res.Status != "success" || len(res.Data.Result) == 0 {
			return points
		}
		// Pick first series
		for _, rawPoint := range res.Data.Result[0].Values {
			if len(rawPoint) > 1 {
				var ts int64
				switch t := rawPoint[0].(type) {
				case float64:
					ts = int64(t)
				case int64:
					ts = t
				}
				if val, ok := parseFloat(rawPoint[1]); ok && !math.IsNaN(val) && !math.IsInf(val, 0) {
					points = append(points, domain.MetricHistoryPoint{
						Timestamp: ts,
						Value:     math.Round(val*100) / 100,
					})
				}
			}
		}
		return points
	}

	// 1. CPU History %
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if ip != "" {
			qHost := fmt.Sprintf(`(1 - avg(host_system_cpu_utilization_ratio{ip_address="%s",state="idle"})) * 100`, ip)
			r, err := s.executeRangeQuery(ctx, qHost, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qFallback := fmt.Sprintf(`(1 - (sum(rate(system_cpu_time_seconds_total{instance=~"%s",state="idle"}[2m])) / sum(rate(system_cpu_time_seconds_total{instance=~"%s"}[2m])))) * 100`, targetPattern, targetPattern)
			r, err := s.executeRangeQuery(ctx, qFallback, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qNode := fmt.Sprintf(`(1 - avg(rate(node_cpu_seconds_total{instance=~"%s",mode="idle"}[2m]))) * 100`, targetPattern)
			r, err := s.executeRangeQuery(ctx, qNode, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.CPU = pts
		mu.Unlock()
	}()

	// 2. Memory History %
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if ip != "" {
			qHost := fmt.Sprintf(`avg(host_system_memory_utilization_ratio{ip_address="%s",state="used"}) * 100`, ip)
			r, err := s.executeRangeQuery(ctx, qHost, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qNode := fmt.Sprintf(`(1 - ((node_memory_MemAvailable_bytes{instance=~"%s"} or (node_memory_MemFree_bytes{instance=~"%s"} + node_memory_Buffers_bytes{instance=~"%s"} + node_memory_Cached_bytes{instance=~"%s"})) / node_memory_MemTotal_bytes{instance=~"%s"})) * 100`, targetPattern, targetPattern, targetPattern, targetPattern, targetPattern)
			r, err := s.executeRangeQuery(ctx, qNode, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qFallback := fmt.Sprintf(`(sum(system_memory_usage_bytes{instance=~"%s",state="used"}) / sum(system_memory_usage_bytes{instance=~"%s",state!~"slab.*"})) * 100`, targetPattern, targetPattern)
			r, err := s.executeRangeQuery(ctx, qFallback, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.Memory = pts
		mu.Unlock()
	}()

	// 3. Disk History %
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if ip != "" {
			qHost := fmt.Sprintf(`avg(host_system_filesystem_utilization_ratio{ip_address="%s",mountpoint="/"}) * 100`, ip)
			r, err := s.executeRangeQuery(ctx, qHost, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qFallback := fmt.Sprintf(`(sum(system_filesystem_usage_bytes{instance=~"%s",state="used"}) / (sum(system_filesystem_usage_bytes{instance=~"%s",state="used"}) + sum(system_filesystem_usage_bytes{instance=~"%s",state="free"}))) * 100`, targetPattern, targetPattern, targetPattern)
			r, err := s.executeRangeQuery(ctx, qFallback, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qNode := fmt.Sprintf(`((node_filesystem_size_bytes{instance=~"%s",mountpoint="/"} - node_filesystem_free_bytes{instance=~"%s",mountpoint="/"}) / node_filesystem_size_bytes{instance=~"%s",mountpoint="/"}) * 100`, targetPattern, targetPattern, targetPattern)
			r, err := s.executeRangeQuery(ctx, qNode, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.Disk = pts
		mu.Unlock()
	}()

	// 4. Net In (Download MB/s)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if ip != "" {
			qHost := fmt.Sprintf(`sum(rate(host_system_network_io_bytes_total{ip_address="%s",direction="receive"}[2m])) / 1048576`, ip)
			r, err := s.executeRangeQuery(ctx, qHost, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qFallback := fmt.Sprintf(`sum(rate(system_network_io_bytes_total{instance=~"%s",direction="receive"}[2m])) / 1048576`, targetPattern)
			r, err := s.executeRangeQuery(ctx, qFallback, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qNode := fmt.Sprintf(`sum(rate(node_network_receive_bytes_total{instance=~"%s",device!~"lo|veth.*|docker.*"}[2m])) / 1048576`, targetPattern)
			r, err := s.executeRangeQuery(ctx, qNode, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.NetIn = pts
		mu.Unlock()
	}()

	// 5. Net Out (Upload MB/s)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if ip != "" {
			qHost := fmt.Sprintf(`sum(rate(host_system_network_io_bytes_total{ip_address="%s",direction="transmit"}[2m])) / 1048576`, ip)
			r, err := s.executeRangeQuery(ctx, qHost, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qFallback := fmt.Sprintf(`sum(rate(system_network_io_bytes_total{instance=~"%s",direction="transmit"}[2m])) / 1048576`, targetPattern)
			r, err := s.executeRangeQuery(ctx, qFallback, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 {
			qNode := fmt.Sprintf(`sum(rate(node_network_transmit_bytes_total{instance=~"%s",device!~"lo|veth.*|docker.*"}[2m])) / 1048576`, targetPattern)
			r, err := s.executeRangeQuery(ctx, qNode, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.NetOut = pts
		mu.Unlock()
	}()

	wg.Wait()

	// If Prometheus returned no data, fallback to PostgreSQL database history
	if len(resp.CPU) == 0 && len(resp.Memory) == 0 {
		dbHistory, err := s.instRepo.GetMetricsHistoryFromDB(ctx, inst.ID, startTime)
		if err == nil && dbHistory != nil && (len(dbHistory.CPU) > 0 || len(dbHistory.Memory) > 0) {
			dbHistory.TimeRange = timeRange
			return dbHistory, nil
		}
	}

	return resp, nil
}

// GetContainerHistory retrieves historical series data for interactive line charts for a Docker container

func (s *MonitoringInstanceService) GetContainerHistory(
	ctx context.Context,
	containerID string,
	containerName string,
	hostname string,
	ipAddress string,
	timeRange string,
) (*domain.InstanceHistoryResponse, error) {
	now := time.Now()
	var startTime time.Time
	var step string

	switch timeRange {
	case "1h":
		startTime = now.Add(-1 * time.Hour)
		step = "30s"
	case "6h":
		startTime = now.Add(-6 * time.Hour)
		step = "2m"
	case "7d":
		startTime = now.Add(-7 * 24 * time.Hour)
		step = "30m"
	case "24h":
		fallthrough
	default:
		timeRange = "24h"
		startTime = now.Add(-24 * time.Hour)
		step = "5m"
	}

	instID := containerID
	if instID == "" {
		instID = containerName
	}

	resp := &domain.InstanceHistoryResponse{
		InstanceID: instID,
		TimeRange:  timeRange,
		CPU:        []domain.MetricHistoryPoint{},
		Memory:     []domain.MetricHistoryPoint{},
		Disk:       []domain.MetricHistoryPoint{},
		NetIn:      []domain.MetricHistoryPoint{},
		NetOut:     []domain.MetricHistoryPoint{},
	}

	var matchers []string
	if containerID != "" {
		matchers = append(matchers, fmt.Sprintf(`container_id=~"^%s.*"`, regexp.QuoteMeta(containerID)))
	} else if containerName != "" {
		matchers = append(matchers, fmt.Sprintf(`container_name="%s"`, containerName))
	}
	if hostname != "" {
		matchers = append(matchers, fmt.Sprintf(`hostname="%s"`, hostname))
	}

	filter := strings.Join(matchers, ",")
	if filter != "" {
		filter = "{" + filter + "}"
	}

	nameFilter := ""
	if containerName != "" {
		nameFilter = fmt.Sprintf(`{container_name="%s"}`, containerName)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	parsePoints := func(res *promMatrixResponse) []domain.MetricHistoryPoint {
		var points []domain.MetricHistoryPoint
		if res == nil || res.Status != "success" || len(res.Data.Result) == 0 {
			return points
		}
		for _, rawPoint := range res.Data.Result[0].Values {
			if len(rawPoint) > 1 {
				var ts int64
				switch t := rawPoint[0].(type) {
				case float64:
					ts = int64(t)
				case int64:
					ts = t
				}
				if val, ok := parseFloat(rawPoint[1]); ok && !math.IsNaN(val) && !math.IsInf(val, 0) {
					points = append(points, domain.MetricHistoryPoint{
						Timestamp: ts,
						Value:     math.Round(val*100) / 100,
					})
				}
			}
		}
		return points
	}

	// 1. CPU History %
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if filter != "" {
			q := fmt.Sprintf(`avg(container_cpu_utilization_ratio%s)`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && nameFilter != "" {
			q := fmt.Sprintf(`avg(container_cpu_utilization_ratio%s)`, nameFilter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && filter != "" {
			q := fmt.Sprintf(`sum(rate(container_cpu_usage_nanoseconds_total%s[2m])) / 10000000`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.CPU = pts
		mu.Unlock()
	}()

	// 2. Memory History %
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if filter != "" {
			q := fmt.Sprintf(`avg(container_memory_percent_ratio%s)`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && nameFilter != "" {
			q := fmt.Sprintf(`avg(container_memory_percent_ratio%s)`, nameFilter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && filter != "" {
			q := fmt.Sprintf(`(sum(container_memory_usage_total_bytes%s) / sum(container_memory_usage_limit_bytes%s)) * 100`, filter, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.Memory = pts
		mu.Unlock()
	}()

	// 3. Disk / Block I/O (MB/s)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if filter != "" {
			q := fmt.Sprintf(`sum(rate(container_blockio_io_service_bytes_recursive_total%s[2m])) / 1048576`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && nameFilter != "" {
			q := fmt.Sprintf(`sum(rate(container_blockio_io_service_bytes_recursive_total%s[2m])) / 1048576`, nameFilter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.Disk = pts
		mu.Unlock()
	}()

	// 4. Net In (Download MB/s)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if filter != "" {
			q := fmt.Sprintf(`sum(rate(container_network_io_usage_rx_bytes_total%s[2m])) / 1048576`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && nameFilter != "" {
			q := fmt.Sprintf(`sum(rate(container_network_io_usage_rx_bytes_total%s[2m])) / 1048576`, nameFilter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.NetIn = pts
		mu.Unlock()
	}()

	// 5. Net Out (Upload MB/s)
	wg.Add(1)
	go func() {
		defer wg.Done()
		var pts []domain.MetricHistoryPoint
		if filter != "" {
			q := fmt.Sprintf(`sum(rate(container_network_io_usage_tx_bytes_total%s[2m])) / 1048576`, filter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		if len(pts) == 0 && nameFilter != "" {
			q := fmt.Sprintf(`sum(rate(container_network_io_usage_tx_bytes_total%s[2m])) / 1048576`, nameFilter)
			r, err := s.executeRangeQuery(ctx, q, startTime, now, step)
			if err == nil {
				pts = parsePoints(r)
			}
		}
		mu.Lock()
		resp.NetOut = pts
		mu.Unlock()
	}()

	wg.Wait()

	return resp, nil
}

// ==================== ZABBIX METRICS POLLING ENGINE ====================

// pollZabbixInstances fills live metrics for instances using the active Zabbix server.
// Instances are matched to Zabbix hosts by IP address, technical name or visible name.

func (s *MonitoringInstanceService) getZabbixHistory(ctx context.Context, inst *domain.MonitoringInstance, timeRange, instanceID string) (*domain.InstanceHistoryResponse, error) {
	resp := &domain.InstanceHistoryResponse{
		InstanceID: instanceID,
		TimeRange:  timeRange,
		CPU:        []domain.MetricHistoryPoint{},
		Memory:     []domain.MetricHistoryPoint{},
		Disk:       []domain.MetricHistoryPoint{},
		NetIn:      []domain.MetricHistoryPoint{},
		NetOut:     []domain.MetricHistoryPoint{},
	}
	if s.zabbixSvc == nil || s.zabbixRepo == nil {
		return nil, fmt.Errorf("Zabbix integration is not configured")
	}
	cfg, err := s.zabbixRepo.GetActive(ctx)
	if err != nil {
		return nil, err
	}
	hosts, err := s.zabbixSvc.GetHosts(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to list Zabbix hosts: %w", err)
	}
	h := matchZabbixHost(hosts, inst.IPAddress, inst.Host, inst.Name)
	if h == nil {
		return nil, fmt.Errorf("no Zabbix host matches %s (checked IP, hostname and name)", inst.Host)
	}
	items, err := s.zabbixSvc.GetItems(ctx, cfg, h.ID)
	if err != nil {
		return nil, err
	}
	cpu, mem, disk, netIn, netOut, cpuIdle := selectZabbixHistoryItems(items)

	fetch := func(item *domain.ZabbixItem) ([]domain.MetricHistoryPoint, string) {
		out := []domain.MetricHistoryPoint{}
		if item == nil {
			return out, ""
		}
		points, units, err := s.zabbixSvc.GetHistory(ctx, cfg, h.ID, item.ID, timeRange)
		if err != nil {
			return out, units
		}
		for _, p := range points {
			ts, err := time.Parse(time.RFC3339, p.Timestamp)
			if err != nil {
				continue
			}
			out = append(out, domain.MetricHistoryPoint{Timestamp: ts.Unix(), Value: p.Value})
		}
		return out, units
	}

	resp.CPU, _ = fetch(cpu)
	if cpuIdle {
		for i := range resp.CPU {
			resp.CPU[i].Value = math.Round(math.Max(0, math.Min(100, 100-resp.CPU[i].Value))*100) / 100
		}
	}
	resp.Memory, _ = fetch(mem)
	resp.Disk, _ = fetch(disk)
	var netInUnits, netOutUnits string
	resp.NetIn, netInUnits = fetch(netIn)
	resp.NetOut, netOutUnits = fetch(netOut)

	toMBps := func(units string) float64 {
		switch strings.ToLower(strings.TrimSpace(units)) {
		case "bps":
			return 1.0 / 8 / 1048576
		case "kbps":
			return 1000.0 / 8 / 1048576
		case "mbps":
			return 1000000.0 / 8 / 1048576
		case "b", "bytes", "byte":
			return 1.0 / 1048576
		}
		return 1
	}
	scale := func(points []domain.MetricHistoryPoint, factor float64) {
		if factor == 1 {
			return
		}
		for i := range points {
			points[i].Value = math.Round(points[i].Value*factor*100) / 100
		}
	}
	scale(resp.NetIn, toMBps(netInUnits))
	scale(resp.NetOut, toMBps(netOutUnits))
	return resp, nil
}

// ==================== SSH METRICS POLLING ENGINE ====================

// pollSSHInstances polls telemetry for instances that are configured for SSH metric collection
// or acts as seamless fallback for Prometheus instances when Prometheus returns no telemetry.

func parseHumanBytes(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0
	}
	re := regexp.MustCompile(`^([0-9.]+)\s*([A-Za-z]+)?$`)
	match := re.FindStringSubmatch(s)
	if len(match) < 2 {
		return 0
	}
	val, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0
	}
	unit := ""
	if len(match) > 2 {
		unit = strings.ToUpper(strings.TrimSpace(match[2]))
	}
	switch {
	case strings.HasPrefix(unit, "T"):
		return val * 1024 * 1024 * 1024 * 1024
	case strings.HasPrefix(unit, "G"):
		return val * 1024 * 1024 * 1024
	case strings.HasPrefix(unit, "M"):
		return val * 1024 * 1024
	case strings.HasPrefix(unit, "K"):
		return val * 1024
	default:
		return val
	}
}

// parseLoadAverage parses 1m, 5m, 15m load numbers from strings like '0.10, 0.15, 0.20'
