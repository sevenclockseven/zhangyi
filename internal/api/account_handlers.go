package api

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sevenclockseven/zhangyi/internal/models"
	"github.com/sevenclockseven/zhangyi/internal/services"
	"gorm.io/gorm"
)

func listAccounts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID := c.Param("id")
		var accounts []models.Account
		query := db.Where("book_id = ?", bookID)

		// Optional filters
		if level := c.Query("level"); level != "" {
			query = query.Where("level = ?", level)
		}
		if active := c.Query("active"); active != "" {
			query = query.Where("is_active = ?", active == "true")
		}

		query.Order("code").Find(&accounts)

		// Load all aux items for this book, grouped by type
		var auxItems []models.AuxItem
		db.Where("book_id = ? AND is_active = ?", bookID, true).Find(&auxItems)
		auxByType := make(map[string][]models.AuxItem)
		for _, item := range auxItems {
			auxByType[item.Type] = append(auxByType[item.Type], item)
		}

		// Build response with aux_options
		type AccountResp struct {
			models.Account
			AuxOptions map[string][]models.AuxItem `json:"aux_options"`
		}
		var resp []AccountResp
		for _, acct := range accounts {
			opts := map[string][]models.AuxItem{}
			if acct.AuxTypes != "" {
				for _, t := range strings.Split(acct.AuxTypes, ",") {
					t = strings.TrimSpace(t)
					if t != "" {
						opts[t] = auxByType[t]
					}
				}
			}
			resp = append(resp, AccountResp{Account: acct, AuxOptions: opts})
		}

		c.JSON(http.StatusOK, gin.H{"data": resp})
	}
}

func getAccountTree(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID := c.Param("id")
		var accounts []models.Account
		db.Where("book_id = ?", bookID).Order("code").Find(&accounts)

		// Build tree
		tree := buildAccountTree(accounts, "")
		c.JSON(http.StatusOK, gin.H{"data": tree})
	}
}

func createAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID := c.Param("id")
		var account models.Account
		if err := c.ShouldBindJSON(&account); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		bid, _ := strconv.ParseUint(bookID, 10, 64)
		account.BookID = uint(bid)
		account.IsSystem = false

		account.Code = strings.TrimSpace(account.Code)
		if account.Code == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "科目编码不能为空"})
			return
		}

		var dupCount int64
		db.Model(&models.Account{}).
			Where("book_id = ? AND code = ?", account.BookID, account.Code).
			Count(&dupCount)
		if dupCount > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "科目编码已存在"})
			return
		}

		// Auto detect level and parent
		if account.Level == 0 {
			account.Level = len(strings.Split(account.Code, "."))
		}
		if account.ParentCode == "" && account.Level > 1 {
			parts := strings.Split(account.Code, ".")
			account.ParentCode = strings.Join(parts[:len(parts)-1], ".")
		}

		if err := db.Create(&account).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// Update parent's is_leaf to false
		if account.ParentCode != "" {
			db.Model(&models.Account{}).
				Where("book_id = ? AND code = ?", account.BookID, account.ParentCode).
				Update("is_leaf", false)
		}

		c.JSON(http.StatusCreated, gin.H{"data": account})
	}
}

func updateAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		acid := c.Param("acid")
		var account models.Account
		if err := db.First(&account, acid).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "科目不存在"})
			return
		}

		var req struct {
			Name     string `json:"name"`
			IsActive *bool  `json:"is_active"`
			AuxTypes string `json:"aux_types"`
			Memo     string `json:"memo"`
		}

		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		updates := map[string]interface{}{}
		if req.Name != "" {
			updates["name"] = req.Name
		}
		if req.IsActive != nil {
			updates["is_active"] = *req.IsActive
		}
		if req.AuxTypes != "" {
			updates["aux_types"] = req.AuxTypes
		}
		if req.Memo != "" {
			updates["memo"] = req.Memo
		}

		db.Model(&account).Updates(updates)
		c.JSON(http.StatusOK, gin.H{"data": account})
	}
}

func deleteAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		acid := c.Param("acid")
		var account models.Account
		if err := db.First(&account, acid).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "科目不存在"})
			return
		}

		// Check if has voucher references
		var count int64
		db.Model(&models.VoucherItem{}).Where("account_id = ?", account.ID).Count(&count)
		if count > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该科目已有凭证引用，不能删除，可以停用"})
			return
		}

		// Check if has children
		db.Model(&models.Account{}).Where("parent_code = ? AND book_id = ?", account.Code, account.BookID).Count(&count)
		if count > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该科目有下级科目，不能删除"})
			return
		}

		db.Delete(&account)

		// Update parent's is_leaf if no more children
		if account.ParentCode != "" {
			db.Model(&models.Account{}).
				Where("book_id = ? AND code = ?", account.BookID, account.ParentCode).
				Update("is_leaf", true)
		}

		c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
	}
}

func syncTemplate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID := c.Param("id")
		var book models.AccountBook
		if err := db.First(&book, bookID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "账套不存在"})
			return
		}

		industries := strings.Split(book.Industry, ",")
		if err := services.SyncTemplateUpdates(db, book.ID, templateDir(), industries, book.TaxpayerType, book.AccountingStandard); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "同步模板失败: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "模板同步成功"})
	}
}

// syncAllTemplates syncs all templates to all books
func syncAllTemplates(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID, _ := strconv.ParseUint(c.Param("id"), 10, 64)

		var book models.AccountBook
		if err := db.First(&book, bookID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "账套不存在"})
			return
		}

		industries := strings.Split(book.Industry, ",")
		if err := services.ApplyTemplateToBook(db, uint(bookID), templateDir(), industries, book.TaxpayerType, book.AccountingStandard); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "同步失败: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "模板同步成功"})
	}
}

// exportAccounts exports all accounts of a book as CSV.
func exportAccounts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID, _ := strconv.ParseUint(c.Param("id"), 10, 64)

		var accounts []models.Account
		if err := db.Where("book_id = ?", bookID).Order("code ASC").Find(&accounts).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		var buf strings.Builder
		buf.WriteString("\xEF\xBB\xBF")
		buf.WriteString("科目编码,科目名称,上级编码,方向,级次,辅助核算,备注,状态\n")
		for _, a := range accounts {
			buf.WriteString(fmt.Sprintf("%s,%s,%s,%s,%d,%s,%s,%s\n",
				quoteCSV(a.Code), quoteCSV(a.Name), quoteCSV(a.ParentCode),
				quoteCSV(a.Direction), a.Level, quoteCSV(a.AuxTypes),
				quoteCSV(a.Memo), boolStatus(a.IsActive)))
		}

		filename := fmt.Sprintf("accounts_%d_%s.csv", bookID, time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		c.String(http.StatusOK, buf.String())
	}
}

func accountHeaderKey(h string) string {
	h = strings.TrimSpace(strings.TrimPrefix(h, "\xEF\xBB\xBF"))
	h = strings.ToLower(h)
	switch h {
	case "code", "科目编码", "科目代码", "编码":
		return "code"
	case "name", "科目名称", "名称":
		return "name"
	case "parent_code", "parentcode", "上级编码", "上级科目编码", "上级科目":
		return "parent_code"
	case "direction", "方向", "余额方向":
		return "direction"
	case "level", "级次", "级别", "层级":
		return "level"
	case "aux_types", "aux", "辅助核算", "辅助核算类型":
		return "aux_types"
	case "memo", "备注", "说明":
		return "memo"
	case "status", "状态", "是否启用":
		return "status"
	}
	return ""
}

func normalizeAccountDirection(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "借", "借方", "debit", "dr", "d":
		return "借"
	case "贷", "贷方", "credit", "cr", "c":
		return "贷"
	}
	return ""
}

func normalizeAccountAux(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("，", ",", "、", ",", "；", ",", ";", ",", " ", ",").Replace(s)
	labels := map[string]string{
		"customer": "customer", "客户": "customer",
		"supplier": "supplier", "供应商": "supplier",
		"department": "department", "部门": "department",
		"project": "project", "项目": "project", "楼盘": "project",
		"employee": "employee", "员工": "employee", "经纪人": "employee",
		"warehouse": "warehouse", "仓库": "warehouse",
		"store": "store", "门店": "store",
		"bank_account": "bank_account", "银行": "bank_account", "银行账户": "bank_account",
		"cash_flow": "cash_flow", "现金流量": "cash_flow",
		"fixed_asset": "fixed_asset", "固定资产": "fixed_asset",
		"vat_detail": "vat_detail", "增值税": "vat_detail",
		"cost_object": "cost_object", "成本对象": "cost_object",
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(s, ",") {
		key := strings.ToLower(strings.TrimSpace(part))
		if key == "" {
			continue
		}
		if v, ok := labels[key]; ok && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return strings.Join(out, ",")
}

func accountStatusActive(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "停用", "否", "0", "false", "disabled", "inactive":
		return false
	}
	return true
}

// importAccounts imports accounts from CSV. Existing codes are skipped and reported, never aborting the batch.
func importAccounts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		bookID, _ := strconv.ParseUint(c.Param("id"), 10, 64)

		file, _, err := c.Request.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传文件"})
			return
		}
		defer file.Close()

		content, err := io.ReadAll(file)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败"})
			return
		}
		text := strings.TrimPrefix(string(content), "\xEF\xBB\xBF")
		if strings.TrimSpace(text) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容为空"})
			return
		}

		reader := csv.NewReader(strings.NewReader(text))
		reader.FieldsPerRecord = -1
		reader.TrimLeadingSpace = true
		records, err := reader.ReadAll()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "CSV解析失败: " + err.Error()})
			return
		}
		if len(records) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容为空"})
			return
		}

		defaultHeader := []string{"code", "name", "parent_code", "direction", "level", "aux_types", "memo", "status"}
		header := defaultHeader
		start := 0
		first := records[0]
		mapped := make([]string, len(first))
		hasHeader := false
		for i, h := range first {
			mapped[i] = accountHeaderKey(h)
			if mapped[i] == "code" || mapped[i] == "name" {
				hasHeader = true
			}
		}
		if hasHeader {
			header = mapped
			start = 1
		}

		var existingAccounts []models.Account
		db.Where("book_id = ?", bookID).Find(&existingAccounts)
		existing := make(map[string]bool, len(existingAccounts))
		for _, a := range existingAccounts {
			existing[a.Code] = true
		}

		created, skipped, failed, total := 0, 0, 0, 0
		skippedCodes := make([]string, 0)
		errors := make([]string, 0)
		parentCodes := make(map[string]bool)

		for rowIdx, record := range records[start:] {
			lineNo := rowIdx + start + 1
			values := make(map[string]string)
			for i, h := range header {
				if h == "" || i >= len(record) {
					continue
				}
				values[h] = strings.TrimSpace(record[i])
			}
			code := strings.TrimSpace(values["code"])
			name := strings.TrimSpace(values["name"])
			if code == "" && name == "" {
				continue
			}
			total++
			if code == "" || name == "" {
				failed++
				errors = append(errors, fmt.Sprintf("第%d行: 科目编码或名称不能为空", lineNo))
				continue
			}
			if existing[code] {
				skipped++
				if len(skippedCodes) < 200 {
					skippedCodes = append(skippedCodes, code)
				}
				continue
			}

			direction := normalizeAccountDirection(values["direction"])
			if direction == "" {
				failed++
				errors = append(errors, fmt.Sprintf("第%d行 %s: 方向无效", lineNo, code))
				continue
			}

			level, _ := strconv.Atoi(values["level"])
			parentCode := strings.TrimSpace(values["parent_code"])
			if parentCode == "" && strings.Contains(code, ".") {
				parentCode = code[:strings.LastIndex(code, ".")]
			}
			if level <= 0 {
				if strings.Contains(code, ".") {
					level = strings.Count(code, ".") + 1
				} else if parentCode != "" {
					level = 2
				} else {
					level = 1
				}
			}

			active := accountStatusActive(values["status"])
			account := models.Account{
				BookID:     uint(bookID),
				Code:       code,
				Name:       name,
				ParentCode: parentCode,
				Direction:  direction,
				Level:      level,
				IsLeaf:     true,
				IsSystem:   false,
				IsActive:   true,
				AuxTypes:   normalizeAccountAux(values["aux_types"]),
				Memo:       values["memo"],
			}
			if err := db.Create(&account).Error; err != nil {
				failed++
				errors = append(errors, fmt.Sprintf("第%d行 %s: %s", lineNo, code, err.Error()))
				continue
			}
			if !active {
				db.Model(&account).Update("is_active", false)
			}
			existing[code] = true
			created++
			if parentCode != "" {
				parentCodes[parentCode] = true
			}
		}

		for parentCode := range parentCodes {
			db.Model(&models.Account{}).
				Where("book_id = ? AND code = ?", bookID, parentCode).
				Update("is_leaf", false)
		}

		if len(skippedCodes) > 100 {
			skippedCodes = skippedCodes[:100]
		}
		if len(errors) > 100 {
			errors = errors[:100]
		}

		c.JSON(http.StatusOK, gin.H{
			"message":       fmt.Sprintf("导入完成：新增 %d 条，忽略已存在 %d 条，失败 %d 条", created, skipped, failed),
			"total":         total,
			"created":       created,
			"skipped":       skipped,
			"failed":        failed,
			"skipped_codes": skippedCodes,
			"errors":        errors,
		})
	}
}
