package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func corsMiddleware() gin.HandlerFunc {
	allowedOrigins := map[string]struct{}{
		"https://leads.wellousindonesia.com":   {},
		"https://wellous.techfree.online":      {},
		"https://wellous.lalapan.online":       {},
		"http://wellous.lalapan.online":        {},
		"http://wellous.nuradigital.test":      {},
		"https://wellous.nuradigital.test":     {},
		"http://wellous-dev.nuradigital.test":  {},
		"https://wellous-dev.nuradigital.test": {},
		"http://localhost:5173":                {},
		"http://localhost:5174":                {},
		"http://127.0.0.1:5173":                {},
		"http://127.0.0.1:5174":                {},
	}

	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if _, ok := allowedOrigins[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Requested-With, Accept")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Max-Age", "86400")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func authMiddleware(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			fail(c, 401, "Unauthorized", gin.H{"authorization": "Bearer token is required"})
			c.Abort()
			return
		}
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
			fail(c, 401, "Unauthorized", gin.H{"authorization": "Bearer token is required"})
			c.Abort()
			return
		}
		token := strings.TrimSpace(parts[1])
		claims, err := parseAccessToken(cfg.JWTSecret, token)
		if err != nil {
			fail(c, 401, "Unauthorized", gin.H{"token": err.Error()})
			c.Abort()
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("user_email", claims.Email)
		c.Set("user_role", claims.Role)
		c.Next()
	}
}

func currentUserID(c *gin.Context) string {
	v, _ := c.Get("user_id")
	s, _ := v.(string)
	return s
}

func currentUserRole(c *gin.Context) string {
	v, _ := c.Get("user_role")
	s, _ := v.(string)
	return s
}

func requireAdmin(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, 403, "Forbidden", gin.H{"role": "Admin required"})
		c.Abort()
		return
	}
	c.Next()
}
