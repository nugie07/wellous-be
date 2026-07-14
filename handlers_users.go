package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type UsersHandler struct {
	db *gorm.DB
}

func newUsersHandler(db *gorm.DB) *UsersHandler {
	return &UsersHandler{db: db}
}

func (h *UsersHandler) List(c *gin.Context) {
	search := strings.TrimSpace(c.Query("search"))
	page := 1
	perPage := 10
	// TODO: parse page, per_page from query

	var users []User
	q := h.db.Model(&User{})
	if search != "" {
		q = q.Where("name ILIKE ? OR email ILIKE ?", "%"+search+"%", "%"+search+"%")
	}
	var total int64
	q.Count(&total)
	q.Offset((page - 1) * perPage).Limit(perPage).Find(&users)

	list := make([]gin.H, 0, len(users))
	for _, u := range users {
		list = append(list, gin.H{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role, "created_at": u.CreatedAt})
	}
	success(c, gin.H{
		"data": list,
		"meta": gin.H{"current_page": page, "per_page": perPage, "total": total},
	})
}

func (h *UsersHandler) Create(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	var body struct {
		Name     string `json:"name" binding:"required"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=8"`
		Role     string `json:"role" binding:"required,oneof=Admin Staff"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var exist User
	if h.db.Where("email = ?", body.Email).First(&exist).Error == nil {
		fail(c, http.StatusUnprocessableEntity, "Email already exists", nil)
		return
	}
	hash, err := hashPassword(body.Password)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to hash password", nil)
		return
	}
	user := User{
		Name:         body.Name,
		Email:        body.Email,
		PasswordHash: hash,
		Role:         body.Role,
	}
	if err := h.db.Create(&user).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create user", err.Error())
		return
	}

	subject := "Informasi Kredensial Akun - Wellous"
	bodyPlain := "Halo " + body.Name + ",\n\n" +
		"Akun Anda telah berhasil dibuat. Silakan login menggunakan detail berikut:\n\n" +
		"Url: https://wellous.techfree.online\n" +
		"Email: " + body.Email + "\n" +
		"Password: " + body.Password + "\n\n" +
		"PENTING: Jangan berikan password ini kepada orang lain demi keamanan akun Anda.\n\n" +
		"— Wellous"

	// Sending onboarding email
	if err := SendEmailGmail(h.db, body.Email, subject, bodyPlain); err != nil {
		created(c, gin.H{
			"id":         user.ID,
			"name":       user.Name,
			"email":      user.Email,
			"role":       user.Role,
			"created_at": user.CreatedAt,
			"message":    "User created, but onboarding email could not be sent (check Gmail settings).",
		})
		return
	}

	created(c, gin.H{"id": user.ID, "name": user.Name, "email": user.Email, "role": user.Role, "created_at": user.CreatedAt})
}

func (h *UsersHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var user User
	if err := h.db.First(&user, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "User not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	success(c, gin.H{"id": user.ID, "name": user.Name, "email": user.Email, "role": user.Role, "created_at": user.CreatedAt})
}

func (h *UsersHandler) Update(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	id := c.Param("id")
	var user User
	if err := h.db.First(&user, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "User not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email" binding:"omitempty,email"`
		Role  string `json:"role" binding:"omitempty,oneof=Admin Staff"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if body.Name != "" {
		user.Name = body.Name
	}
	if body.Email != "" {
		user.Email = body.Email
	}
	if body.Role != "" {
		user.Role = body.Role
	}
	if err := h.db.Save(&user).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update", err.Error())
		return
	}
	success(c, gin.H{"id": user.ID, "name": user.Name, "email": user.Email, "role": user.Role, "created_at": user.CreatedAt})
}

func (h *UsersHandler) Delete(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	id := c.Param("id")
	if err := h.db.Where("id = ?", id).Delete(&User{}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to delete", err.Error())
		return
	}
	noContent(c)
}
