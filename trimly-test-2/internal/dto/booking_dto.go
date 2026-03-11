package dto

type CreateBookingRequest struct {
	BranchID   uint   `json:"branch_id" binding:"required"`
	BarberID   uint   `json:"barber_id" binding:"required"`
	CustomerID uint   `json:"customer_id" binding:"required"`
	ServiceID  uint   `json:"service_id" binding:"required"`
	DateTime   string `json:"date_time" binding:"required,datetime=2006-01-02 15:04"`
	Notes      string `json:"notes"`
}

type BookingResponse struct {
	ID           uint   `json:"id"`
	BranchID     uint   `json:"branch_id"`
	BranchName   string `json:"branch_name"`
	BarberID     uint   `json:"barber_id"`
	BarberName   string `json:"barber_name"`
	CustomerID   uint   `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	ServiceID    uint   `json:"service_id"`
	ServiceName  string `json:"service_name"`
	DateTime     string `json:"date_time"`
	Status       string `json:"status"`
	DepositPaid  bool   `json:"deposit_paid"`
	Notes        string `json:"notes"`
	CreatedAt    string `json:"created_at"`
}

type AvailabilityResponse struct {
	BarberID   uint   `json:"barber_id"`
	BarberName string `json:"barber_name"`
	Date       string `json:"date"`
	Slots      []Slot `json:"slots"`
}

type Slot struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Available bool   `json:"available"`
}

type UpdateBookingStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=pending confirmed completed cancelled no-show"`
	Reason string `json:"reason"`
}

type CancelBookingRequest struct {
	Reason string `json:"reason" binding:"required"`
}

type BookingListRequest struct {
	BranchID   uint   `form:"branch_id"`
	BarberID   uint   `form:"barber_id"`
	CustomerID uint   `form:"customer_id"`
	Status     string `form:"status"`
	StartDate  string `form:"start_date"`
	EndDate    string `form:"end_date"`
}

type RescheduleBookingRequest struct {
	NewDateTime string `json:"new_date_time" binding:"required,datetime=2006-01-02 15:04"`
	BarberID    *uint  `json:"barber_id"`
	Reason      string `json:"reason"`
}

type AvailableSlotsRequest struct {
	Date      string `form:"date" binding:"required,date=2006-01-02"`
	BarberID  uint   `form:"barber_id" binding:"required"`
}
