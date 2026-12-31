package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/queue"
	"go-hephaestus/internal/repository"

	"github.com/google/uuid"
)

type MonitoringInstanceService struct {
	instRepo       *repository.MonitoringInstanceRepository
	remoteHostRepo *repository.RemoteHostRepository
	promService    *PrometheusService
	workerPool     *queue.WorkerPool
	zabbixRepo     *repository.ZabbixRepository
	zabbixSvc      *ZabbixService

	vpsService     *VpsService
	pollCycleCount int

	// Metrics Cache & Polling Engine
	pollMu          sync.Mutex
	cacheMu         sync.RWMutex
	metricsCache    map[string]*domain.InstanceLiveMetrics
	lastPolledAt    time.Time
	isPolling       bool
	pollInterval    time.Duration
	stopChan        chan struct{}
	pollTriggerChan chan struct{}

	// Docker Containers Cache
	dockerCacheMu    sync.RWMutex
	dockerCache      []*domain.DockerContainerMetric
	dockerLastPolled time.Time
}

func NewMonitoringInstanceService(
	instRepo *repository.MonitoringInstanceRepository,
	remoteHostRepo *repository.RemoteHostRepository,
	promService *PrometheusService,
	workerPool *queue.WorkerPool,
	vpsService *VpsService,
	zabbixRepo *repository.ZabbixRepository,
	zabbixSvc *ZabbixService,
) *MonitoringInstanceService {
	return &MonitoringInstanceService{
		instRepo:        instRepo,
		remoteHostRepo:  remoteHostRepo,
		promService:     promService,
		workerPool:      workerPool,
		vpsService:      vpsService,
		zabbixRepo:      zabbixRepo,
		zabbixSvc:       zabbixSvc,
		metricsCache:    make(map[string]*domain.InstanceLiveMetrics),
		dockerCache:     make([]*domain.DockerContainerMetric, 0),
		pollInterval:    60 * time.Second, // default 60s; the admin can still pick 30s
		stopChan:        make(chan struct{}),
		pollTriggerChan: make(chan struct{}, 1),
	}
}

// StartBackgroundEngine starts the periodic polling queue engine to fetch metrics from Prometheus in background

func (s *MonitoringInstanceService) StartBackgroundEngine() {
	if s.workerPool != nil {
		s.workerPool.RegisterHandler("monitoring_instance_poll", func(ctx context.Context, job *domain.Job, updateProgress func(progress int, msg string)) error {
			s.pollAllMetricsOnce(ctx)
			return nil
		})
	}

	go func() {
		// Wait 2 seconds on startup before initial poll
		time.Sleep(2 * time.Second)
		s.pollAllMetricsOnce(context.Background())

		s.cacheMu.RLock()
		interval := s.pollInterval
		s.cacheMu.RUnlock()

		if interval <= 0 {
			interval = 60 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-s.stopChan:
				return
			case <-s.pollTriggerChan:
				s.pollAllMetricsOnce(context.Background())
			case <-ticker.C:
				s.cacheMu.RLock()
				curInterval := s.pollInterval
				s.cacheMu.RUnlock()

				if curInterval != interval && curInterval > 0 {
					interval = curInterval
					ticker.Reset(interval)
				}
				if interval > 0 {
					s.pollAllMetricsOnce(context.Background())
				}
			}
		}
	}()
	logger.Info("MonitoringEngine", "Background Prometheus metric polling engine started (Default: 60s)")
}

func (s *MonitoringInstanceService) Stop() {
	close(s.stopChan)
}

func (s *MonitoringInstanceService) TriggerImmediatePoll() {
	select {
	case s.pollTriggerChan <- struct{}{}:
	default:
	}
}

// PollNowSync triggers a fresh metric polling cycle synchronously and blocks until it completes

func (s *MonitoringInstanceService) PollNowSync(ctx context.Context) {
	if s.promService != nil {
		s.promService.InvalidateCache()
	}
	s.pollAllMetricsOnce(ctx)
}

func (s *MonitoringInstanceService) SetPollInterval(d time.Duration) {
	s.cacheMu.Lock()
	s.pollInterval = d
	s.cacheMu.Unlock()
	logger.Info("MonitoringEngine", fmt.Sprintf("Auto-refresh polling interval updated to %v", d))
}

func (s *MonitoringInstanceService) GetEngineStatus() map[string]interface{} {
	s.cacheMu.RLock()
	lastPolledAt := s.lastPolledAt
	intervalSec := int(s.pollInterval.Seconds())
	isPolling := s.isPolling
	cachedInstances := len(s.metricsCache)
	s.cacheMu.RUnlock()

	s.dockerCacheMu.RLock()
	cachedContainers := len(s.dockerCache)
	dockerLastPolled := s.dockerLastPolled
	s.dockerCacheMu.RUnlock()

	return map[string]interface{}{
		"lastPolledAt":        lastPolledAt,
		"pollIntervalSeconds": intervalSec,
		"isPolling":           isPolling,
		"cachedInstances":     cachedInstances,
		"cachedContainers":    cachedContainers,
		"dockerLastPolledAt":  dockerLastPolled,
	}
}

// pollAllMetricsOnce runs batch metrics retrieval with a strict timeout and updates the in-memory cache

func (s *MonitoringInstanceService) ListInstances(
	ctx context.Context,
	userID int,
	userRole string,
	groupFilter string,
	tagFilter string,
	fetchMetrics bool,
) ([]*domain.MonitoringInstance, error) {
	instances, err := s.instRepo.List(ctx, userID, userRole, groupFilter, tagFilter)
	if err != nil {
		return nil, err
	}

	if fetchMetrics && len(instances) > 0 {
		s.cacheMu.RLock()
		missingMetrics := false
		for _, inst := range instances {
			if cached, exists := s.metricsCache[inst.ID]; exists {
				inst.LiveMetrics = cached
			} else if inst.LiveMetrics != nil {
				// Keep metrics pre-loaded from DB (last_metrics)
			} else {
				missingMetrics = true
				// Clean N/A placeholder
				inst.LiveMetrics = &domain.InstanceLiveMetrics{
					IsOnline:      false,
					AgentVersion:  "N/A",
					HasOTel:       false,
					CPUPct:        nil,
					CPUCount:      0,
					MemPct:        nil,
					MemUsedBytes:  0,
					MemFreeBytes:  0,
					MemTotalBytes: 0,
					DiskPct:       nil,
					Disks:         []domain.InstanceDiskMetric{},
					NetDownloadMB: 0,
					NetUploadMB:   0,
					NetTotalMB:    0,
					LastUpdated:   s.lastPolledAt,
				}
			}
		}
		s.cacheMu.RUnlock()

		// Trigger background poll if any instance has no metrics yet
		if missingMetrics {
			s.TriggerImmediatePoll()
		}
	}

	return instances, nil
}

func (s *MonitoringInstanceService) GetInstance(
	ctx context.Context,
	id string,
	userID int,
	userRole string,
	fetchMetrics bool,
) (*domain.MonitoringInstance, error) {
	inst, err := s.instRepo.GetByID(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}

	if fetchMetrics {
		s.cacheMu.RLock()
		if cached, exists := s.metricsCache[inst.ID]; exists {
			inst.LiveMetrics = cached
		} else if inst.LiveMetrics != nil {
			// Keep metrics loaded from DB (last_metrics)
		} else {
			inst.LiveMetrics = &domain.InstanceLiveMetrics{
				IsOnline:      false,
				AgentVersion:  "N/A",
				HasOTel:       false,
				CPUPct:        nil,
				CPUCount:      0,
				MemPct:        nil,
				MemUsedBytes:  0,
				MemFreeBytes:  0,
				MemTotalBytes: 0,
				DiskPct:       nil,
				Disks:         []domain.InstanceDiskMetric{},
				NetDownloadMB: 0,
				NetUploadMB:   0,
				NetTotalMB:    0,
				LastUpdated:   s.lastPolledAt,
			}
		}
		s.cacheMu.RUnlock()
	}

	return inst, nil
}

func (s *MonitoringInstanceService) CreateInstance(
	ctx context.Context,
	req *domain.CreateMonitoringInstanceRequest,
	userID int,
) (*domain.MonitoringInstance, error) {
	inst := &domain.MonitoringInstance{
		Name:             req.Name,
		Host:             req.Host,
		IPAddress:        req.IPAddress,
		Port:             req.Port,
		InstanceType:     req.InstanceType,
		GroupName:        req.GroupName,
		Tags:             req.Tags,
		PrometheusTarget: req.PrometheusTarget,
		RemoteHostID:     req.RemoteHostID,
		MetricSource:     req.MetricSource,
		UserID:           &userID,
		Visibility:       req.Visibility,
		AlertEnabled:     req.AlertEnabled,
		Notes:            req.Notes,
	}

	if inst.MetricSource == "" {
		if inst.Port == 8889 || inst.Port == 9100 || inst.PrometheusTarget != "" {
			inst.MetricSource = "prometheus"
		} else {
			inst.MetricSource = "ssh"
		}
	}
	if inst.MetricSource == "prometheus" {
		inst.RemoteHostID = nil
	}
	if inst.MetricSource == "zabbix" {
		inst.RemoteHostID = nil
		inst.PrometheusTarget = ""
	}

	if inst.IPAddress == "" {
		inst.IPAddress = inst.Host
	}

	if inst.MetricSource == "ssh" {
		if req.SSHPort > 0 {
			inst.Port = req.SSHPort
		} else if inst.Port == 0 || inst.Port == 8889 {
			inst.Port = 22
		}

		// If no remote host linked, but user entered SSH credentials, auto-create and link a RemoteHostConfig
		if (inst.RemoteHostID == nil || *inst.RemoteHostID == "") && req.SSHUsername != "" {
			rhID := fmt.Sprintf("rhc-%s", uuid.New().String()[:8])
			sshPort := req.SSHPort
			if sshPort <= 0 {
				sshPort = 22
			}
			authType := req.SSHAuthType
			if authType == "" {
				authType = "password"
			}
			var passPtr, keyPtr *string
			if req.SSHPassword != "" {
				passPtr = &req.SSHPassword
			}
			if req.SSHKey != "" {
				keyPtr = &req.SSHKey
			}
			targetHost := inst.IPAddress
			if targetHost == "" {
				targetHost = inst.Host
			}
			rh := domain.RemoteHostConfig{
				ID:        rhID,
				Name:      inst.Name,
				Host:      targetHost,
				Port:      sshPort,
				Username:  req.SSHUsername,
				AuthType:  authType,
				Password:  passPtr,
				SSHKey:    keyPtr,
				GroupName: inst.GroupName,
				Tags:      inst.Tags,
			}
			if err := s.remoteHostRepo.Save(ctx, rh, userID, "ADMIN"); err == nil {
				inst.RemoteHostID = &rhID
			}
		} else if inst.RemoteHostID != nil && *inst.RemoteHostID != "" && (req.SSHPassword != "" || req.SSHKey != "" || req.SSHUsername != "") {
			if rh, err := s.remoteHostRepo.GetByID(ctx, *inst.RemoteHostID, userID, "ADMIN"); err == nil && rh != nil {
				if req.SSHPort > 0 {
					rh.Port = req.SSHPort
				}
				if req.SSHUsername != "" {
					rh.Username = req.SSHUsername
				}
				if req.SSHAuthType != "" {
					rh.AuthType = req.SSHAuthType
				}
				if req.SSHPassword != "" {
					rh.Password = &req.SSHPassword
				}
				if req.SSHKey != "" {
					rh.SSHKey = &req.SSHKey
				}
				_ = s.remoteHostRepo.Save(ctx, *rh, userID, "ADMIN")
			}
		}
	} else {
		if inst.Port == 0 {
			inst.Port = 8889
		}
	}

	if inst.MetricSource == "ssh" {
		inst.PrometheusTarget = ""
	} else if inst.PrometheusTarget == "" {
		inst.PrometheusTarget = fmt.Sprintf("%s:%d", inst.IPAddress, inst.Port)
	}

	if err := s.instRepo.Create(ctx, inst); err != nil {
		return nil, err
	}

	s.TriggerImmediatePoll()

	return inst, nil
}

func (s *MonitoringInstanceService) UpdateInstance(
	ctx context.Context,
	id string,
	req *domain.UpdateMonitoringInstanceRequest,
	userID int,
	userRole string,
) (*domain.MonitoringInstance, error) {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return nil, fmt.Errorf("permission denied: manage access required")
	}

	inst, err := s.instRepo.GetByID(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}

	inst.Name = req.Name
	inst.Host = req.Host
	inst.IPAddress = req.IPAddress
	inst.Port = req.Port
	inst.InstanceType = req.InstanceType
	inst.GroupName = req.GroupName
	inst.Tags = req.Tags
	inst.PrometheusTarget = req.PrometheusTarget
	inst.RemoteHostID = req.RemoteHostID
	if req.MetricSource != "" {
		inst.MetricSource = req.MetricSource
	}
	if inst.MetricSource == "" {
		if inst.RemoteHostID != nil && *inst.RemoteHostID != "" {
			inst.MetricSource = "ssh"
		} else if inst.Port == 8889 || inst.Port == 9100 || inst.PrometheusTarget != "" {
			inst.MetricSource = "prometheus"
		} else {
			inst.MetricSource = "ssh"
		}
	}
	if inst.MetricSource == "prometheus" {
		inst.RemoteHostID = nil
	} else if inst.MetricSource == "ssh" {
		inst.PrometheusTarget = ""
	} else if inst.MetricSource == "zabbix" {
		inst.RemoteHostID = nil
		inst.PrometheusTarget = ""
	}
	inst.Visibility = req.Visibility
	inst.AlertEnabled = req.AlertEnabled
	inst.Notes = req.Notes

	if inst.IPAddress == "" {
		inst.IPAddress = inst.Host
	}

	if inst.MetricSource == "ssh" {
		if req.SSHPort > 0 {
			inst.Port = req.SSHPort
		} else if inst.Port == 0 || inst.Port == 8889 {
			inst.Port = 22
		}

		if (inst.RemoteHostID == nil || *inst.RemoteHostID == "") && req.SSHUsername != "" {
			rhID := fmt.Sprintf("rhc-%s", uuid.New().String()[:8])
			sshPort := req.SSHPort
			if sshPort <= 0 {
				sshPort = 22
			}
			authType := req.SSHAuthType
			if authType == "" {
				authType = "password"
			}
			var passPtr, keyPtr *string
			if req.SSHPassword != "" {
				passPtr = &req.SSHPassword
			}
			if req.SSHKey != "" {
				keyPtr = &req.SSHKey
			}
			targetHost := inst.IPAddress
			if targetHost == "" {
				targetHost = inst.Host
			}
			rh := domain.RemoteHostConfig{
				ID:        rhID,
				Name:      inst.Name,
				Host:      targetHost,
				Port:      sshPort,
				Username:  req.SSHUsername,
				AuthType:  authType,
				Password:  passPtr,
				SSHKey:    keyPtr,
				GroupName: inst.GroupName,
				Tags:      inst.Tags,
			}
			if err := s.remoteHostRepo.Save(ctx, rh, userID, userRole); err == nil {
				inst.RemoteHostID = &rhID
			}
		} else if inst.RemoteHostID != nil && *inst.RemoteHostID != "" && (req.SSHPassword != "" || req.SSHKey != "" || req.SSHUsername != "") {
			if rh, err := s.remoteHostRepo.GetByID(ctx, *inst.RemoteHostID, userID, userRole); err == nil && rh != nil {
				if req.SSHPort > 0 {
					rh.Port = req.SSHPort
				}
				if req.SSHUsername != "" {
					rh.Username = req.SSHUsername
				}
				if req.SSHAuthType != "" {
					rh.AuthType = req.SSHAuthType
				}
				if req.SSHPassword != "" {
					rh.Password = &req.SSHPassword
				}
				if req.SSHKey != "" {
					rh.SSHKey = &req.SSHKey
				}
				_ = s.remoteHostRepo.Save(ctx, *rh, userID, userRole)
			}
		}
	} else {
		if inst.Port == 0 {
			inst.Port = 8889
		}
	}

	if err := s.instRepo.Update(ctx, inst); err != nil {
		return nil, err
	}

	s.TriggerImmediatePoll()

	return inst, nil
}

func (s *MonitoringInstanceService) DeleteInstance(
	ctx context.Context,
	id string,
	userID int,
	userRole string,
) error {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, userID, userRole)
	if err != nil {
		return err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return fmt.Errorf("permission denied: manage access required to delete instance")
	}

	if err := s.instRepo.Delete(ctx, id); err != nil {
		return err
	}

	s.cacheMu.Lock()
	delete(s.metricsCache, id)
	s.cacheMu.Unlock()

	return nil
}

func (s *MonitoringInstanceService) ToggleAlert(
	ctx context.Context,
	id string,
	alertEnabled bool,
	userID int,
	userRole string,
) error {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, userID, userRole)
	if err != nil {
		return err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return fmt.Errorf("permission denied")
	}

	return s.instRepo.ToggleAlert(ctx, id, alertEnabled)
}

func (s *MonitoringInstanceService) SyncFromRemoteHosts(
	ctx context.Context,
	req *domain.SyncRemoteHostsRequest,
	userID int,
	userRole string,
) ([]*domain.MonitoringInstance, error) {
	remoteHosts, err := s.remoteHostRepo.List(ctx, userID, userRole)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve remote hosts: %w", err)
	}

	filterMap := make(map[string]bool)
	for _, id := range req.HostIDs {
		filterMap[id] = true
	}

	var synced []*domain.MonitoringInstance
	for _, rh := range remoteHosts {
		if len(filterMap) > 0 && !filterMap[rh.ID] {
			continue
		}
		inst, err := s.instRepo.UpsertFromRemoteHost(ctx, &rh, userID)
		if err != nil {
			continue
		}
		synced = append(synced, inst)
	}

	if len(synced) > 0 {
		s.TriggerImmediatePoll()
	}

	return synced, nil
}

func (s *MonitoringInstanceService) ListShares(
	ctx context.Context,
	id string,
	userID int,
	userRole string,
) ([]domain.MonitoringInstanceShare, error) {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, userID, userRole)
	if err != nil {
		return nil, err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return nil, fmt.Errorf("permission denied")
	}

	return s.instRepo.ListShares(ctx, id)
}

func (s *MonitoringInstanceService) AddShare(
	ctx context.Context,
	id string,
	req *domain.ShareMonitoringInstanceRequest,
	currentUserID int,
	userRole string,
) error {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, currentUserID, userRole)
	if err != nil {
		return err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return fmt.Errorf("permission denied: only owner or manager can share instance")
	}

	share := &domain.MonitoringInstanceShare{
		InstanceID: id,
		UserID:     req.UserID,
		Permission: req.Permission,
		SharedBy:   &currentUserID,
	}

	return s.instRepo.AddShare(ctx, share)
}

func (s *MonitoringInstanceService) DeleteShare(
	ctx context.Context,
	id string,
	targetUserID int,
	currentUserID int,
	userRole string,
) error {
	hasAccess, isOwner, perm, err := s.instRepo.CheckAccess(ctx, id, currentUserID, userRole)
	if err != nil {
		return err
	}
	if !hasAccess || (!isOwner && perm != "manage" && !domain.IsAdminRole(userRole)) {
		return fmt.Errorf("permission denied: only owner or manager can revoke shares")
	}

	return s.instRepo.DeleteShare(ctx, id, targetUserID)
}

func (s *MonitoringInstanceService) GetDistinctGroups(ctx context.Context, userID int, userRole string) ([]string, error) {
	return s.instRepo.GetDistinctGroups(ctx, userID, userRole)
}

// ============================================================================
// METRICS ENGINE: OpenTelemetry & Prometheus Collection
// ============================================================================
