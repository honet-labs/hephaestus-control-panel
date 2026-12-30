package router

import (
	"github.com/gin-gonic/gin"
)

// User & Profile
func registerAuth(api *gin.RouterGroup, h Handlers) {
	api.GET("/auth/me", h.Auth.GetCurrentUser)
	api.POST("/auth/change-password", h.Auth.ChangePassword)
	api.GET("/auth/mfa/status", h.Auth.MFAStatus)
	api.POST("/auth/mfa/setup", h.Auth.MFASetup)
	api.POST("/auth/mfa/enable", h.Auth.MFAEnable)
	api.POST("/auth/mfa/disable", h.Auth.MFADisable)
}
