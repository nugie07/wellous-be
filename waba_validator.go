package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

var waValidatorURL = "http://wa-validator:3000" // using docker compose service name

func CheckWabaNumberExists(phone string) bool {
	digits := phoneDigits(phone)
	if digits == "" {
		return false
	}
	url := fmt.Sprintf("%s/api/validate/%s", waValidatorURL, digits)
	
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return false
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[check-exists-waba] request err phone=%s: %v", digits, err)
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[check-exists-waba] phone=%s status=%d", digits, resp.StatusCode)
		return false
	}

	body, _ := io.ReadAll(resp.Body)
	var out struct {
		NumberExists bool `json:"numberExists"`
	}
	if json.Unmarshal(body, &out) != nil {
		log.Printf("[check-exists-waba] parse err body=%s", string(body))
		return false
	}

	if !out.NumberExists {
		log.Printf("[check-exists-waba] phone=%s numberExists=false → reject", digits)
	}

	return out.NumberExists
}

func ProxyWAValidatorStatus(c *gin.Context) {
	resp, err := http.Get(waValidatorURL + "/api/status")
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if resp.StatusCode != http.StatusOK {
		fail(c, resp.StatusCode, "Failed to get status", data)
		return
	}
	success(c, data)
}

func ProxyWAValidatorQR(c *gin.Context) {
	resp, err := http.Get(waValidatorURL + "/api/qr")
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if resp.StatusCode != http.StatusOK {
		fail(c, resp.StatusCode, "Failed to get QR", data)
		return
	}
	success(c, data)
}

func ProxyWAValidatorLogout(c *gin.Context) {
	resp, err := http.Post(waValidatorURL + "/api/logout", "application/json", nil)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if resp.StatusCode != http.StatusOK {
		fail(c, resp.StatusCode, "Failed to logout", data)
		return
	}
	success(c, data)
}
