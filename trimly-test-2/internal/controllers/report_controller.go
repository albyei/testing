package controllers

import (
	"net/http"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

type ReportController struct {
	reportService *services.ReportService
}

func NewReportController(reportService *services.ReportService) *ReportController {
	return &ReportController{
		reportService: reportService,
	}
}

func (ctrl *ReportController) SalesReport(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "Sales report coming soon"})
}