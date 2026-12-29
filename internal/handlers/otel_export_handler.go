package handlers

import (
	"net/http"

	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

type OTelExportHandler struct {
	svc *services.OTelExportService
}

func NewOTelExportHandler(svc *services.OTelExportService) *OTelExportHandler {
	return &OTelExportHandler{svc: svc}
}

func (h *OTelExportHandler) Get(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": h.svc.GetSettings()})
}

func (h *OTelExportHandler) Save(c *gin.Context) {
	var in services.OTelExportSettings
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid telemetry export settings"})
		return
	}
	saved, err := h.svc.SaveSettings(c.Request.Context(), in)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error(), "data": saved})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Telemetry export settings saved and applied.", "data": saved})
}

type otelExportTestRequest struct {
	services.OTelExportSettings
	Target string `json:"target"`
}

func (h *OTelExportHandler) Test(c *gin.Context) {
	var req otelExportTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid telemetry export settings"})
		return
	}
	if err := h.svc.TestSettings(c.Request.Context(), req.OTelExportSettings, req.Target); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Test telemetry exported to the endpoint successfully."})
}
