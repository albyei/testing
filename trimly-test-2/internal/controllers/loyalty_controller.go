package controllers

import (
    "net/http"
    "strconv"

    "trimly/internal/common"
    "trimly/internal/dto"
    "trimly/internal/middleware"
    "trimly/internal/services"
    "trimly/internal/utils"

    "github.com/gin-gonic/gin"
)

type LoyaltyController struct {
    loyaltyService *services.LoyaltyService
}

func NewLoyaltyController(loyaltyService *services.LoyaltyService) *LoyaltyController {
    return &LoyaltyController{
        loyaltyService: loyaltyService,
    }
}

// GetBalance returns loyalty points balance for a customer
func (ctrl *LoyaltyController) GetBalance(c *gin.Context) {
    db := middleware.GetDB(c)

    customerIDStr := c.Query("customer_id")
    if customerIDStr == "" {
        utils.RespondError(c, http.StatusBadRequest, "customer_id parameter is required")
        return
    }

    customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
    if err != nil {
        utils.RespondError(c, http.StatusBadRequest, "Invalid customer_id")
        return
    }

    balance, err := ctrl.loyaltyService.
        WithDB(db).
        GetBalance(uint(customerID))

    if err != nil {
        if err.Error() == "customer not found" {
            utils.RespondError(c, http.StatusNotFound, "Customer not found")
            return
        }
        utils.RespondError(c, http.StatusInternalServerError, "Failed to get loyalty balance")
        return
    }

    c.JSON(http.StatusOK, balance)
}

// GetHistory returns loyalty points transaction history for a customer
func (ctrl *LoyaltyController) GetHistory(c *gin.Context) {
    db := middleware.GetDB(c)

    customerIDStr := c.Query("customer_id")
    if customerIDStr == "" {
        utils.RespondError(c, http.StatusBadRequest, "customer_id parameter is required")
        return
    }

    customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
    if err != nil {
        utils.RespondError(c, http.StatusBadRequest, "Invalid customer_id")
        return
    }

    pageStr := c.DefaultQuery("page", "1")
    limitStr := c.DefaultQuery("limit", "10")

    page, err := strconv.Atoi(pageStr)
    if err != nil {
        utils.RespondError(c, http.StatusBadRequest, "Invalid page parameter")
        return
    }

    limit, err := strconv.Atoi(limitStr)
    if err != nil {
        utils.RespondError(c, http.StatusBadRequest, "Invalid limit parameter")
        return
    }

    transactions, total, err := ctrl.loyaltyService.
        WithDB(db).
        GetHistory(uint(customerID), page, limit)

    if err != nil {
        utils.RespondError(c, http.StatusInternalServerError, "Failed to get loyalty history")
        return
    }

    c.JSON(http.StatusOK, gin.H{
        "data":  transactions,
        "total": total,
        "page":  page,
        "limit": limit,
    })
}

// RedeemPoints redeems loyalty points for a customer
func (ctrl *LoyaltyController) RedeemPoints(c *gin.Context) {
    db := middleware.GetDB(c)
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

    var req dto.RedeemPointsRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        utils.RespondError(c, http.StatusBadRequest, "Invalid request body")
        return
    }

    err := ctrl.loyaltyService.
        WithDB(db).
        RedeemPoints(req.CustomerID, req.Points, claims.UserID, "REDEEM", "Points redeemed")

    if err != nil {
        if err.Error() == "customer not found" {
            utils.RespondError(c, http.StatusNotFound, "Customer not found")
            return
        }
        if err.Error() == "insufficient loyalty points balance" {
            utils.RespondError(c, http.StatusBadRequest, "Insufficient loyalty points balance")
            return
        }
        utils.RespondError(c, http.StatusInternalServerError, "Failed to redeem points")
        return
    }

    c.JSON(http.StatusOK, gin.H{"message": "Points redeemed successfully"})
}
