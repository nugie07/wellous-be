package main

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DashboardHandler struct {
	db *gorm.DB
}

type dashboardMetric struct {
	Value           float64 `json:"value"`
	TrendPercentage float64 `json:"trend_percentage"`
	TrendDirection  string  `json:"trend_direction"`
}

type productFunnelItem struct {
	Product string `json:"product"`
	Leads   int    `json:"leads"`
	Fill    string `json:"fill"`
}

type leadsAssignedItem struct {
	Key           string `json:"key"`
	Month         string `json:"month"`
	TotalLeads    int    `json:"totalLeads"`
	TotalAssigned int    `json:"totalAssigned"`
}

type mappingRegionItem struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
	Color string `json:"color"`
}

type mappingPointItem struct {
	Label string  `json:"label"`
	Count int     `json:"count"`
	Lat   float64 `json:"lat"`
	Lng   float64 `json:"lng"`
}

type dashboardResponse struct {
	SummaryCards struct {
		TotalLeads         dashboardMetric `json:"total_leads"`
		TotalAssigned      dashboardMetric `json:"total_assigned"`
		UnreachableContact dashboardMetric `json:"unreachable_contact"`
		AssignedRate       dashboardMetric `json:"assigned_rate"`
	} `json:"summary_cards"`
	ProductFunnel           []productFunnelItem `json:"product_funnel"`
	LeadsVsAssigned         []leadsAssignedItem `json:"leads_vs_assigned"`
	CustomerMappingLocation struct {
		Regions []mappingRegionItem `json:"regions"`
		Points  []mappingPointItem  `json:"points"`
	} `json:"customer_mapping_location"`
}

type dashboardDateRange struct {
	Start time.Time
	End   time.Time
}

type cityPoint struct {
	Label string
	Lat   float64
	Lng   float64
}

var dashboardRegionColors = []string{
	"#3f7f8f",
	"#efceb3",
	"#face34",
	"#fee4e7",
	"#f2e4ff",
	"#95b8d1",
	"#8fb996",
	"#d4a373",
}

var cityCoordinateMap = map[string]cityPoint{
	"jakarta":         {Label: "Jakarta", Lat: -6.2088, Lng: 106.8456},
	"jakarta selatan": {Label: "Jakarta Selatan", Lat: -6.2615, Lng: 106.8106},
	"jakarta pusat":   {Label: "Jakarta Pusat", Lat: -6.1865, Lng: 106.8341},
	"jakarta barat":   {Label: "Jakarta Barat", Lat: -6.1674, Lng: 106.7637},
	"jakarta timur":   {Label: "Jakarta Timur", Lat: -6.2250, Lng: 106.9004},
	"jakarta utara":   {Label: "Jakarta Utara", Lat: -6.1381, Lng: 106.8636},
	"bandung":         {Label: "Bandung", Lat: -6.9175, Lng: 107.6191},
	"surabaya":        {Label: "Surabaya", Lat: -7.2575, Lng: 112.7521},
	"medan":           {Label: "Medan", Lat: 3.5952, Lng: 98.6722},
	"yogyakarta":      {Label: "Yogyakarta", Lat: -7.7956, Lng: 110.3695},
	"semarang":        {Label: "Semarang", Lat: -6.9667, Lng: 110.4167},
	"makassar":        {Label: "Makassar", Lat: -5.1477, Lng: 119.4327},
	"palembang":       {Label: "Palembang", Lat: -2.9909, Lng: 104.7566},
	"bali":            {Label: "Bali", Lat: -8.4095, Lng: 115.1889},
	"solo":            {Label: "Solo", Lat: -7.5666, Lng: 110.8167},
	"malang":          {Label: "Malang", Lat: -7.9666, Lng: 112.6326},
	"batam":           {Label: "Batam", Lat: 1.0456, Lng: 104.0305},
}

func newDashboardHandler(db *gorm.DB) *DashboardHandler {
	return &DashboardHandler{db: db}
}

func (h *DashboardHandler) LeadTracker(c *gin.Context) {
	dateRange, err := resolveDashboardDateRange(
		strings.TrimSpace(c.Query("date_from")),
		strings.TrimSpace(c.Query("date_to")),
	)
	if err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	currentLeads, err := h.fetchLeadsInRange(dateRange)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to build dashboard", err.Error())
		return
	}

	previousRange := previousDashboardRange(dateRange)
	previousLeads, err := h.fetchLeadsInRange(previousRange)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to build dashboard", err.Error())
		return
	}

	products, err := h.fetchProducts()
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to build dashboard", err.Error())
		return
	}

	resp := buildDashboardResponse(currentLeads, previousLeads, products, dateRange)
	success(c, resp)
}

func resolveDashboardDateRange(dateFrom, dateTo string) (dashboardDateRange, error) {
	now := time.Now()
	if dateFrom == "" && dateTo == "" {
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		return dashboardDateRange{Start: start, End: end}, nil
	}
	if dateFrom == "" || dateTo == "" {
		return dashboardDateRange{}, errString("date_from and date_to must be provided together")
	}

	start, err := parseLeadListDateParam(dateFrom)
	if err != nil {
		return dashboardDateRange{}, errString("date_from must use YYYY-MM-DD format")
	}
	end, err := parseLeadListDateParam(dateTo)
	if err != nil {
		return dashboardDateRange{}, errString("date_to must use YYYY-MM-DD format")
	}
	if end.Before(start) {
		return dashboardDateRange{}, errString("date_to must be on or after date_from")
	}
	return dashboardDateRange{Start: start, End: end}, nil
}

func previousDashboardRange(current dashboardDateRange) dashboardDateRange {
	days := int(current.End.Sub(current.Start).Hours()/24) + 1
	prevEnd := current.Start.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -(days - 1))
	return dashboardDateRange{Start: prevStart, End: prevEnd}
}

func (h *DashboardHandler) fetchLeadsInRange(r dashboardDateRange) ([]Lead, error) {
	var leads []Lead
	err := h.db.
		Where("created_at >= ?", r.Start).
		Where("created_at < ?", r.End.AddDate(0, 0, 1)).
		Find(&leads).Error
	return leads, err
}

func (h *DashboardHandler) fetchProducts() ([]Product, error) {
	var products []Product
	err := h.db.Order("id ASC").Find(&products).Error
	return products, err
}

func buildDashboardResponse(currentLeads, previousLeads []Lead, products []Product, dateRange dashboardDateRange) dashboardResponse {
	var resp dashboardResponse

	currentTotalLeads := len(currentLeads)
	previousTotalLeads := len(previousLeads)
	currentAssigned := countAssignedLeads(currentLeads)
	previousAssigned := countAssignedLeads(previousLeads)
	currentUnreachable := countUnreachableLeads(currentLeads)
	previousUnreachable := countUnreachableLeads(previousLeads)
	currentAssignedRate := calculateAssignedRate(currentTotalLeads, currentAssigned)
	previousAssignedRate := calculateAssignedRate(previousTotalLeads, previousAssigned)

	resp.SummaryCards.TotalLeads = buildDashboardMetric(float64(currentTotalLeads), float64(previousTotalLeads))
	resp.SummaryCards.TotalAssigned = buildDashboardMetric(float64(currentAssigned), float64(previousAssigned))
	resp.SummaryCards.UnreachableContact = buildDashboardMetric(float64(currentUnreachable), float64(previousUnreachable))
	resp.SummaryCards.AssignedRate = buildDashboardMetric(currentAssignedRate, previousAssignedRate)

	resp.ProductFunnel = buildProductFunnel(currentLeads, products)
	resp.LeadsVsAssigned = buildLeadsVsAssigned(currentLeads, dateRange)
	regions, points := buildCustomerMapping(currentLeads)
	resp.CustomerMappingLocation.Regions = regions
	resp.CustomerMappingLocation.Points = points

	return resp
}

func countAssignedLeads(leads []Lead) int {
	total := 0
	for _, lead := range leads {
		if lead.Status == "Assigned" {
			total++
		}
	}
	return total
}

func countUnreachableLeads(leads []Lead) int {
	total := 0
	for _, lead := range leads {
		if strings.TrimSpace(lead.Remark) != "" {
			total++
		}
	}
	return total
}

func calculateAssignedRate(totalLeads, totalAssigned int) float64 {
	if totalLeads == 0 {
		return 0
	}
	return roundOneDecimal((float64(totalAssigned) / float64(totalLeads)) * 100)
}

func buildDashboardMetric(current, previous float64) dashboardMetric {
	trendPercentage, direction := calculateTrend(current, previous)
	return dashboardMetric{
		Value:           roundOneDecimal(current),
		TrendPercentage: trendPercentage,
		TrendDirection:  direction,
	}
}

func calculateTrend(current, previous float64) (float64, string) {
	switch {
	case previous == 0 && current == 0:
		return 0, "flat"
	case previous == 0 && current > 0:
		return 100, "up"
	}

	diff := current - previous
	percentage := roundOneDecimal((absFloat(diff) / previous) * 100)
	switch {
	case diff > 0:
		return percentage, "up"
	case diff < 0:
		return percentage, "down"
	default:
		return 0, "flat"
	}
}

func buildProductFunnel(leads []Lead, products []Product) []productFunnelItem {
	counts := map[string]int{}
	for _, lead := range leads {
		counts[lead.ProductID]++
	}

	items := make([]productFunnelItem, 0, len(products))
	for _, product := range products {
		items = append(items, productFunnelItem{
			Product: product.Name,
			Leads:   counts[product.ID],
			Fill:    product.ColorHex,
		})
	}
	return items
}

func buildLeadsVsAssigned(leads []Lead, dateRange dashboardDateRange) []leadsAssignedItem {
	type bucket struct {
		totalLeads    int
		totalAssigned int
	}
	buckets := map[string]bucket{}

	cursor := time.Date(dateRange.Start.Year(), dateRange.Start.Month(), 1, 0, 0, 0, 0, dateRange.Start.Location())
	lastMonth := time.Date(dateRange.End.Year(), dateRange.End.Month(), 1, 0, 0, 0, 0, dateRange.End.Location())
	for !cursor.After(lastMonth) {
		key := cursor.Format("2006-01")
		buckets[key] = bucket{}
		cursor = cursor.AddDate(0, 1, 0)
	}

	for _, lead := range leads {
		key := lead.CreatedAt.In(dateRange.Start.Location()).Format("2006-01")
		entry := buckets[key]
		entry.totalLeads++
		if lead.Status == "Assigned" {
			entry.totalAssigned++
		}
		buckets[key] = entry
	}

	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	items := make([]leadsAssignedItem, 0, len(keys))
	for _, key := range keys {
		parsed, _ := time.Parse("2006-01", key)
		entry := buckets[key]
		items = append(items, leadsAssignedItem{
			Key:           key,
			Month:         parsed.Format("Jan"),
			TotalLeads:    entry.totalLeads,
			TotalAssigned: entry.totalAssigned,
		})
	}
	return items
}

func buildCustomerMapping(leads []Lead) ([]mappingRegionItem, []mappingPointItem) {
	counts := map[string]int{}
	labels := map[string]string{}
	for _, lead := range leads {
		key, label := normalizeCityKey(lead.City)
		if key == "" {
			continue
		}
		counts[key]++
		labels[key] = label
	}

	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] == counts[keys[j]] {
			return labels[keys[i]] < labels[keys[j]]
		}
		return counts[keys[i]] > counts[keys[j]]
	})

	regions := make([]mappingRegionItem, 0, len(keys))
	points := make([]mappingPointItem, 0, len(keys))
	for idx, key := range keys {
		color := dashboardRegionColors[idx%len(dashboardRegionColors)]
		regions = append(regions, mappingRegionItem{
			Name:  labels[key],
			Value: counts[key],
			Color: color,
		})

		if point, ok := cityCoordinateMap[key]; ok {
			points = append(points, mappingPointItem{
				Label: point.Label,
				Count: counts[key],
				Lat:   point.Lat,
				Lng:   point.Lng,
			})
		}
	}
	return regions, points
}

func normalizeCityKey(city string) (string, string) {
	city = strings.TrimSpace(city)
	if city == "" {
		return "", ""
	}
	key := strings.ToLower(city)
	key = strings.Join(strings.Fields(key), " ")
	if point, ok := cityCoordinateMap[key]; ok {
		return key, point.Label
	}
	return key, strings.Title(key)
}

func roundOneDecimal(value float64) float64 {
	return float64(int(value*10+0.5)) / 10
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

type stringError string

func (e stringError) Error() string { return string(e) }

func errString(message string) error { return stringError(message) }
