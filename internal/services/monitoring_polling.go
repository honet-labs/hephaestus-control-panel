package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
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
		// Run DB pruning once every 120 polling cycles (~2 hours at the 60s default)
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
