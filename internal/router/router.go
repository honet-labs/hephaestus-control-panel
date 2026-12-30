package router

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/handlers"
	"go-hephaestus/internal/middleware"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"
)

// Handlers groups every HTTP handler the API mounts. One field per module so a
// new module only adds a field here plus its registerX function.
type Handlers struct {
	Auth               *handlers.AuthHandler
	Setup              *handlers.SetupHandler
	RemoteHost         *handlers.RemoteHostHandler
	Topology           *handlers.TopologyHandler
	Backup             *handlers.BackupHandler
	SNMP               *handlers.SnmpHandler
	OpenSearch         *handlers.OpenSearchHandler
	Prometheus         *handlers.PrometheusHandler
	Grok               *handlers.GrokHandler
	DataPrepper        *handlers.DataPrepperHandler
	OTel               *handlers.OTelHandler
	OTelExport         *handlers.OTelExportHandler
	Vaultwarden        *handlers.VaultwardenHandler
	Docker             *handlers.DockerHandler
	Settings           *handlers.SettingsHandler
	Zabbix             *handlers.ZabbixHandler
	Logs               *handlers.LogsHandler
	Queue              *handlers.QueueHandler
	Report             *handlers.ReportHandler
	StatusPage         *handlers.StatusPageHandler
	MonitoringInstance *handlers.MonitoringInstanceHandler
	IPAM               *handlers.IpamHandler
	ServerInventory    *handlers.ServerInventoryHandler
	Event              *handlers.EventHandler
	HAProxy            *handlers.HAProxyHandler
	WireGuard          *handlers.WireGuardHandler
	SSHConnection      *handlers.SSHConnectionHandler
}

// Deps is everything the router needs that is not a handler.
type Deps struct {
	Config      *config.Config
	ConfigRepo  *repository.ConfigRepository
	UserRepo    *repository.UserRepository
	AuthService *services.AuthService
	PromService *services.PrometheusService
	DPService   *services.DataPrepperService
	Handlers    Handlers
}

// New builds the Gin engine with middleware, public routes, websockets and the
// authenticated /api/v1 tree.
func New(d Deps) *gin.Engine {
	cfg := d.Config
	h := d.Handlers

	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(middleware.TracingMiddleware())
	r.Use(gin.Recovery())
	r.Use(middleware.SecurityHeadersMiddleware())
	r.Use(middleware.RequestLoggerMiddleware())
	r.Use(middleware.GzipMiddleware())

	// Trust Docker internal bridge, localhost, and RFC1918 private subnets only,
	// so X-Forwarded-For cannot be spoofed by a direct client.
	_ = r.SetTrustedProxies([]string{
		"127.0.0.1",
		"::1",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
	})

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOriginFunc = func(origin string) bool {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			return true
		}
		for _, allowed := range cfg.AllowedOrigins {
			if strings.EqualFold(origin, strings.TrimSpace(allowed)) {
				return true
			}
		}
		if cfg.Env != "production" && gin.Mode() != gin.ReleaseMode {
			if origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" ||
				origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000" {
				return true
			}
		}
		return false
	}
	corsConfig.AllowCredentials = true
	corsConfig.AllowHeaders = []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Request-ID", "X-Requested-With"}
	corsConfig.AllowMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
	r.Use(cors.New(corsConfig))

	// Minimal health payload: no version or dependency detail.
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})

	setupGroup := r.Group("/api/v1/setup")
	{
		setupGroup.GET("/status", h.Setup.GetSetupStatus)
		setupGroup.POST("/complete", h.Setup.CompleteSetup)
	}

	ipAccess := middleware.IPAccessMiddleware(d.ConfigRepo, d.UserRepo)
	r.POST("/api/v1/auth/login", ipAccess, middleware.AuthRateLimitMiddleware(), h.Auth.Login)
	r.POST("/api/v1/auth/verify-email", middleware.AuthRateLimitMiddleware(), h.Auth.VerifyEmail)
	r.POST("/api/v1/auth/logout", h.Auth.Logout)

	r.GET("/api/v1/status-pages/public/:slug", h.StatusPage.GetPublicReport)

	// WebSocket endpoints authenticate in the handshake message.
	r.GET("/ws/remote-host", ipAccess, h.RemoteHost.HandleWebSocketTerminal)
	r.GET("/ws/docker-exec", ipAccess, h.Docker.HandleContainerExecWS)
	r.GET("/ws/logs", ipAccess, h.Logs.StreamLogsWebSocket)

	api := r.Group("/api/v1")
	api.Use(ipAccess)
	api.Use(middleware.GeneralRateLimitMiddleware())
	api.Use(middleware.AuthMiddleware(d.AuthService))
	api.Use(middleware.ActivityLogMiddleware(d.UserRepo))
	api.Use(handlers.IntegrationAccessGuard(d.PromService, d.DPService))

	registerAuth(api, h)
	registerRemoteHost(api, h)
	registerTopology(api, h)
	registerIPAM(api, h)
	registerBackup(api, h)
	registerSNMP(api, h)
	registerOpenSearch(api, h)
	registerPrometheus(api, h)
	registerMonitoring(api, h)
	registerInventory(api, h)
	registerIntegration(api, h)
	registerSettings(api, h)
	registerConnections(api, h)
	registerVaultwarden(api, h)
	registerInfrastructure(api, h)
	registerReports(api, h)
	registerStatusPages(api, h)
	registerEvents(api, h)

	return r
}
