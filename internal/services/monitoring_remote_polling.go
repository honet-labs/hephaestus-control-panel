package services

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
)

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
