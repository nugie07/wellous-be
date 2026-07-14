package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func success(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": data})
}

func successMessage(c *gin.Context, message string, data any) {
	if data == nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "message": message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": message, "data": data})
}

func created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"status": "success", "data": data})
}

func noContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func fail(c *gin.Context, code int, message string, errors any) {
	resp := gin.H{"status": "error", "message": message}
	if errors != nil {
		resp["errors"] = errors
	}
	c.JSON(code, resp)
}
