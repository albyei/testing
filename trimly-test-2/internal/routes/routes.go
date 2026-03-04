package routes

import (
	"trimly/internal/common"
	"trimly/internal/controllers"
	"trimly/internal/middleware"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine) {
	// Initialize services
	notificationService := services.NewNotificationService(nil) // DB from middleware
	reportService := services.NewReportService(nil)
	inventoryService := services.NewInventoryService(notificationService)
	inventoryCountService := services.NewInventoryCountService(inventoryService, notificationService)
	loyaltyService := services.NewLoyaltyService(nil)
	paymentGatewayService := services.NewPaymentGatewayService(nil, nil)
	notificationChannelService := services.NewNotificationChannelService(nil)

	// Initialize controllers
	authCtrl := &controllers.AuthController{}
	branchCtrl := controllers.NewBranchController()
	userCtrl := controllers.NewUserController()
	barberChairCtrl := &controllers.BarberChairController{}
	serviceCtrl := &controllers.ServiceController{}
	productCtrl := &controllers.ProductController{}
	inventoryCtrl := controllers.NewInventoryController(
		notificationService,
		inventoryService,
		inventoryCountService,
	)
	notificationCtrl := controllers.NewNotificationController(notificationService)
	stockMovementCtrl := controllers.NewStockMovementController(inventoryService)
	paymentCtrl := &controllers.PaymentController{}
	reportCtrl := controllers.NewReportController(reportService)
	shiftCtrl := &controllers.ShiftController{}
	staffShiftCtrl := &controllers.StaffShiftController{}
	roleCtrl := &controllers.RoleController{}
	transactionCtrl := &controllers.TransactionController{
		TransactionService: services.NewTransactionService(nil),
	}
	loyaltyCtrl := controllers.NewLoyaltyController(loyaltyService)
	cartCtrl := controllers.NewCartController(transactionCtrl.TransactionService)
	paymentGatewayCtrl := controllers.NewPaymentGatewayController(paymentGatewayService)
	queueCtrl := controllers.NewQueueController(services.NewQueueService(nil), notificationChannelService)
	superAdminCtrl := controllers.NewSuperAdminController()

	// Booking controller
	bookingService := services.NewBookingService(nil, notificationChannelService)
	bookingCtrl := controllers.NewBookingController(bookingService)

	// === SUPER ADMIN ROUTES (Protected) ===
	// These routes are only accessible by SUPER_ADMIN platform users
	superAdmin := r.Group("/super-admin")
	superAdmin.Use(middleware.AuthMiddleware())
	superAdmin.Use(middleware.SuperAdminOnly())
	{
		// Subscription Plan Management (CRUD)
		superAdmin.POST("/subscription-plans", superAdminCtrl.CreateSubscriptionPlan)
		superAdmin.GET("/subscription-plans", superAdminCtrl.GetSubscriptionPlans)
		superAdmin.GET("/subscription-plans/:id", superAdminCtrl.GetSubscriptionPlan)
		superAdmin.PUT("/subscription-plans/:id", superAdminCtrl.UpdateSubscriptionPlan)
		superAdmin.PATCH("/subscription-plans/:id/status", superAdminCtrl.UpdatePlanStatus)
		superAdmin.DELETE("/subscription-plans/:id", superAdminCtrl.DeleteSubscriptionPlan)
	}

	// === PUBLIC ROUTES ===
	public := r.Group("/api")
	{
		public.GET("/plans", superAdminCtrl.GetPublicPlans)
		public.POST("/register", authCtrl.RegisterTenant)
		public.POST("/auth/login", authCtrl.LoginUser)
		public.POST("/platform/login", authCtrl.LoginPlatform)
		public.POST("/auth/refresh", authCtrl.RefreshToken)
	}

	// === PROTECTED ROUTES ===
	protected := r.Group("/api/v1")
	protected.Use(middleware.AuthMiddleware())
	{
		// Auth & Profile
		protected.GET("/me", func(c *gin.Context) {
			claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
			c.JSON(200, claims)
		})

		// Branches
		protected.POST("/branches", branchCtrl.Create)
		protected.GET("/branches", branchCtrl.List)
		protected.GET("/branches/:id", branchCtrl.Get)
		protected.PATCH("/branches/:id", branchCtrl.Update)
		protected.DELETE("/branches/:id", branchCtrl.Delete)
		protected.PATCH("/branches/:id/upload-logo", branchCtrl.UploadLogo)

		// Users
		protected.GET("/profile", userCtrl.GetProfile)
		protected.GET("/users/:id", middleware.PermissionMiddleware("view_users"), userCtrl.Get)
		protected.POST("/users", userCtrl.Create)
		protected.PATCH("/users/:id", userCtrl.Update)
		protected.DELETE("/users/:id", userCtrl.Delete)

		// Shifts (konsisten pakai /shifts)
		protected.GET("/shifts", shiftCtrl.GetShifts) // list — read allowed for all authenticated
		protected.POST("/shifts",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.CreateShift,
		)
		protected.GET("/shifts/:id", shiftCtrl.GetShift) // detail — read allowed for all authenticated
		protected.PATCH("/shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.UpdateShift,
		)
		protected.DELETE("/shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.DeleteShift,
		)

		// Staff Shifts (konsisten pakai /staff-shifts)
		protected.GET("/staff-shifts", staffShiftCtrl.GetStaffShifts) // list — read allowed for all authenticated
		protected.POST("/staff-shifts",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.CreateStaffShift,
		)
		protected.GET("/staff-shifts/:id", staffShiftCtrl.GetStaffShift) // detail — read allowed for all authenticated
		protected.PATCH("/staff-shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.UpdateStaffShift,
		)
		protected.DELETE("/staff-shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.DeleteStaffShift,
		)

		barberChairs := protected.Group("/barber-chairs")
		{
			barberChairs.GET("", barberChairCtrl.List) // read allowed for all authenticated
			barberChairs.POST("",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Create,
			)
			barberChairs.GET("/:id", barberChairCtrl.GetByID) // read allowed for all authenticated
			barberChairs.PATCH("/:id",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Update,
			)
			barberChairs.DELETE("/:id",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Delete,
			)
		}

		services := protected.Group("/services")
		{
			services.GET("", serviceCtrl.ListServices) // List boleh semua (tapi filter per branch)

			services.POST("",
				middleware.PermissionMiddleware("manage_services"),
				serviceCtrl.CreateService, // Controller handles validation
			)

			services.GET("/:id",
				middleware.BranchAccessFor("services"),
				serviceCtrl.GetService,
			)

			services.PATCH("/:id",
				middleware.PermissionMiddleware("manage_services"),
				middleware.BranchAccessFor("services"),
				serviceCtrl.UpdateService,
			)

			services.DELETE("/:id",
				middleware.PermissionMiddleware("manage_services"),
				middleware.BranchAccessFor("services"),
				serviceCtrl.DeleteService,
			)
		}

		// Inventory List (read-only, no perm khusus)
		protected.GET("/inventories", middleware.BranchAccessFromQuery(), inventoryCtrl.List)

		// Stock Movements (group untuk konsistensi)
		stockMovements := protected.Group("/stock-movements")
		{
			stockMovements.GET("",
				middleware.PermissionMiddleware("manage_inventory"), // Tambah perm untuk read history
				stockMovementCtrl.List,
			)
			stockMovements.POST("",
				middleware.PermissionMiddleware("manage_inventory"), // Hanya yang punya perm
				stockMovementCtrl.Create,
			)
		}

		// Inventory Transfers & Counts
		inventory := protected.Group("/inventory")
		{
			// Transfer stock between branches
			inventory.POST("/transfer",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.TransferStock,
			)
			// Inventory Counts (Stock Opname)
			inventory.POST("/counts",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.CreateCount,
			)
			inventory.GET("/counts",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.ListCounts,
			)
			inventory.GET("/counts/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.GetCount,
			)
			inventory.PUT("/counts/:id/details",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.UpdateCountDetails,
			)
			inventory.PUT("/counts/:id/approve",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.ApproveCount,
			)
		}

		// Notifications
		notifications := protected.Group("/notifications")
		{
			notifications.GET("",
				notificationCtrl.List,
			)
			notifications.GET("/unread-count",
				notificationCtrl.UnreadCount,
			)
			notifications.PUT("/:id/read",
				notificationCtrl.MarkAsRead,
			)
			notifications.PUT("/read-all",
				notificationCtrl.ReadAll,
			)
		}

		// Inventory Reports
		reports := protected.Group("/reports/inventory")
		{
			reports.GET("/valuation",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.InventoryValuation,
			)
			reports.GET("/low-stock",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.LowStock,
			)
			reports.GET("/expiring",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.Expiring,
			)
		}

		// Stock Movements Report (extended endpoint for filtering)
		protected.GET("/reports/stock-movements",
			middleware.PermissionMiddleware("view_reports"),
			reportCtrl.StockMovements,
		)

		// Loyalty Points
		loyalty := protected.Group("/loyalty")
		{
			loyalty.GET("/balance", loyaltyCtrl.GetBalance)
			loyalty.GET("/history", loyaltyCtrl.GetHistory)
			loyalty.POST("/redeem", loyaltyCtrl.RedeemPoints)
		}

		// Cart
		cart := protected.Group("/cart")
		{
			cart.POST("/", cartCtrl.CreateCart)
			cart.POST("/items", cartCtrl.AddItem)
			cart.DELETE("/items/:id", cartCtrl.RemoveItem)
			cart.GET("/:id", cartCtrl.GetCart)
			cart.POST("/checkout", cartCtrl.Checkout)
			cart.GET("/receipt/:transactionId", cartCtrl.GenerateReceipt)
		}

		// Bookings
		bookings := protected.Group("/bookings")
		{
			bookings.POST("", bookingCtrl.CreateBooking)
			bookings.GET("", bookingCtrl.GetBookings)
			bookings.GET("/:id", bookingCtrl.GetBooking)
			bookings.PATCH("/:id/status", bookingCtrl.UpdateBookingStatus)
			bookings.POST("/:id/cancel", bookingCtrl.CancelBooking)
			bookings.GET("/availability", bookingCtrl.CheckAvailability)
		}

		// Payment Gateway
		payment := protected.Group("/payments")
		{
			payment.POST("/booking-deposit", paymentGatewayCtrl.CreateDepositPayment)
			payment.GET("/check-status",
				middleware.PermissionMiddleware("view_transactions"),
				paymentGatewayCtrl.CheckPaymentStatus,
			)
			payment.POST("/:id/refund",
				middleware.PermissionMiddleware("manage_transactions"),
				paymentGatewayCtrl.ProcessRefund,
			)
		}

		// Queue
		queue := protected.Group("/queue")
		{
			queue.POST("/join", queueCtrl.JoinQueue)
			queue.GET("/:branchId", queueCtrl.GetQueue)
			queue.GET("/status", queueCtrl.GetMyQueueStatus)
			queue.POST("/:branchId/dequeue", middleware.OwnerOrManagerOnly(), queueCtrl.DequeueNext)
			queue.POST("/:id/complete", middleware.OwnerOrManagerOnly(), queueCtrl.CompleteQueue)
			queue.DELETE("/:id", queueCtrl.LeaveQueue)
		}

		// Webhooks (public but authenticated via signature)
		r.POST("/api/webhooks/midtrans", paymentGatewayCtrl.HandleWebhook)

		products := protected.Group("/products")
		{
			// READ (no perm khusus, asumsi semua staff bisa lihat)
			products.GET("", productCtrl.List)    // GET /api/v1/products
			products.GET("/:id", productCtrl.Get) // GET /api/v1/products/1

			// WRITE (perm manage_inventory atau manage_transactions)
			products.POST("",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Create,
			)

			products.PATCH("/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Update,
			)

			products.DELETE("/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Delete,
			)
		}

		// Users list (contoh sederhana)
		// Users list secured
		protected.GET("/users", userCtrl.List)
		// Placeholder untuk fitur lain

		// Role management (semua user bisa lihat, Owner/Manager bisa CRUD)
		protected.GET("/roles", roleCtrl.List)
		protected.GET("/roles/:id", roleCtrl.GetByID)
		protected.POST("/roles",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa buat role
			roleCtrl.CreateRole,
		)
		protected.PATCH("/roles/:id",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa update role
			roleCtrl.UpdateRole,
		)
		protected.DELETE("/roles/:id",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa hapus role
			roleCtrl.DeleteRole,
		)

		// Transactions
		transactions := protected.Group("/transactions")
		{
			transactions.POST("",
				middleware.PermissionMiddleware("manage_transactions"),
				transactionCtrl.Create,
			)
			transactions.GET("",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GetList,
			)
			transactions.GET("/:id",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GetByID,
			)
			transactions.GET("/:id/receipt",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GenerateReceipt,
			)
		}

		protected.POST("/payments",
			middleware.PermissionMiddleware("manage_payments"),
			paymentCtrl.Create,
		)
		protected.GET("/reports/sales",
			middleware.PermissionMiddleware("view_reports"),
			reportCtrl.SalesReport,
		)
	}

	// 404 handler
	r.NoRoute(func(c *gin.Context) {
		c.JSON(404, gin.H{"error": "Endpoint not found"})
	})
}
