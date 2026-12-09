// Пакет csvio читает и пишет CSV с тратами.
// Заголовок может быть на русском или английском, разделитель — запятая или точка с запятой.
package csvio

import (
	"bytes"
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"ledger/internal/domain"
)

// ParsedRow — одна строка файла, которую ещё предстоит провести через правила бюджета.
type ParsedRow struct {
	Line int
	Tx   domain.Transaction
}

// Result — разобранный файл. Ошибки отдельных строк не мешают сохранить остальные.
type Result struct {
	Rows   []ParsedRow
	Errors []domain.ImportError
}

var columnAliases = map[string]string{
	"amount":      "amount",
	"sum":         "amount",
	"сумма":       "amount",
	"category":    "category",
	"категория":   "category",
	"description": "description",
	"описание":    "description",
	"комментарий": "description",
	"date":        "date",
	"дата":        "date",
}

var dateLayouts = []string{
	"2006-01-02",
	"02.01.2006",
	"02/01/2006",
	"2006/01/02",
}

// Parse разбирает CSV. Ошибка всего файла возвращается отдельно от ошибок строк.
func Parse(content []byte) (Result, error) {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	text := strings.TrimSpace(string(content))
	if text == "" {
		return Result{}, domain.Invalid("файл CSV пуст")
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter(text)
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return Result{}, domain.Invalid("не удалось прочитать заголовок CSV")
	}
	columns, err := mapHeader(header)
	if err != nil {
		return Result{}, err
	}

	var result Result
	line := 1
	for {
		line++
		record, err := reader.Read()
		if errorsIsEOF(err) {
			break
		}
		if err != nil {
			result.Errors = append(result.Errors, domain.ImportError{Line: line, Error: "не удалось прочитать строку"})
			continue
		}
		if emptyRecord(record) {
			continue
		}
		tx, err := rowToTransaction(record, columns)
		if err != nil {
			result.Errors = append(result.Errors, domain.ImportError{Line: line, Error: err.Error()})
			continue
		}
		result.Rows = append(result.Rows, ParsedRow{Line: line, Tx: tx})
	}
	return result, nil
}

// Format пишет траты в CSV с английским заголовком и запятой.
func Format(items []domain.Transaction) []byte {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"amount", "category", "description", "date"})
	for _, item := range items {
		_ = writer.Write([]string{
			strconv.FormatFloat(item.Amount, 'f', 2, 64),
			item.Category,
			item.Description,
			item.Date.Format("2006-01-02"),
		})
	}
	writer.Flush()
	return buf.Bytes()
}

func delimiter(text string) rune {
	first, _, _ := strings.Cut(text, "\n")
	if strings.Count(first, ";") > strings.Count(first, ",") {
		return ';'
	}
	return ','
}

func mapHeader(header []string) (map[string]int, error) {
	columns := map[string]int{}
	for i, name := range header {
		key := strings.ToLower(strings.TrimSpace(name))
		field, ok := columnAliases[key]
		if !ok {
			continue
		}
		if _, exists := columns[field]; exists {
			continue
		}
		columns[field] = i
	}
	for _, required := range []string{"amount", "category", "date"} {
		if _, ok := columns[required]; !ok {
			return nil, domain.Invalid("в CSV нужны колонки суммы, категории и даты")
		}
	}
	return columns, nil
}

func rowToTransaction(record []string, columns map[string]int) (domain.Transaction, error) {
	amount, err := parseAmount(field(record, columns["amount"]))
	if err != nil {
		return domain.Transaction{}, err
	}
	category := strings.TrimSpace(field(record, columns["category"]))
	if category == "" {
		return domain.Transaction{}, domain.Invalid("категория не должна быть пустой")
	}
	description := ""
	if idx, ok := columns["description"]; ok {
		description = strings.TrimSpace(field(record, idx))
	}
	day, err := parseDate(field(record, columns["date"]))
	if err != nil {
		return domain.Transaction{}, err
	}
	tx := domain.Transaction{
		Amount:      amount,
		Category:    category,
		Description: description,
		Date:        day,
	}
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func field(record []string, idx int) string {
	if idx < 0 || idx >= len(record) {
		return ""
	}
	return record[idx]
}

func emptyRecord(record []string) bool {
	for _, value := range record {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func parseAmount(raw string) (float64, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, " ", "")
	raw = strings.ReplaceAll(raw, "\u00a0", "")
	raw = strings.TrimPrefix(raw, "₽")
	raw = strings.TrimSuffix(strings.ToLower(raw), "руб.")
	raw = strings.TrimSuffix(raw, "руб")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, domain.Invalid("некорректная сумма")
	}

	comma := strings.LastIndex(raw, ",")
	dot := strings.LastIndex(raw, ".")
	switch {
	case comma >= 0 && dot >= 0 && comma > dot:
		raw = strings.ReplaceAll(raw, ".", "")
		raw = strings.ReplaceAll(raw, ",", ".")
	case comma >= 0 && dot >= 0:
		raw = strings.ReplaceAll(raw, ",", "")
	case comma >= 0:
		raw = strings.ReplaceAll(raw, ",", ".")
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return 0, domain.Invalid("некорректная сумма")
	}
	return value, nil
}

func parseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range dateLayouts {
		day, err := time.Parse(layout, raw)
		if err == nil {
			return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, domain.Invalid("дата должна быть в формате YYYY-MM-DD или ДД.ММ.ГГГГ")
}

func errorsIsEOF(err error) bool {
	return err == io.EOF
}
