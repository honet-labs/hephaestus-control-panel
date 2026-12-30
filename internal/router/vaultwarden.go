package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Vaultwarden / Bitwarden E2EE Integration (Feature: security)
func registerVaultwarden(api *gin.RouterGroup, h Handlers) {
	api.GET("/vaultwarden/config", middleware.RequirePermission("security", "read"), h.Vaultwarden.GetConfig)
	api.GET("/vaultwarden/configs", middleware.RequirePermission("security", "read"), h.Vaultwarden.ListConfigs)
	api.POST("/vaultwarden/config", middleware.RequirePermission("security", "manage"), h.Vaultwarden.SaveConfig)
	api.POST("/vaultwarden/test", middleware.RequirePermission("security", "read"), h.Vaultwarden.TestConnection)
	api.GET("/vaultwarden/ciphers", middleware.RequirePermission("security", "read"), h.Vaultwarden.GetCiphers)
	api.POST("/vaultwarden/ciphers", middleware.RequirePermission("security", "manage"), h.Vaultwarden.CreateCipher)
	api.PUT("/vaultwarden/ciphers/:id", middleware.RequirePermission("security", "manage"), h.Vaultwarden.UpdateCipher)
	api.DELETE("/vaultwarden/ciphers/:id", middleware.RequirePermission("security", "manage"), h.Vaultwarden.DeleteCipher)
	api.POST("/vaultwarden/sync", middleware.RequirePermission("security", "manage"), h.Vaultwarden.SyncVault)
	api.DELETE("/vaultwarden/config", middleware.RequirePermission("security", "manage"), h.Vaultwarden.DeleteConfig)
	api.GET("/vaultwarden/folders", middleware.RequirePermission("security", "read"), h.Vaultwarden.GetFolders)
	api.POST("/vaultwarden/folders", middleware.RequirePermission("security", "manage"), h.Vaultwarden.CreateFolder)
	api.PUT("/vaultwarden/folders/:id", middleware.RequirePermission("security", "manage"), h.Vaultwarden.UpdateFolder)
	api.DELETE("/vaultwarden/folders/:id", middleware.RequirePermission("security", "manage"), h.Vaultwarden.DeleteFolder)
	api.GET("/vaultwarden/shares", middleware.RequirePermission("security", "read"), h.Vaultwarden.ListShares)
	api.POST("/vaultwarden/shares", middleware.RequirePermission("security", "manage"), h.Vaultwarden.AddShare)
	api.DELETE("/vaultwarden/shares/:userId", middleware.RequirePermission("security", "manage"), h.Vaultwarden.DeleteShare)
	api.POST("/vaultwarden/visibility", middleware.RequirePermission("security", "manage"), h.Vaultwarden.UpdateVisibility)
}
