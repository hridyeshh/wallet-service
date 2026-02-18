package handler

import (
	"errors"
	"net/http"

	"wallet-service/internal/repository"

	"github.com/gin-gonic/gin"
)

type WalletHandler struct {
	repo *repository.WalletRepository
}

func NewWalletHandler(repo *repository.WalletRepository) *WalletHandler {
	return &WalletHandler{repo: repo}
}

func (h *WalletHandler) GetBalance(c *gin.Context) {
	walletID := c.Param("walletId")

	balance, err := h.repo.GetBalance(c.Request.Context(), walletID)
	if err != nil {
		if errors.Is(err, repository.ErrWalletNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, balance)
}
