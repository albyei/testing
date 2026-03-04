package services

import (
	"errors"
	"fmt"
	"time"
	"trimly/internal/dto"
	"trimly/internal/models"

	"gorm.io/gorm"
)

type BookingService struct {
	db                   *gorm.DB
	notificationService   *NotificationChannelService
}

func NewBookingService(db *gorm.DB, notificationService *NotificationChannelService) *BookingService {
	return &BookingService{
		db:                  db,
		notificationService:  notificationService,
	}
}

func (s *BookingService) GetDB() *gorm.DB {
	return s.db
}

func (s *BookingService) WithDB(db *gorm.DB) *BookingService {
	return &BookingService{db: db}
}

// CheckAvailability checks if barber is available at given time slot
func (s *BookingService) CheckAvailability(barberID uint, startTime, endTime time.Time) (bool, error) {
	var count int64

	// Get service duration to calculate end time
	// Check for overlapping bookings (simplified - just checking datetime range)
	// Fixed: use >= for startTime to reject bookings at exact start time
	err := s.db.Model(&models.Booking{}).
		Where("user_id = ? AND status IN ?", barberID, []string{"pending", "confirmed"}).
		Where("date_time < ? AND date_time >= ?", endTime, startTime).
		Count(&count).Error

	if err != nil {
		return false, err
	}

	return count == 0, nil
}

// CheckConflict returns conflicting bookings if any
func (s *BookingService) CheckConflict(barberID uint, startTime, endTime time.Time) ([]models.Booking, error) {
	var conflicts []models.Booking

	// Fixed: use >= for startTime to reject bookings at exact start time
	err := s.db.Where("user_id = ? AND status IN ?", barberID, []string{"pending", "confirmed"}).
		Where("date_time < ? AND date_time >= ?", endTime, startTime).
		Find(&conflicts).Error

	return conflicts, err
}

// CreateBooking creates a new booking
func (s *BookingService) CreateBooking(tenantID uint, req *dto.CreateBookingRequest, createdBy uint) (*models.Booking, error) {
	// Parse datetime
	dateTime, err := time.Parse("2006-01-02 15:04", req.DateTime)
	if err != nil {
		return nil, errors.New("invalid datetime format")
	}

	// Start transaction for atomic operations
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Validate barber is assigned to the branch and belongs to tenant
	var barber models.User
	if err := tx.Where("id = ? AND tenant_id = ?", req.BarberID, tenantID).First(&barber).Error; err != nil {
		tx.Rollback()
		return nil, errors.New("barber not found")
	}

	if barber.BranchID == nil || *barber.BranchID != req.BranchID {
		tx.Rollback()
		return nil, errors.New("barber is not assigned to this branch")
	}

	// Calculate end time using transaction
	var service models.Service
	if err := tx.Where("tenant_id = ? AND id = ?", tenantID, req.ServiceID).First(&service).Error; err != nil {
		tx.Rollback()
		return nil, errors.New("service not found")
	}
	endTime := dateTime.Add(time.Duration(service.DurationMinutes) * time.Minute)

	// Check availability using transaction
	available, err := s.CheckAvailability(req.BarberID, dateTime, endTime)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if !available {
		tx.Rollback()
		return nil, errors.New("barber is not available at this time")
	}

	// Create booking using transaction
	booking := models.Booking{
		TenantID:   tenantID,
		BranchID:   req.BranchID,
		UserID:     req.BarberID,
		CustomerID: req.CustomerID,
		ServiceID:   req.ServiceID,
		DateTime:    dateTime,
		Status:      "pending", // Auto-confirm later or require manual confirmation
	}

	if err := tx.Create(&booking).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	// Send notification after successful booking creation
	if s.notificationService != nil {
		s.notificationService.CreateNotification(tenantID, &req.CustomerID, "booking",
			"Booking Created", fmt.Sprintf("Your booking on %s has been created", dateTime.Format("2006-01-02 15:04")),
			map[string]interface{}{"booking_id": booking.ID})
	}

	return &booking, nil
}

// GetBookingByID returns booking by ID with relations
func (s *BookingService) GetBookingByID(tenantID, bookingID uint) (*models.Booking, error) {
	var booking models.Booking
	err := s.db.Preload("Branch").
		Preload("User").
		Preload("Customer").
		Preload("Service").
		Where("id = ? AND tenant_id = ?", bookingID, tenantID).
		First(&booking).Error

	if err != nil {
		return nil, errors.New("booking not found")
	}

	return &booking, nil
}

// GetBookingsByBarber returns bookings for a barber on specific date
func (s *BookingService) GetBookingsByBarber(tenantID, barberID uint, date time.Time, page, limit int) ([]models.Booking, int64, error) {
	var bookings []models.Booking
	var total int64

	startDate := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.Local)
	endDate := startDate.Add(24 * time.Hour)

	query := s.db.Model(&models.Booking{}).
		Where("tenant_id = ? AND user_id = ? AND date_time >= ? AND date_time < ?",
			tenantID, barberID, startDate, endDate).
		Preload("Customer").
		Preload("Service")

	query.Count(&total)

	offset := (page - 1) * limit
	query.Order("date_time ASC").Limit(limit).Offset(offset).Find(&bookings)

	return bookings, total, nil
}

// GetBookingsByCustomer returns bookings for a customer
func (s *BookingService) GetBookingsByCustomer(tenantID, customerID uint, page, limit int) ([]models.Booking, int64, error) {
	var bookings []models.Booking
	var total int64

	query := s.db.Model(&models.Booking{}).
		Where("tenant_id = ? AND customer_id = ?", tenantID, customerID).
		Preload("Branch").
		Preload("User").
		Preload("Service")

	query.Count(&total)

	offset := (page - 1) * limit
	query.Order("date_time DESC").Limit(limit).Offset(offset).Find(&bookings)

	return bookings, total, nil
}

// UpdateBookingStatus updates booking status
func (s *BookingService) UpdateBookingStatus(tenantID, bookingID uint, status string, reason string) error {
	var booking models.Booking
	if err := s.db.Where("id = ? AND tenant_id = ?", bookingID, tenantID).First(&booking).Error; err != nil {
		return errors.New("booking not found")
	}

	// Append notes if reason provided
	if reason != "" {
		if booking.Notes != "" {
			booking.Notes = booking.Notes + "\n" + reason
		} else {
			booking.Notes = reason
		}
	}

	booking.Status = status

	if err := s.db.Save(&booking).Error; err != nil {
		return err
	}

	// Send notification when status changes to "confirmed"
	if s.notificationService != nil && status == "confirmed" {
		s.notificationService.SendBookingNotification(&booking, "whatsapp")
	}

	return nil
}

// CancelBooking cancels a booking
func (s *BookingService) CancelBooking(tenantID, bookingID uint, reason string) error {
	return s.UpdateBookingStatus(tenantID, bookingID, "cancelled", reason)
}

// ConfirmBooking confirms a booking
func (s *BookingService) ConfirmBooking(tenantID, bookingID uint) error {
	result := s.db.Model(&models.Booking{}).
		Where("id = ? AND tenant_id = ?", bookingID, tenantID).
		Update("status", "confirmed")

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("booking not found")
	}

	return nil
}

// GetAvailability returns available time slots for a barber on a specific date
func (s *BookingService) GetAvailability(barberID uint, date time.Time) ([]dto.Slot, error) {
	// Get barber details to find branch
	var user models.User
	if err := s.db.Where("id = ?", barberID).First(&user).Error; err != nil {
		return nil, errors.New("barber not found")
	}

	if user.BranchID == nil {
		return nil, errors.New("barber is not assigned to a branch")
	}

	// Get branch operating hours
	var branch models.Branch
	if err := s.db.Where("id = ?", *user.BranchID).First(&branch).Error; err != nil {
		return nil, errors.New("branch not found")
	}

	// Parse branch hours
	openHour, _ := time.Parse("15:04", branch.OpenTime)
	closingHour, _ := time.Parse("15:04", branch.CloseTime)

	// Fallback to default hours if parsing fails
	openingHour := openHour.Hour()
	closingHourHour := closingHour.Hour()
	if closingHourHour == 0 {
		// Default to 21:00 if not set
		closingHourHour = 21
	}
	if openingHour == 0 {
		// Default to 9:00 if not set
		openingHour = 9
	}

	var slots []dto.Slot
	currentTime := time.Date(date.Year(), date.Month(), date.Day(), openingHour, 0, 0, 0, time.Local)

	for currentTime.Hour() < closingHourHour {
		slotEnd := currentTime.Add(30 * time.Minute)

		// Check availability
		available, _ := s.CheckAvailability(barberID, currentTime, slotEnd)

		slots = append(slots, dto.Slot{
			StartTime: currentTime.Format("15:04"),
			EndTime:   slotEnd.Format("15:04"),
			Available: available,
		})

		currentTime = slotEnd.Add(30 * time.Minute)
	}

	return slots, nil
}
