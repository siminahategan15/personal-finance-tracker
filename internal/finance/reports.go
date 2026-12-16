package finance

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Budget struct {
	Category     string `json:"category"`
	MonthlyLimit Money  `json:"monthly_limit"`
}

type MonthlyReport struct {
	Month      string           `json:"month"`
	TotalIn    Money            `json:"total_in"`
	TotalOut   Money            `json:"total_out"`
	ByCategory map[string]Money `json:"by_category"`
	OverBudget []string         `json:"over_budget"`
}

func (s *Store) SetBudget(category string, limit Money) (Budget, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		return Budget{}, errors.New("budget category is required")
	}
	if limit <= 0 {
		return Budget{}, errors.New("monthly limit must be greater than zero")
	}

	budget := Budget{Category: category, MonthlyLimit: limit}
	key := strings.ToLower(category)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.budgets == nil {
		s.budgets = make(map[string]Budget)
	}
	if existing, ok := s.budgets[key]; ok {
		budget.Category = existing.Category
	}
	s.budgets[key] = budget
	return budget, nil
}

func (s *Store) MonthlyReport(month string) (MonthlyReport, error) {
	if !ValidReportMonth(month) {
		return MonthlyReport{}, errors.New("month must be a valid month in YYYY-MM format")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	report := MonthlyReport{
		Month:      month,
		ByCategory: make(map[string]Money),
		OverBudget: make([]string, 0),
	}
	for _, tx := range s.transactions {
		if !strings.HasPrefix(tx.Date, month) {
			continue
		}
		if tx.Amount > 0 {
			total, err := addMoney(report.TotalIn, tx.Amount)
			if err != nil {
				return MonthlyReport{}, fmt.Errorf("monthly income total: %w", err)
			}
			report.TotalIn = total
			continue
		}
		if tx.Amount == 0 {
			continue
		}

		total, err := addMoney(report.TotalOut, tx.Amount)
		if err != nil {
			return MonthlyReport{}, fmt.Errorf("monthly expense total: %w", err)
		}
		report.TotalOut = total
		categoryTotal, err := addMoney(report.ByCategory[tx.Category], tx.Amount)
		if err != nil {
			return MonthlyReport{}, fmt.Errorf("expense total for category %q: %w", tx.Category, err)
		}
		report.ByCategory[tx.Category] = categoryTotal
	}

	for _, budget := range s.budgets {
		spending := report.categorySpending(budget.Category)
		if moneyMagnitude(spending) > uint64(budget.MonthlyLimit) {
			report.OverBudget = append(report.OverBudget, budget.Category)
		}
	}
	sort.Strings(report.OverBudget)
	return report, nil
}

func (r MonthlyReport) categorySpending(category string) Money {
	for name, amount := range r.ByCategory {
		if strings.EqualFold(name, category) {
			return amount
		}
	}
	return 0
}

func ValidReportMonth(month string) bool {
	if len(month) != len("2006-01") {
		return false
	}
	parsed, err := time.Parse("2006-01", month)
	return err == nil && parsed.Format("2006-01") == month
}

func addMoney(left, right Money) (Money, error) {
	const maxMoney = Money(1<<63 - 1)
	const minMoney = Money(-1 << 63)
	if right > 0 && left > maxMoney-right {
		return 0, errors.New("amount exceeds supported range")
	}
	if right < 0 && left < minMoney-right {
		return 0, errors.New("amount exceeds supported range")
	}
	return left + right, nil
}

func moneyMagnitude(amount Money) uint64 {
	value := int64(amount)
	if value < 0 {
		return uint64(-(value + 1)) + 1
	}
	return uint64(value)
}
