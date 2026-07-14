package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type exportLeadsRequest struct {
	AssignedList   bool   `json:"assigned_list"`
	UnassignedList bool   `json:"unassigned_list"`
	DateFrom       string `json:"date_from"`
	DateTo         string `json:"date_to"`
	FileType       string `json:"file_type" binding:"required,oneof=csv xlsx"`
	ProductID      string `json:"product_id"`
}

type leadExportRow struct {
	LeadID            string
	ProductID         string
	ProductName       string
	Status            string
	Name              string
	Phone             string
	Email             string
	IgTiktok          string
	VendorPhone       string
	CurrentVendorName string
	AssignedAt        string
	City              string
	Information       string
	VoucherCode       string
	UTMSource         string
	UTMMedium         string
	Purchased         string
	TermsAccepted     string
	Remark            string
	CreatedAt         string
	UpdatedAt         string
}

type exportAssignmentInfo struct {
	VendorID   string
	AssignedAt time.Time
}

type ExportHandler struct {
	db *gorm.DB
}

func newExportHandler(db *gorm.DB) *ExportHandler {
	return &ExportHandler{db: db}
}

func (h *ExportHandler) Leads(c *gin.Context) {
	var req exportLeadsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if !req.AssignedList && !req.UnassignedList {
		fail(c, http.StatusBadRequest, "Validation failed", "at least one of assigned_list or unassigned_list must be true")
		return
	}
	if err := ensureProductsExist(h.db, []string{req.ProductID}); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	rows, err := h.buildLeadExportRows(req)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to prepare export", err.Error())
		return
	}

	filename := buildLeadExportFilename(req)
	switch req.FileType {
	case "csv":
		content, err := buildLeadCSV(rows)
		if err != nil {
			fail(c, http.StatusInternalServerError, "Failed to generate CSV export", err.Error())
			return
		}
		h.createExportReadyNotification(c, filename)
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename+".csv"))
		c.Data(http.StatusOK, "text/csv; charset=utf-8", content)
	case "xlsx":
		content, err := buildLeadXLSX(rows)
		if err != nil {
			fail(c, http.StatusInternalServerError, "Failed to generate XLSX export", err.Error())
			return
		}
		h.createExportReadyNotification(c, filename)
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename+".xlsx"))
		c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", content)
	default:
		fail(c, http.StatusBadRequest, "Validation failed", "unsupported file_type")
	}
}

func (h *ExportHandler) buildLeadExportRows(req exportLeadsRequest) ([]leadExportRow, error) {
	q := h.db.Model(&Lead{})

	statuses := make([]string, 0, 2)
	if req.AssignedList {
		statuses = append(statuses, "Assigned")
	}
	if req.UnassignedList {
		statuses = append(statuses, "Unassigned")
	}
	if len(statuses) == 1 {
		q = q.Where("status = ?", statuses[0])
	} else {
		q = q.Where("status IN ?", statuses)
	}

	productID := normalizeOptionalString(req.ProductID)
	if productID != "" {
		q = q.Where("product_id = ?", productID)
	}

	if req.DateFrom != "" {
		parsed, err := parseLeadListDateParam(req.DateFrom)
		if err != nil {
			return nil, fmt.Errorf("date_from must use YYYY-MM-DD format")
		}
		q = q.Where("created_at >= ?", parsed)
	}
	if req.DateTo != "" {
		parsed, err := parseLeadListDateParam(req.DateTo)
		if err != nil {
			return nil, fmt.Errorf("date_to must use YYYY-MM-DD format")
		}
		q = q.Where("created_at < ?", parsed.AddDate(0, 0, 1))
	}

	var leads []Lead
	if err := q.Order("created_at DESC").Find(&leads).Error; err != nil {
		return nil, err
	}

	productMap, err := h.getProductNameMap(leads)
	if err != nil {
		return nil, err
	}
	assignmentMap, err := h.getLatestAssignmentMap(leads)
	if err != nil {
		return nil, err
	}
	vendorNameMap, err := h.getVendorNameMap(assignmentMap)
	if err != nil {
		return nil, err
	}

	rows := make([]leadExportRow, 0, len(leads))
	for _, lead := range leads {
		assignment := assignmentMap[lead.LeadID]
		assignedAt := ""
		currentVendorName := ""
		if !assignment.AssignedAt.IsZero() {
			assignedAt = assignment.AssignedAt.Format(time.RFC3339)
		}
		if assignment.VendorID != "" {
			currentVendorName = vendorNameMap[assignment.VendorID]
		}

		rows = append(rows, leadExportRow{
			LeadID:            lead.LeadID,
			ProductID:         lead.ProductID,
			ProductName:       productMap[lead.ProductID],
			Status:            lead.Status,
			Name:              lead.Name,
			Phone:             lead.Phone,
			Email:             lead.Email,
			IgTiktok:          lead.IgTiktok,
			VendorPhone:       lead.VendorPhone,
			CurrentVendorName: currentVendorName,
			AssignedAt:        assignedAt,
			City:              lead.City,
			Information:       lead.Information,
			VoucherCode:       lead.VoucherCode,
			UTMSource:         lead.UTMSource,
			UTMMedium:         lead.UTMMedium,
			Purchased:         lead.Purchased,
			TermsAccepted:     lead.TermsAccepted,
			Remark:            lead.Remark,
			CreatedAt:         lead.CreatedAt.Format(time.RFC3339),
			UpdatedAt:         lead.UpdatedAt.Format(time.RFC3339),
		})
	}

	return rows, nil
}

func (h *ExportHandler) getProductNameMap(leads []Lead) (map[string]string, error) {
	productIDs := make([]string, 0, len(leads))
	for _, lead := range leads {
		productIDs = append(productIDs, lead.ProductID)
	}
	productIDs = normalizeStringList(productIDs)
	result := map[string]string{}
	if len(productIDs) == 0 {
		return result, nil
	}

	var products []Product
	if err := h.db.Where("id IN ?", productIDs).Find(&products).Error; err != nil {
		return nil, err
	}
	for _, product := range products {
		result[product.ID] = product.Name
	}
	return result, nil
}

func (h *ExportHandler) getLatestAssignmentMap(leads []Lead) (map[string]exportAssignmentInfo, error) {
	leadIDs := make([]string, 0, len(leads))
	for _, lead := range leads {
		leadIDs = append(leadIDs, lead.LeadID)
	}
	leadIDs = normalizeStringList(leadIDs)

	result := map[string]exportAssignmentInfo{}
	if len(leadIDs) == 0 {
		return result, nil
	}

	var assignments []LeadTrx
	if err := h.db.Where("lead_id IN ?", leadIDs).Order("assigned_timestamp DESC").Find(&assignments).Error; err != nil {
		return nil, err
	}

	for _, assignment := range assignments {
		if _, exists := result[assignment.LeadID]; exists {
			continue
		}
		result[assignment.LeadID] = exportAssignmentInfo{
			VendorID:   assignment.VendorID,
			AssignedAt: assignment.AssignedTimestamp,
		}
	}
	return result, nil
}

func (h *ExportHandler) getVendorNameMap(assignmentMap map[string]exportAssignmentInfo) (map[string]string, error) {
	vendorIDs := make([]string, 0, len(assignmentMap))
	for _, assignment := range assignmentMap {
		if assignment.VendorID != "" {
			vendorIDs = append(vendorIDs, assignment.VendorID)
		}
	}
	vendorIDs = normalizeStringList(vendorIDs)

	result := map[string]string{}
	if len(vendorIDs) == 0 {
		return result, nil
	}

	var vendors []Vendor
	if err := h.db.Where("id IN ?", vendorIDs).Find(&vendors).Error; err != nil {
		return nil, err
	}
	for _, vendor := range vendors {
		result[vendor.ID] = vendor.Name
	}
	return result, nil
}

func (h *ExportHandler) createExportReadyNotification(c *gin.Context, filename string) {
	userID := currentUserID(c)
	if strings.TrimSpace(userID) == "" {
		return
	}
	notification := Notification{
		UserID:  &userID,
		Type:    "Export Ready",
		Title:   "Export ready",
		Message: "Your export " + filename + " is ready for download.",
		Read:    false,
	}
	_ = h.db.Create(&notification).Error
}

func buildLeadExportFilename(req exportLeadsRequest) string {
	parts := []string{"wellous-leads"}
	if productID := normalizeOptionalString(req.ProductID); productID != "" {
		parts = append(parts, productID)
	}
	switch {
	case req.AssignedList && !req.UnassignedList:
		parts = append(parts, "assigned")
	case !req.AssignedList && req.UnassignedList:
		parts = append(parts, "unassigned")
	default:
		parts = append(parts, "all-status")
	}
	parts = append(parts, time.Now().Format("20060102-150405"))
	return strings.Join(parts, "-")
}

func leadExportHeaders() []string {
	return []string{
		"lead_id",
		"product_id",
		"product_name",
		"status",
		"name",
		"phone",
		"email",
		"ig_tiktok",
		"vendor_phone",
		"current_vendor_name",
		"assigned_at",
		"city",
		"information",
		"voucher_code",
		"utm_source",
		"utm_medium",
		"purchased",
		"terms_accepted",
		"remark",
		"created_at",
		"updated_at",
	}
}

func (r leadExportRow) values() []string {
	return []string{
		r.LeadID,
		r.ProductID,
		r.ProductName,
		r.Status,
		r.Name,
		r.Phone,
		r.Email,
		r.IgTiktok,
		r.VendorPhone,
		r.CurrentVendorName,
		r.AssignedAt,
		r.City,
		r.Information,
		r.VoucherCode,
		r.UTMSource,
		r.UTMMedium,
		r.Purchased,
		r.TermsAccepted,
		r.Remark,
		r.CreatedAt,
		r.UpdatedAt,
	}
}

func buildLeadCSV(rows []leadExportRow) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write(leadExportHeaders()); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := writer.Write(row.values()); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildLeadXLSX(rows []leadExportRow) ([]byte, error) {
	var buf bytes.Buffer
	zipWriter := zip.NewWriter(&buf)

	files := map[string]string{
		"[Content_Types].xml":        xlsxContentTypesXML(),
		"_rels/.rels":                xlsxRelsXML(),
		"xl/workbook.xml":            xlsxWorkbookXML(),
		"xl/_rels/workbook.xml.rels": xlsxWorkbookRelsXML(),
		"xl/styles.xml":              xlsxStylesXML(),
		"xl/worksheets/sheet1.xml":   xlsxWorksheetXML(rows),
		"docProps/app.xml":           xlsxAppPropsXML(),
		"docProps/core.xml":          xlsxCorePropsXML(),
	}

	for name, content := range files {
		fw, err := zipWriter.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			return nil, err
		}
	}

	if err := zipWriter.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func xlsxContentTypesXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
  <Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
  <Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
</Types>`
}

func xlsxRelsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>`
}

func xlsxWorkbookXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Lead Export" sheetId="1" r:id="rId1"/>
  </sheets>
</workbook>`
}

func xlsxWorkbookRelsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`
}

func xlsxStylesXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="1">
    <font><sz val="11"/><name val="Calibri"/></font>
  </fonts>
  <fills count="1">
    <fill><patternFill patternType="none"/></fill>
  </fills>
  <borders count="1">
    <border><left/><right/><top/><bottom/><diagonal/></border>
  </borders>
  <cellStyleXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
  </cellStyleXfs>
  <cellXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
  </cellXfs>
</styleSheet>`
}

func xlsxAppPropsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes">
  <Application>Wellous API</Application>
</Properties>`
}

func xlsxCorePropsXML() string {
	now := time.Now().UTC().Format(time.RFC3339)
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <dc:creator>Wellous API</dc:creator>
  <cp:lastModifiedBy>Wellous API</cp:lastModifiedBy>
  <dcterms:created xsi:type="dcterms:W3CDTF">` + now + `</dcterms:created>
  <dcterms:modified xsi:type="dcterms:W3CDTF">` + now + `</dcterms:modified>
</cp:coreProperties>`
}

func xlsxWorksheetXML(rows []leadExportRow) string {
	type cell struct {
		Ref   string
		Value string
	}

	buildCell := func(c cell) string {
		return `<c r="` + c.Ref + `" t="inlineStr"><is><t xml:space="preserve">` + escapeXMLText(c.Value) + `</t></is></c>`
	}

	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	out.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	headers := leadExportHeaders()
	out.WriteString(`<row r="1">`)
	for colIdx, header := range headers {
		out.WriteString(buildCell(cell{Ref: excelCellRef(colIdx, 1), Value: header}))
	}
	out.WriteString(`</row>`)

	for rowIdx, row := range rows {
		values := row.values()
		out.WriteString(`<row r="` + strconv.Itoa(rowIdx+2) + `">`)
		for colIdx, value := range values {
			out.WriteString(buildCell(cell{Ref: excelCellRef(colIdx, rowIdx+2), Value: value}))
		}
		out.WriteString(`</row>`)
	}

	out.WriteString(`</sheetData></worksheet>`)
	return out.String()
}

func excelCellRef(colIdx, row int) string {
	return excelColumnName(colIdx) + strconv.Itoa(row)
}

func excelColumnName(colIdx int) string {
	colIdx++
	var out []byte
	for colIdx > 0 {
		colIdx--
		out = append([]byte{byte('A' + (colIdx % 26))}, out...)
		colIdx /= 26
	}
	return string(out)
}

func escapeXMLText(value string) string {
	escaped, _ := xml.Marshal(struct {
		XMLName xml.Name `xml:"t"`
		Value   string   `xml:",chardata"`
	}{Value: value})
	s := string(escaped)
	s = strings.TrimPrefix(s, "<t>")
	s = strings.TrimSuffix(s, "</t>")
	s = strings.TrimPrefix(s, `<t xml:space="preserve">`)
	s = strings.TrimSuffix(s, `</t>`)
	return s
}
