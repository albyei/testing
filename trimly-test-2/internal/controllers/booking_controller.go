package controllers

import (
	"net/http"
	"strconv"
	"time"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

type BookingController struct {
	bookingService *services.BookingService
}

func NewBookingController(bookingService *services.BookingService) *BookingController {
	return &BookingController{
		bookingService: bookingService,
	}
}

// CreateBooking creates a new booking
func (ctrl *BookingController) CreateBooking(c *gin.Context) {
	var req dto.CreateBookingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	booking, err := ctrl.bookingService.
		WithDB(db).
		CreateBooking(claims.TenantID, &req, claims.UserID)

	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	c.JSON(201, gin.H{"data": booking})
}

// GetBooking returns booking details
func (ctrl *BookingController) GetBooking(c *gin.Context) {
	bookingIDStr := c.Param("id")
	bookingID, _ := strconv.ParseUint(bookingIDStr, 10, 32)

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	booking, err := ctrl.bookingService.WithDB(db).GetBookingByID(claims.TenantID, uint(bookingID))

	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}

	// Map to response
	response := dto.BookingResponse{
		ID:           booking.ID,
		BranchID:     booking.BranchID,
		BranchName:   booking.Branch.Name,
		BarberID:     booking.UserID,
		BarberName:   booking.User.Name,
		CustomerID:   booking.CustomerID,
		CustomerName: booking.Customer.Name,
		ServiceID:    booking.ServiceID,
		ServiceName:  booking.Service.Name,
		DateTime:     booking.DateTime.Format("2006-01-02 15:04"),
		Status:       booking.Status,
		DepositPaid:  false, // TODO: Add deposit tracking
		Notes:        booking.Notes,
		CreatedAt:    booking.CreatedAt.Format("2006-01-02 15:04:05"),
	}

	c.JSON(200, gin.H{"data": response})
}

// GetBookings returns bookings with filters
func (ctrl *BookingController) GetBookings(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	filterBy := c.Query("filter_by") // "barber" or "customer"
	idStr := c.Query("id")
	dateStr := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	date, _ := time.Parse("2006-01-02", dateStr)

	var bookings []models.Booking
	var total int64
	var err error

	if filterBy == "barber" && idStr != "" {
		barberID, _ := strconv.ParseUint(idStr, 10, 32)
		bookings, total, err = ctrl.bookingService.
			WithDB(db).
			GetBookingsByBarber(claims.TenantID, uint(barberID), date, page, limit)
	} else if filterBy == "customer" && idStr != "" {
		customerID, _ := strconv.ParseUint(idStr, 10, 32)
		bookings, total, err = ctrl.bookingService.
			WithDB(db).
			GetBookingsByCustomer(claims.TenantID, uint(customerID), page, limit)
	} else {
		// Get all bookings for tenant
		err = db.Model(&models.Booking{}).
			Where("tenant_id = ?", claims.TenantID).
			Preload("Branch").
			Preload("User").
			Preload("Customer").
			Preload("Service").
			Count(&total).
			Order("date_time DESC").
			Limit(limit).
			Offset((page - 1) * limit).
			Find(&bookings).Error
	}

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{
		"data":  bookings,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// UpdateBookingStatus updates booking status
func (ctrl *BookingController) UpdateBookingStatus(c *gin.Context) {
	bookingIDStr := c.Param("id")
	bookingID, _ := strconv.ParseUint(bookingIDStr, 10, 32)

	var req dto.UpdateBookingStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	if err := ctrl.bookingService.
		WithDB(db).
		UpdateBookingStatus(claims.TenantID, uint(bookingID), req.Status, req.Reason); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"message": "Booking status updated"})
}

// CancelBooking cancels a booking
func (ctrl *BookingController) CancelBooking(c *gin.Context) {
	bookingIDStr := c.Param("id")
	bookingID, _ := strconv.ParseUint(bookingIDStr, 10, 32)

	var req dto.CancelBookingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	if err := ctrl.bookingService.
		WithDB(db).
		CancelBooking(claims.TenantID, uint(bookingID), req.Reason); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"message": "Booking cancelled"})
}

// CheckAvailability checks barber availability
func (ctrl *BookingController) CheckAvailability(c *gin.Context) {
	barberIDStr := c.Query("barber_id")
	barberID, _ := strconv.ParseUint(barberIDStr, 10, 32)

	dateStr := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	date, _ := time.Parse("2006-01-02", dateStr)

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	// Get barber details
	var user models.User
	if err := db.Where("id = ? AND tenant_id = ?", barberID, claims.TenantID).First(&user).Error; err != nil {
		c.JSON(404, gin.H{"error": "barber not found"})
		return
	}

	// Get availability slots
	slots, _ := ctrl.bookingService.WithDB(db).GetAvailability(uint(barberID), date)

	response := dto.AvailabilityResponse{
		BarberID:   uint(barberID),
		BarberName: user.Name,
		Date:        dateStr,
		Slots:       slots,
	}

	c.JSON(200, gin.H{"data": response})
}

// ===== RESCHEDULE BOOKING =====

// RescheduleBooking reschedules an existing booking to a new time
func (ctrl *BookingController) RescheduleBooking(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	bookingIDStr := c.Param("id")
	bookingID, _ := strconv.ParseUint(bookingIDStr, 10, 32)

	var req dto.RescheduleBookingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	bookingService := ctrl.bookingService.WithDB(db)
	booking, err := bookingService.RescheduleBooking(claims.TenantID, uint(bookingID), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Map to response
	response := dto.BookingResponse{
		ID:           booking.ID,
		BranchID:     booking.BranchID,
		BarberID:     booking.UserID,
		CustomerID:   booking.CustomerID,
		ServiceID:    booking.ServiceID,
		DateTime:     booking.DateTime.Format("2006-01-02 15:04"),
		Status:       booking.Status,
		Notes:        booking.Notes,
		CreatedAt:    booking.CreatedAt.Format("2006-01-02 15:04:05"),
	}

	c.JSON(http.StatusOK, gin.H{"data": response})
}

// GetAvailableTimeSlots returns available time slots for rescheduling
func (ctrl *BookingController) GetAvailableTimeSlots(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	bookingIDStr := c.Param("id")
	bookingID, _ := strconv.ParseUint(bookingIDStr, 10, 32)

	var req dto.AvailableSlotsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	date, _ := time.Parse("2006-01-02", req.Date)

	bookingService := ctrl.bookingService.WithDB(db)
	slots, err := bookingService.GetAvailableTimeSlotsForDate(claims.TenantID, uint(bookingID), req.BarberID, date)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": slots})
}
