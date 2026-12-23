package handlers

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
)

type AuthHandler struct {
	authService *services.AuthService
}

func NewAuthHandler(authService *services.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

func setSessionCookie(c *gin.Context, token string, maxAge int) {
	isSecure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("hephaestus_session", token, maxAge, "/", "", isSecure, true)
}

func (h *AuthHandler) setSessionCookie(c *gin.Context, token string, maxAge int) {
	setSessionCookie(c, token, maxAge)
}

type LoginRequest struct {
	Username    string `json:"username" binding:"required"`
	Password    string `json:"password" binding:"required"`
	MFACode     string `json:"mfaCode"`
	NeverExpire bool   `json:"neverExpire"`
	RememberMe  bool   `json:"rememberMe"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Bad Request",
			"message": "Username and password are required.",
		})
		return
	}

	neverExpire := req.NeverExpire || req.RememberMe
	user, token, err := h.authService.Login(c.Request.Context(), strings.TrimSpace(req.Username), req.Password, strings.TrimSpace(req.MFACode), neverExpire, c.ClientIP())
	if err != nil {
		status := http.StatusUnauthorized
		errCode := "Unauthorized"
		if errors.Is(err, services.ErrMFARequired) {
			status = http.StatusUnprocessableEntity
			errCode = "MFA_REQUIRED"
		} else if errors.Is(err, services.ErrEmailNotVerified) {
			status = http.StatusForbidden
			errCode = "EMAIL_NOT_VERIFIED"
		}
		c.JSON(status, gin.H{
			"success": false,
			"error":   errCode,
			"message": err.Error(),
		})
		return
	}

	cookieMaxAge := 86400 // 24 hours default
	if neverExpire {
		cookieMaxAge = 86400 * 30 // 30 days max for remember-me (HCP-SEC-007)
	}
	h.setSessionCookie(c, token, cookieMaxAge)

	// HCP-SEC-008: Do not return raw session token in JSON response.
	// Session is transported exclusively via HttpOnly; Secure; SameSite=Strict cookie.
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"user": gin.H{
				"id":                  user.ID,
				"username":            user.Username,
				"role":                user.Role,
				"permissions":         user.Permissions,
				"forcePasswordChange": user.ForcePasswordChange,
				"mfaEnabled":          user.MFAEnabled,
			},
		},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	token := ""
	authHeader := c.GetHeader("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimPrefix(authHeader, "Bearer ")
	} else if cookie, err := c.Cookie("hephaestus_session"); err == nil {
		token = cookie
	}

	if token != "" {
		_ = h.authService.Logout(c.Request.Context(), token, c.ClientIP())
	}

	h.setSessionCookie(c, "", -1)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Logged out successfully."})
}

func (h *AuthHandler) GetCurrentUser(c *gin.Context) {
	user, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "Not authenticated"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": user})
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"oldPassword" binding:"required"`
		NewPassword string `json:"newPassword" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input"})
		return
	}

	userID := c.GetInt("userId")
	if err := h.authService.ChangePassword(c.Request.Context(), userID, req.OldPassword, req.NewPassword, c.ClientIP()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	h.setSessionCookie(c, "", -1)

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Password changed successfully."})
}

// SetupHandler handles initial installation wizard
type SetupHandler struct {
	authService *services.AuthService
}

func NewSetupHandler(authService *services.AuthService) *SetupHandler {
	return &SetupHandler{authService: authService}
}

func (h *SetupHandler) GetSetupStatus(c *gin.Context) {
	completed := h.authService.IsSetupCompleted(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"setupCompleted": completed,
		},
	})
}

func (h *SetupHandler) CompleteSetup(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Username and password required"})
		return
	}

	user, token, err := h.authService.CompleteSetup(c.Request.Context(), req.Username, req.Password, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	setSessionCookie(c, token, 86400)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Initial setup completed successfully.",
		"data": gin.H{
			"user": user,
		},
	})
}

// ==================== MFA ====================

func (h *AuthHandler) MFAStatus(c *gin.Context) {
	userID := c.GetInt("userId")
	enabled, err := h.authService.MFAStatus(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"enabled": enabled}})
}

func (h *AuthHandler) MFASetup(c *gin.Context) {
	userID := c.GetInt("userId")
	secret, uri, err := h.authService.MFASetup(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	qrDataURL := ""
	if png, err := qrcode.Encode(uri, qrcode.Medium, 256); err == nil {
		qrDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"secret":          secret,
		"provisioningUri": uri,
		"qrDataUrl":       qrDataURL,
	}})
}

func (h *AuthHandler) MFAEnable(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Authenticator code is required"})
		return
	}
	if err := h.authService.MFAEnable(c.Request.Context(), c.GetInt("userId"), strings.TrimSpace(req.Code), c.ClientIP()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "MFA enabled successfully."})
}

func (h *AuthHandler) MFADisable(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Authenticator code is required"})
		return
	}
	if err := h.authService.MFADisable(c.Request.Context(), c.GetInt("userId"), strings.TrimSpace(req.Code), c.ClientIP()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "MFA disabled successfully."})
}

// VerifyEmail consumes a public verification token from the emailed link.
func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Verification token is required"})
		return
	}
	if err := h.authService.VerifyEmail(c.Request.Context(), req.Token); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Email verified successfully. You can sign in now."})
}
