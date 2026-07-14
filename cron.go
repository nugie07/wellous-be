package main

import (
	"log"
	"time"

	"gorm.io/gorm"
)

// startAutoAssignCron runs a background goroutine that attempts to assign
// all unassigned leads every 1 minute, using the same round-robin logic
// as the manual "Assign All List" action.
//
// The cron respects the "auto_assign_enabled" setting in the settings table.
// Set it to "true" to enable, anything else to disable.
func startAutoAssignCron(db *gorm.DB, h *LeadsHandler) {
	go func() {
		// Small startup delay so the server is fully ready before first run.
		time.Sleep(10 * time.Second)

		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		log.Println("[cron] auto-assign cron started (interval: 1m)")

		// Run once immediately on start, then on every tick.
		runAutoAssign(db, h)
		for range ticker.C {
			runAutoAssign(db, h)
		}
	}()
}

func runAutoAssign(db *gorm.DB, h *LeadsHandler) {
	// Check the kill-switch setting before doing anything.
	if !isAutoAssignEnabled(db) {
		log.Println("[cron] auto-assign is disabled, skipping")
		return
	}

	// Fetch all unassigned leads ordered by creation date (oldest first).
	var unassignedLeads []Lead
	if err := db.Where("status = ?", "Unassigned").Order("created_at ASC").Find(&unassignedLeads).Error; err != nil {
		log.Printf("[cron] failed to fetch unassigned leads: %v", err)
		return
	}
	if len(unassignedLeads) == 0 {
		log.Println("[cron] no unassigned leads, nothing to do")
		return
	}

	log.Printf("[cron] starting auto-assign: %d unassigned leads", len(unassignedLeads))

	successCount, failCount := 0, 0
	nextVendorIndexByProduct := map[string]int{}
	for _, lead := range unassignedLeads {
		vendors, err := eligibleAssignableVendorsForProduct(db, lead.ProductID)
		if err != nil {
			log.Printf("[cron] failed to fetch vendors for product_id=%s: %v", lead.ProductID, err)
			failCount++
			continue
		}
		if len(vendors) == 0 {
			log.Printf("[cron] no eligible vendors for product_id=%s lead_id=%s", lead.ProductID, lead.LeadID)
			failCount++
			continue
		}

		idx := nextVendorIndexByProduct[lead.ProductID] % len(vendors)
		nextVendorIndexByProduct[lead.ProductID]++
		vendor := vendors[idx]
		if err := h.processAssignment(lead.LeadID, vendor.ID, ""); err != nil {
			log.Printf("[cron] failed to assign lead_id=%s vendor_id=%s: %v", lead.LeadID, vendor.ID, err)
			failCount++
		} else {
			successCount++
		}
	}

	log.Printf("[cron] auto-assign done: success=%d failed=%d", successCount, failCount)
}

func isAutoAssignEnabled(db *gorm.DB) bool {
	var s Settings
	if err := db.Where("key = ?", "auto_assign_enabled").First(&s).Error; err != nil {
		// If the setting doesn't exist yet, default to disabled to avoid
		// unexpected behaviour on first deploy.
		return false
	}
	return s.Value == "true"
}
