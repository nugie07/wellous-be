package main

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// NextLeadID returns the next lead_id in format WL_DDMMYYNNN (e.g. WL_160326001 for 16 Mar 2026, counter 001).
// Counter resets each day. Safe for concurrent use: two callers may get the same value; caller should retry on unique violation.
func NextLeadID(db *gorm.DB) (string, error) {
	now := time.Now()
	datePart := now.Format("020106") // DDMMYY
	prefix := "WL_" + datePart        // e.g. WL_160326

	var nextNum int
	// lead_id format: WL_ + DDMMYY (9 chars) + NNN; substring from 10 gives the 3-digit counter.
	err := db.Raw(
		"SELECT COALESCE(MAX(CAST(SUBSTRING(lead_id FROM 10) AS INTEGER)), 0) + 1 FROM leads WHERE lead_id LIKE ?",
		prefix+"%",
	).Scan(&nextNum).Error
	if err != nil {
		return "", err
	}
	if nextNum < 1 {
		nextNum = 1
	}
	return prefix + fmt.Sprintf("%03d", nextNum), nil
}
