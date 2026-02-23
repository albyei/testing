package controllers

import (
    "net/http"
    "trimly/internal/dto"
    "trimly/internal/middleware"
    "trimly/internal/services"
    "github.com/gin-gonic/gin"
	"trimly/internal/common"
	"trimly/internal/utils"
    "context"

    "strconv"
    "log"

)

type TransactionController struct {
    TransactionService *services.TransactionService   // ← FIELD INI WAJIB ADA
}
func NewTransactionController(transactionService *services.TransactionService) *TransactionController {
    return &TransactionController{TransactionService: transactionService}
}

func (ctrl *TransactionController) Create(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

    branchIDStr := c.Query("branch_id")
    if branchIDStr == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id diperlukan sebagai query parameter"})
        return
    }

    branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id tidak valid (harus angka)"})
        return
    }

    var req dto.CreateTransactionRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        log.Printf("[Transaction Create] BINDING ERROR: %v", err) // tambah log untuk debug
        utils.RespondValidationError(c, err)
        return
    }
    ctx := context.WithValue(
    context.Background(),
    common.ClaimsContextKey,
    claims,
)


    // Panggil service dengan branchID
    transaction, err := ctrl.TransactionService.CreateTransaction(
        ctx,
        claims.TenantID,
        uint(branchID),
        req,
        claims.UserID,         
    )
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    c.JSON(http.StatusCreated, gin.H{
        "message": "Transaksi berhasil dibuat",
        "data":    transaction,
    })
}