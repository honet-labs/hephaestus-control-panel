package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"go-hephaestus/internal/cli"
	"go-hephaestus/internal/config"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/handlers"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/queue"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/router"
	"go-hephaestus/internal/scheduler"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

func main() {
	// Support direct CLI subcommands (e.g. reset-password, list-users, create-user)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "reset-password", "reset-admin", "passwd", "list-users", "create-user", "add-user", "cli":
			cli.RunCLI(os.Args[1:])
			return
		}
	}

	// 1. Load Configurations
	cfg := config.LoadConfig()

	// 2. Initialize Structured Logger with file rotation
	logger.InitLogger(cfg.LogsDir)
	logger.Info("Server", fmt.Sprintf("Starting Hephaestus Control Panel (HCP) v2.0.0 on port %d...", cfg.Port))
	if config.IsUsingDefaultSecretKey() {
		if cfg.Env == "production" {
			logger.Fatal("Security", "Production requires a unique APP_ENCRYPTION_KEY of at least 32 characters. Preserve the existing key when upgrading; do not rotate it without migrating encrypted credentials.", nil)
		}
		logger.Warn("Security", "CRITICAL WARNING: Running with default APP_ENCRYPTION_KEY! Please set a unique APP_ENCRYPTION_KEY in your .env file to ensure credential encryption security.")
	}

	// 3. Initialize PostgreSQL Connection Pool & Run Migrations with Retry
	var dbErr error
	for attempt := 1; attempt <= 15; attempt++ {
		dbCtx, cancelDB := context.WithTimeout(context.Background(), 5*time.Second)
		dbErr = database.InitDatabase(dbCtx, cfg)
		cancelDB()
		if dbErr == nil {
			logger.Info("Database", "PostgreSQL database connected and schema initialized successfully.")
			break
		}
		logger.Warn("Database", fmt.Sprintf("Waiting for PostgreSQL connection (attempt %d/15): %v", attempt, dbErr))
		time.Sleep(2 * time.Second)
	}
	if dbErr != nil {
		logger.Warn("Database", fmt.Sprintf("PostgreSQL connection incomplete (%v). Server will start in Setup/Recovery mode.", dbErr))
		// Keep retrying in the background so a slow/restarted database recovers
		// without restarting the engine (first-admin setup needs this pool).
		go func() {
			for {
				time.Sleep(10 * time.Second)
				retryCtx, cancelRetry := context.WithTimeout(context.Background(), 30*time.Second)
				err := database.InitDatabase(retryCtx, cfg)
				cancelRetry()
				if err == nil {
					logger.Info("Database", "PostgreSQL reconnected. Setup and API access restored.")
					return
				}
			}
		}()
	}

	// 4. Initialize Repositories
	userRepo := repository.NewUserRepository()
	configRepo := repository.NewConfigRepository()
	zabbixRepo := repository.NewZabbixRepository()
	snmpRepo := repository.NewSnmpRepository()
	remoteRepo := repository.NewRemoteHostRepository()
	sshConnRepo := repository.NewSSHConnectionRepository()
	topologyRepo := repository.NewTopologyRepository()
	backupRepo := repository.NewBackupRepository()
	otelRepo := repository.NewOTelRepository()
	vaultwardenRepo := repository.NewVaultwardenRepository()
	dockerRepo := repository.NewDockerRepository()
	reportRepo := repository.NewReportRepository()
	statusPageRepo := repository.NewStatusPageRepository()
	monitoringInstanceRepo := repository.NewMonitoringInstanceRepository()
	ipamRepo := repository.NewIpamRepository()
	serverInventoryRepo := repository.NewServerInventoryRepository()
	eventRepo := repository.NewEventRepository()

	// An installed panel must not run on the public fallback key: every stored	// credential would be encrypted with a key anyone can read from the source.
	// A fresh install may start without one so the setup wizard can run.
	if dbErr == nil && !config.SecretKeyConfigured() {
		state, _ := configRepo.GetAppConfig(context.Background(), "setup_completed")
		if state == "true" {
			logger.Error("Security", "APP_ENCRYPTION_KEY is missing or still the built-in default", nil)
			os.Exit(1)
		}
		logger.Warn("Security", "APP_ENCRYPTION_KEY is not configured; set it before completing setup, otherwise stored secrets use a public default key")
	}
	if dbErr == nil {
		if err := userRepo.SynchronizeFeaturePermissions(context.Background()); err != nil {
			logger.Warn("RBAC", fmt.Sprintf("could not synchronize role permissions: %v", err))
		}
	}

	// 5. Initialize Background Worker Pool & Scheduler
	workerPool := queue.InitWorkerPool(10)
	cronSched := scheduler.InitCronScheduler(backupRepo, userRepo)

	// 6. Initialize Services
	emailService := services.NewEmailService(configRepo)
	authService := services.NewAuthService(userRepo, configRepo, emailService)
	sshService := services.NewSSHService(remoteRepo)
	wsService := services.NewWsTerminalService(sshService)
	dockerService := services.NewDockerService(dockerRepo, remoteRepo, sshService)
	backupService := services.NewBackupService(backupRepo, sshService, dockerService)
	snmpService := services.NewSnmpService(snmpRepo, cfg.DataDir)
	icmpService := services.NewIcmpPingService(topologyRepo) // Registers ICMP worker
	topologyService := services.NewTopologyService(topologyRepo, configRepo, remoteRepo)
	openSearchService := services.NewOpenSearchService()
	openSearchService.RegisterWorker(workerPool)
	promService := services.NewPrometheusService(configRepo, sshService)
	vpsService := services.NewVpsService(remoteRepo, sshService)
	firewallService := services.NewFirewallService(remoteRepo, sshService)
	haproxyService := services.NewHAProxyService(sshConnRepo, sshService)
	wireGuardService := services.NewWireGuardService(sshConnRepo, sshService)
	grokService := services.NewGrokService()
	dpService := services.NewDataPrepperService(sshService)
	otelService := services.NewOTelService(otelRepo, sshService)
	vaultwardenService := services.NewVaultwardenService(vaultwardenRepo)
	backgroundStop := make(chan struct{})
	vaultwardenService.StartBackgroundSync(backgroundStop)
	systemService := services.NewSystemService()
	reportService := services.NewReportService(reportRepo, configRepo, openSearchService, promService)
	statusPageService := services.NewStatusPageService(statusPageRepo, topologyRepo, remoteRepo, configRepo, openSearchService, promService, sshService)
	zabbixSvc := services.NewZabbixService(zabbixRepo)
	monitoringInstanceService := services.NewMonitoringInstanceService(monitoringInstanceRepo, remoteRepo, promService, workerPool, vpsService, zabbixRepo, zabbixSvc)
	monitoringInstanceService.StartBackgroundEngine()
	ipamService := services.NewIpamService(ipamRepo, workerPool)
	ipamService.StartBackgroundEngine()
	serverInventoryService := services.NewServerInventoryService(serverInventoryRepo, remoteRepo, sshService)
	eventService := services.NewEventService(eventRepo, monitoringInstanceService, openSearchService, backupRepo)
	eventService.StartBackgroundEngine()

	otelExportService := services.NewOTelExportService()
	otelExportService.Init(context.Background())

	// 7. Initialize HTTP Handlers
	authHandler := handlers.NewAuthHandler(authService)
	setupHandler := handlers.NewSetupHandler(authService)
	remoteHostHandler := handlers.NewRemoteHostHandler(remoteRepo, sshService, wsService, authService, vpsService, firewallService)
	topologyHandler := handlers.NewTopologyHandler(topologyRepo, topologyService, icmpService)
	backupHandler := handlers.NewBackupHandler(backupRepo, backupService, cronSched)
	snmpHandler := handlers.NewSnmpHandler(snmpRepo, snmpService)
	openSearchHandler := handlers.NewOpenSearchHandler(openSearchService)
	promHandler := handlers.NewPrometheusHandler(promService)
	grokHandler := handlers.NewGrokHandler(grokService)
	dpHandler := handlers.NewDataPrepperHandler(dpService)
	otelHandler := handlers.NewOTelHandler(otelService, otelRepo)
	otelExportHandler := handlers.NewOTelExportHandler(otelExportService)
	vaultwardenHandler := handlers.NewVaultwardenHandler(vaultwardenService, vaultwardenRepo)
	dockerHandler := handlers.NewDockerHandler(dockerService, dockerRepo, authService)
	settingsHandler := handlers.NewSettingsHandler(configRepo, userRepo, systemService, authService, emailService)
	zabbixHandler := handlers.NewZabbixHandler(zabbixRepo, zabbixSvc)
	logsHandler := handlers.NewLogsHandler(authService)
	queueHandler := handlers.NewQueueHandler()
	reportHandler := handlers.NewReportHandler(reportService)
	statusPageHandler := handlers.NewStatusPageHandler(statusPageService, authService)
	monitoringInstanceHandler := handlers.NewMonitoringInstanceHandler(monitoringInstanceService)
	ipamHandler := handlers.NewIpamHandler(ipamService)
	serverInventoryHandler := handlers.NewServerInventoryHandler(serverInventoryService)
	eventHandler := handlers.NewEventHandler(eventService)
	haproxyHandler := handlers.NewHAProxyHandler(sshConnRepo, haproxyService)
	wireGuardHandler := handlers.NewWireGuardHandler(sshConnRepo, wireGuardService)
	sshConnHandler := handlers.NewSSHConnectionHandler(sshConnRepo, sshService)

	// 8. Gin Router Setup (per-module routers live in internal/router)
	r := router.New(router.Deps{
		Config:      cfg,
		ConfigRepo:  configRepo,
		UserRepo:    userRepo,
		AuthService: authService,
		PromService: promService,
		DPService:   dpService,
		Handlers: router.Handlers{
			Auth:               authHandler,
			Setup:              setupHandler,
			RemoteHost:         remoteHostHandler,
			Topology:           topologyHandler,
			Backup:             backupHandler,
			SNMP:               snmpHandler,
			OpenSearch:         openSearchHandler,
			Prometheus:         promHandler,
			Grok:               grokHandler,
			DataPrepper:        dpHandler,
			OTel:               otelHandler,
			OTelExport:         otelExportHandler,
			Vaultwarden:        vaultwardenHandler,
			Docker:             dockerHandler,
			Settings:           settingsHandler,
			Zabbix:             zabbixHandler,
			Logs:               logsHandler,
			Queue:              queueHandler,
			Report:             reportHandler,
			StatusPage:         statusPageHandler,
			MonitoringInstance: monitoringInstanceHandler,
			IPAM:               ipamHandler,
			ServerInventory:    serverInventoryHandler,
			Event:              eventHandler,
			HAProxy:            haproxyHandler,
			WireGuard:          wireGuardHandler,
			SSHConnection:      sshConnHandler,
		},
	})

	// Serve Static Frontend files (if built in web/dist)
	webDist := filepath.Join(".", "web", "dist")
	if _, err := os.Stat(webDist); err == nil {
		r.Static("/assets", filepath.Join(webDist, "assets"))
		r.NoRoute(func(c *gin.Context) {
			c.File(filepath.Join(webDist, "index.html"))
		})
	}

	// 9. HTTP Server with Graceful Shutdown
	// Do NOT set ReadTimeout or WriteTimeout here as they sever hijacked WebSocket connections (SSH Terminal) and long downloads
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           r,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("Server", fmt.Sprintf("HTTP Server listening on http://localhost:%d", cfg.Port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Server", "Failed to start HTTP server", err)
		}
	}()

	// Wait for interrupt signals
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Server", "Gracefully shutting down Hephaestus server...")
	ctxShutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	cronSched.Stop()
	close(backgroundStop)
	monitoringInstanceService.Stop()
	ipamService.StopBackgroundEngine()
	eventService.Stop()
	workerPool.Stop()

	otelExportService.Shutdown(ctxShutdown)

	if err := srv.Shutdown(ctxShutdown); err != nil {
		logger.Error("Server", "Server forced shutdown", err)
	}

	logger.Info("Server", "Hephaestus server stopped cleanly.")
}
