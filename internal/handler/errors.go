package handler

import (
	"errors"
	"log"
	"net/http"

	"auth-service/internal/domain"

	"github.com/gin-gonic/gin"
)

var errorStatus = map[error]int{
	domain.ErrInvalidPhone:       http.StatusBadRequest,
	domain.ErrPasswordTooLong:    http.StatusBadRequest,
	domain.ErrInvalidOTP:         http.StatusBadRequest,
	domain.ErrOTPExpired:         http.StatusBadRequest,
	domain.ErrInvalidCredentials: http.StatusUnauthorized,
	domain.ErrNotFound:           http.StatusNotFound,
	domain.ErrUserExists:         http.StatusConflict,
	domain.ErrUsernameTaken:      http.StatusConflict,
	domain.ErrTooManyRequests:    http.StatusTooManyRequests,
}

// writeError sends known errors to the client. Anything else is logged and
// answered with a generic 500, so internal details never leak.
func writeError(c *gin.Context, err error) {
	for known, status := range errorStatus {
		if errors.Is(err, known) {
			c.JSON(status, gin.H{"error": known.Error()})
			return
		}
	}

	log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}
