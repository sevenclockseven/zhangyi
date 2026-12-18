package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sevenclockseven/zhangyi/internal/models"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"gorm.io/gorm"
)

// Template directory - can be overridden by env var
func templateDir() string {
	if d := os.Getenv("TEMPLATE_DIR"); d != "" {
		return d
	}
	return "templates"
}

func generateID(db *gorm.DB) uint {
	var maxCode string
	if err := db.Model(&models.AccountBook{}).Select("COALESCE(MAX(code), 'BK000000')").Row().Scan(&maxCode); err != nil {
		maxCode = "BK000000"
	}
	// Extract number from BK000001 format
	num := 0
	if len(maxCode) > 2 {
		fmt.Sscanf(maxCode[2:], "%d", &num)
	}
	return uint(num + 1)
}

func generateVoucherNumber(db *gorm.DB, bookID uint, date string) string {
	// Format: 记-YYYY-MM-001
	parts := strings.Split(date, "-")
	period := parts[0] + "-" + parts[1] // e.g. "2026-06"
	// Also match old format without hyphen: 记-YYYYMM-001
	oldPeriod := parts[0] + parts[1] // e.g. "202606"

	// Get max number from both formats
	var maxNew, maxOld string
	db.Model(&models.Voucher{}).
		Where("book_id = ? AND number LIKE ?", bookID, "记-"+period+"-%").
		Select("COALESCE(MAX(number), '')").
		Row().Scan(&maxNew)
	db.Model(&models.Voucher{}).
		Where("book_id = ? AND number LIKE ?", bookID, "记-"+oldPeriod+"-%").
		Select("COALESCE(MAX(number), '')").
		Row().Scan(&maxOld)

	// Use the higher sequence
	maxSeq := 0
	for _, num := range []string{maxNew, maxOld} {
		if num == "" {
			continue
		}
		// Extract last segment after final hyphen
		idx := strings.LastIndex(num, "-")
		if idx < 0 {
			continue
		}
		seq := 0
		fmt.Sscanf(num[idx+1:], "%d", &seq)
		if seq > maxSeq {
			maxSeq = seq
		}
	}

	return fmt.Sprintf("记-%s-%03d", period, maxSeq+1)
}

// AccountTree represents a tree node
type AccountTree struct {
	models.Account
	Children []AccountTree `json:"children,omitempty"`
}

func buildAccountTree(accounts []models.Account, parentCode string) []AccountTree {
	var result []AccountTree
	for _, a := range accounts {
		if a.ParentCode == parentCode {
			node := AccountTree{
				Account:  a,
				Children: buildAccountTree(accounts, a.Code),
			}
			result = append(result, node)
		}
	}
	return result
}

// updateAccountBalances updates account balances when a voucher is posted
func updateAccountBalances(db *gorm.DB, voucher *models.Voucher) error {
	var items []models.VoucherItem
	db.Where("voucher_id = ?", voucher.ID).Find(&items)

	// Determine period from voucher date
	parts := strings.Split(voucher.Date, "-")
	period := parts[0] + "-" + parts[1]

	for _, item := range items {
		accountID := item.AccountID
		// If account_id is 0, resolve from account_code
		if accountID == 0 && item.AccountCode != "" {
			var acct models.Account
			if err := db.Where("book_id = ? AND code = ?", voucher.BookID, item.AccountCode).First(&acct).Error; err == nil {
				accountID = acct.ID
			}
		}
		if accountID == 0 {
			continue // skip items with unresolvable accounts
		}

		// Find or create balance record
		var balance models.AccountBalance
		result := db.Where("book_id = ? AND account_id = ? AND period = ? AND aux_key = ?",
			voucher.BookID, accountID, period, "").
			First(&balance)

		if result.Error == gorm.ErrRecordNotFound {
			balance = models.AccountBalance{
				BookID:    voucher.BookID,
				AccountID: accountID,
				Period:    period,
				AuxKey:    "",
			}
			db.Create(&balance)
		}

		// Update period amounts
		db.Model(&balance).Updates(map[string]interface{}{
			"period_debit":   gorm.Expr("period_debit + ?", item.Debit),
			"period_credit":  gorm.Expr("period_credit + ?", item.Credit),
			"ytd_debit":      gorm.Expr("ytd_debit + ?", item.Debit),
			"ytd_credit":     gorm.Expr("ytd_credit + ?", item.Credit),
			"closing_debit":  gorm.Expr("closing_debit + ?", item.Debit),
			"closing_credit": gorm.Expr("closing_credit + ?", item.Credit),
		})
	}

	return nil
}

// reverseAccountBalances reverses account balances when a voucher is unposted
func reverseAccountBalances(db *gorm.DB, voucher *models.Voucher) error {
	var items []models.VoucherItem
	db.Where("voucher_id = ?", voucher.ID).Find(&items)

	parts := strings.Split(voucher.Date, "-")
	period := parts[0] + "-" + parts[1]

	for _, item := range items {
		accountID := item.AccountID
		if accountID == 0 && item.AccountCode != "" {
			var acct models.Account
			if err := db.Where("book_id = ? AND code = ?", voucher.BookID, item.AccountCode).First(&acct).Error; err == nil {
				accountID = acct.ID
			}
		}
		if accountID == 0 {
			continue
		}

		var balance models.AccountBalance
		if err := db.Where("book_id = ? AND account_id = ? AND period = ? AND aux_key = ?",
			voucher.BookID, accountID, period, "").
			First(&balance).Error; err != nil {
			continue
		}

		db.Model(&balance).Updates(map[string]interface{}{
			"period_debit":   gorm.Expr("period_debit - ?", item.Debit),
			"period_credit":  gorm.Expr("period_credit - ?", item.Credit),
			"ytd_debit":      gorm.Expr("ytd_debit - ?", item.Debit),
			"ytd_credit":     gorm.Expr("ytd_credit - ?", item.Credit),
			"closing_debit":  gorm.Expr("closing_debit - ?", item.Debit),
			"closing_credit": gorm.Expr("closing_credit - ?", item.Credit),
		})
	}

	return nil
}

func parseExtra(extraStr string) map[string]string {
	result := make(map[string]string)
	if extraStr == "" {
		return result
	}
	json.Unmarshal([]byte(extraStr), &result)
	return result
}

func quoteCSV(s string) string {
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, ",\"\n") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

func boolStatus(b bool) string {
	if b {
		return "启用"
	}
	return "停用"
}

func parseCSVLine(line string) []string {
	var fields []string
	var current strings.Builder
	inQuote := false
	for _, r := range line {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ',' && !inQuote:
			fields = append(fields, strings.TrimSpace(current.String()))
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	fields = append(fields, strings.TrimSpace(current.String()))
	return fields
}

// decodeUploadedText decodes CSV uploads from UTF-8, UTF-8 BOM, UTF-16 LE/BE, or GBK/GB18030.
func decodeUploadedText(content []byte) string {
	if len(content) == 0 {
		return ""
	}
	if bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
		return string(content[3:])
	}
	if bytes.HasPrefix(content, []byte{0xFF, 0xFE}) {
		if out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(content); err == nil {
			return string(out)
		}
	}
	if bytes.HasPrefix(content, []byte{0xFE, 0xFF}) {
		if out, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(content); err == nil {
			return string(out)
		}
	}
	if !utf8.Valid(content) {
		if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(content); err == nil {
			return string(out)
		}
	}
	return string(content)
}

// evalFormula evaluates a report formula like JE('6602', '借') or QM('1002', '借')
func evalFormula(db *gorm.DB, bookID uint, period string, formula string) float64 {
	// Parse formula: FUNC('code', 'direction')
	formula = strings.TrimSpace(formula)

	// Handle simple arithmetic: formula1 - formula2 or formula1 + formula2
	if strings.Contains(formula, " - ") {
		parts := strings.SplitN(formula, " - ", 2)
		return evalFormula(db, bookID, period, parts[0]) - evalFormula(db, bookID, period, parts[1])
	}
	if strings.Contains(formula, " + ") {
		parts := strings.SplitN(formula, " + ", 2)
		return evalFormula(db, bookID, period, parts[0]) + evalFormula(db, bookID, period, parts[1])
	}

	// Parse function call: FUNC('code', 'direction')
	re := regexp.MustCompile(`(\w+)\('([^']+)'\s*,\s*'([^']+)'\)`)
	matches := re.FindStringSubmatch(formula)
	if len(matches) < 4 {
		return 0
	}

	funcName := matches[1]
	code := matches[2]
	direction := matches[3]

	switch funcName {
	case "JE": // 本期发生额（借方=借方合计，贷方=贷方合计）
		var total float64
		subQuery := db.Model(&models.Account{}).Select("id").Where("book_id = ? AND code LIKE ?", bookID, code+"%")
		if direction == "credit" || direction == "贷" {
			db.Model(&models.AccountBalance{}).
				Where("book_id = ? AND period = ? AND account_id IN (?)", bookID, period, subQuery).
				Select("COALESCE(SUM(period_credit), 0)").
				Row().Scan(&total)
		} else {
			db.Model(&models.AccountBalance{}).
				Where("book_id = ? AND period = ? AND account_id IN (?)", bookID, period, subQuery).
				Select("COALESCE(SUM(period_debit), 0)").
				Row().Scan(&total)
		}
		return total

	case "QM": // 期末余额
		var total float64
		subQuery := db.Model(&models.Account{}).Select("id").Where("book_id = ? AND code LIKE ?", bookID, code+"%")
		db.Model(&models.AccountBalance{}).
			Where("book_id = ? AND period = ? AND account_id IN (?)", bookID, period, subQuery).
			Select("COALESCE(SUM(closing_debit), 0) - COALESCE(SUM(closing_credit), 0)").
			Row().Scan(&total)
		if direction == "credit" || direction == "贷" {
			total = -total
		}
		return total

	case "QC": // 期初余额
		var total float64
		subQuery := db.Model(&models.Account{}).Select("id").Where("book_id = ? AND code LIKE ?", bookID, code+"%")
		db.Model(&models.AccountBalance{}).
			Where("book_id = ? AND period = ? AND account_id IN (?)", bookID, period, subQuery).
			Select("COALESCE(SUM(opening_debit), 0) - COALESCE(SUM(opening_credit), 0)").
			Row().Scan(&total)
		if direction == "credit" || direction == "贷" {
			total = -total
		}
		return total

	case "JL": // 本年累计发生额
		yearPrefix := period[:4]
		var total float64
		subQuery := db.Model(&models.Account{}).Select("id").Where("book_id = ? AND code LIKE ?", bookID, code+"%")
		if direction == "credit" || direction == "贷" {
			db.Model(&models.AccountBalance{}).
				Where("book_id = ? AND period LIKE ? AND account_id IN (?)", bookID, yearPrefix+"%", subQuery).
				Select("COALESCE(SUM(period_credit), 0)").
				Row().Scan(&total)
		} else {
			db.Model(&models.AccountBalance{}).
				Where("book_id = ? AND period LIKE ? AND account_id IN (?)", bookID, yearPrefix+"%", subQuery).
				Select("COALESCE(SUM(period_debit), 0)").
				Row().Scan(&total)
		}
		return total
	}

	return 0
}
