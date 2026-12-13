package finance

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

type ImportRejection struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

type csvColumns struct {
	date        int
	amount      int
	description int
	category    int
	count       int
}

func ParseCSV(content string) ([]Transaction, []ImportRejection) {
	delimiter := detectCSVDelimiter(content)
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1

	transactions := make([]Transaction, 0)
	rejected := make([]ImportRejection, 0)
	columns := csvColumns{date: 0, amount: 1, description: 2, category: -1, count: 3}
	headerSeen := false
	line := 1
	offset := int64(0)

	for {
		previousOffset := offset
		record, err := reader.Read()
		nextOffset := reader.InputOffset()
		rowLine := line
		if nextOffset > offset {
			line += strings.Count(content[offset:nextOffset], "\n")
			offset = nextOffset
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			rejected = append(rejected, ImportRejection{Line: rowLine, Reason: fmt.Sprintf("invalid CSV: %v", err)})
			if nextOffset <= previousOffset {
				break
			}
			continue
		}
		if len(record) == 0 || (len(record) == 1 && strings.TrimSpace(record[0]) == "") {
			continue
		}

		if !headerSeen {
			headerSeen = true
			if hasCSVHeader(record) {
				columns, err = parseCSVHeader(record)
				if err != nil {
					rejected = append(rejected, ImportRejection{Line: rowLine, Reason: err.Error()})
					columns = csvColumns{date: 0, amount: 1, description: 2, category: -1, count: 3}
				}
				continue
			}
		}

		fields, err := normalizeCSVRecord(record, columns)
		if err != nil {
			rejected = append(rejected, ImportRejection{Line: rowLine, Reason: err.Error()})
			continue
		}
		tx, err := transactionFromCSV(fields)
		if err != nil {
			rejected = append(rejected, ImportRejection{Line: rowLine, Reason: err.Error()})
			continue
		}
		transactions = append(transactions, tx)
	}

	return transactions, rejected
}

func detectCSVDelimiter(content string) rune {
	line := content
	if newline := strings.IndexAny(line, "\r\n"); newline >= 0 {
		line = line[:newline]
	}
	counts := map[rune]int{',': 0, ';': 0, '\t': 0}
	quoted := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			if quoted && i+1 < len(line) && line[i+1] == '"' {
				i++
			} else {
				quoted = !quoted
			}
		case ',', ';', '\t':
			if !quoted {
				counts[rune(line[i])]++
			}
		}
	}
	delimiter := ','
	for _, candidate := range []rune{';', '\t'} {
		if counts[candidate] > counts[delimiter] {
			delimiter = candidate
		}
	}
	return delimiter
}

func hasCSVHeader(record []string) bool {
	for _, field := range record {
		switch normalizeHeader(field) {
		case "date", "amount", "description", "category":
			return true
		}
	}
	return false
}

func parseCSVHeader(record []string) (csvColumns, error) {
	columns := csvColumns{date: -1, amount: -1, description: -1, category: -1, count: len(record)}
	for i, field := range record {
		switch normalizeHeader(field) {
		case "date":
			columns.date = i
		case "amount":
			columns.amount = i
		case "description":
			columns.description = i
		case "category":
			columns.category = i
		}
	}
	if columns.date < 0 || columns.amount < 0 || columns.description < 0 {
		return columns, errors.New("CSV header must include date, amount, and description")
	}
	return columns, nil
}

func normalizeHeader(header string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(header, "\ufeff")))
}

func normalizeCSVRecord(record []string, columns csvColumns) ([]string, error) {
	if columns.date < 0 || columns.amount < 0 || columns.description < 0 {
		return nil, errors.New("CSV row has no usable date, amount, and description columns")
	}
	if columns.date >= len(record) || columns.amount >= len(record) || columns.description >= len(record) ||
		(columns.category >= 0 && columns.category >= len(record)) {
		return nil, fmt.Errorf("expected at least %d columns, got %d", columns.count, len(record))
	}

	if len(record) == columns.count+1 {
		decimalAmount := record[columns.amount] + "," + record[columns.amount+1]
		if _, err := parseCSVAmount(decimalAmount); err == nil {
			record[columns.amount] = decimalAmount
			record = append(append([]string(nil), record[:columns.amount+1]...), record[columns.amount+2:]...)
		}
	}
	if len(record) != columns.count && columns.category < 0 {
		return nil, fmt.Errorf("expected %d columns, got %d", columns.count, len(record))
	}
	if columns.category >= 0 && len(record) != columns.count {
		return nil, fmt.Errorf("expected %d columns, got %d", columns.count, len(record))
	}

	category := ""
	if columns.category >= 0 {
		category = strings.TrimSpace(record[columns.category])
	}
	return []string{
		strings.TrimSpace(record[columns.date]),
		strings.TrimSpace(record[columns.amount]),
		strings.TrimSpace(record[columns.description]),
		category,
	}, nil
}

func transactionFromCSV(fields []string) (Transaction, error) {
	date, err := parseCSVDate(fields[0])
	if err != nil {
		return Transaction{}, fmt.Errorf("invalid date %q", fields[0])
	}
	amount, err := parseCSVAmount(fields[1])
	if err != nil {
		return Transaction{}, fmt.Errorf("invalid amount %q: %v", fields[1], err)
	}
	description := strings.TrimSpace(fields[2])
	if description == "" {
		return Transaction{}, errors.New("description is required")
	}
	category := fields[3]
	if category == "" {
		category = "uncategorised"
	}
	return Transaction{
		Amount:      amount,
		Category:    category,
		Description: description,
		Date:        date,
	}, nil
}

func parseCSVAmount(value string) (Money, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, ",") && strings.Contains(value, ".") {
		if strings.LastIndex(value, ",") > strings.LastIndex(value, ".") {
			value = strings.ReplaceAll(value, ".", "")
			value = strings.ReplaceAll(value, ",", ".")
		} else {
			value = strings.ReplaceAll(value, ",", "")
		}
	} else if strings.Contains(value, ",") {
		value = strings.ReplaceAll(value, ",", ".")
	}
	if strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	return ParseMoney(value)
}

func parseCSVDate(value string) (string, error) {
	for _, layout := range []string{
		"2006-01-02",
		"2006/01/02",
		"02/01/2006",
		"02.01.2006",
		"02-01-2006",
		"02/01/06",
		"1/2/06",
		"1/2/2006",
		"01/02/2006",
		"02 Jan 2006",
		"Jan 2, 2006",
		"2006-1-2",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		time.RFC3339,
	} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.Format("2006-01-02"), nil
		}
	}
	return "", errors.New("unsupported date format")
}
