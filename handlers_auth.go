package main

import (
	"crypto/rand"
	"math/big"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	db  *gorm.DB
	cfg Config
}

func newAuthHandler(db *gorm.DB, cfg Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=8"`
}

type resetPasswordRequest struct {
	UserID string `json:"user_id" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var user User
	if err := h.db.Where("email = ?", req.Email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusUnauthorized, "Invalid credentials", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	if !checkPassword(user.PasswordHash, req.Password) {
		fail(c, http.StatusUnauthorized, "Invalid credentials", nil)
		return
	}
	accessToken, err := buildAccessToken(h.cfg.JWTSecret, user, h.cfg.JWTExpiryMinutes)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to generate token", nil)
		return
	}
	rtID := newUUID()
	secret := newUUID() + newUUID()
	hash, _ := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	rt := RefreshToken{
		ID:        rtID,
		UserID:    user.ID,
		TokenHash: string(hash),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	}
	if err := h.db.Create(&rt).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create refresh token", nil)
		return
	}
	refreshToken := rtID + "." + secret
	userResp := gin.H{"id": user.ID, "name": user.Name, "email": user.Email, "role": user.Role}
	success(c, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"expires_in":    h.cfg.JWTExpiryMinutes * 60,
		"token_type":    "Bearer",
		"user":          userResp,
	})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	// refresh_token format: "id.secret"
	var rtID, secret string
	for i, ch := range req.RefreshToken {
		if ch == '.' {
			rtID = req.RefreshToken[:i]
			secret = req.RefreshToken[i+1:]
			break
		}
	}
	if rtID == "" || secret == "" {
		fail(c, http.StatusUnauthorized, "Invalid refresh token format", nil)
		return
	}
	var rt RefreshToken
	if err := h.db.First(&rt, rtID).Error; err != nil {
		fail(c, http.StatusUnauthorized, "Invalid or expired refresh token", nil)
		return
	}
	if rt.ExpiresAt.Before(time.Now()) {
		fail(c, http.StatusUnauthorized, "Refresh token expired", nil)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(rt.TokenHash), []byte(secret)) != nil {
		fail(c, http.StatusUnauthorized, "Invalid refresh token", nil)
		return
	}
	var user User
	if err := h.db.First(&user, rt.UserID).Error; err != nil {
		fail(c, http.StatusUnauthorized, "User not found", nil)
		return
	}
	accessToken, err := buildAccessToken(h.cfg.JWTSecret, user, h.cfg.JWTExpiryMinutes)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to generate token", nil)
		return
	}
	success(c, gin.H{
		"access_token": accessToken,
		"expires_in":  h.cfg.JWTExpiryMinutes * 60,
		"token_type":  "Bearer",
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	// Optional: body with refresh_token to revoke; here we just return 204
	noContent(c)
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID := currentUserID(c)
	if userID == "" {
		fail(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var user User
	if err := h.db.First(&user, userID).Error; err != nil {
		fail(c, http.StatusNotFound, "User not found", nil)
		return
	}
	if !checkPassword(user.PasswordHash, req.CurrentPassword) {
		fail(c, http.StatusBadRequest, "Current password is incorrect", nil)
		return
	}
	hash, err := hashPassword(req.NewPassword)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to hash password", nil)
		return
	}
	if err := h.db.Model(&user).Update("password_hash", hash).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update password", nil)
		return
	}
	successMessage(c, "Password updated", nil)
}

func (h *AuthHandler) ResetPassword(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	var req resetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var user User
	if err := h.db.First(&user, req.UserID).Error; err != nil {
		fail(c, http.StatusNotFound, "User not found", nil)
		return
	}
	newPass := generateRandomPassword(12)
	hash, err := hashPassword(newPass)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to hash password", nil)
		return
	}
	if err := h.db.Model(&user).Update("password_hash", hash).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update password", nil)
		return
	}
	if err := SendEmailGmail(h.db, user.Email, "Reset password - Wellous", "Halo "+user.Name+",\n\nPassword baru Anda: "+newPass+"\n\nSilakan login dan ganti password setelah masuk.\n\n— Wellous"); err != nil {
		// Password already updated; respond success but mention email may not have been sent
		successMessage(c, "Password has been reset. Email could not be sent (check Gmail settings).", gin.H{"user_id": user.ID})
		return
	}
	successMessage(c, "New password has been sent to the user's email.", gin.H{"user_id": user.ID})
}

func generateRandomPassword(length int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, length)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[n.Int64()]
	}
	return string(b)
}
