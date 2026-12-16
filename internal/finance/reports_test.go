package finance

import (
	"math"
	"testing"
)

func TestMonthlyReportTotalsAndBudgetThreshold(t *testing.T) {
	store := NewStore()
	for _, tx := range []Transaction{
		{Amount: 1000, Category: "salary", Description: "Pay", Date: "2026-10-01"},
		{Amount: -10, Category: "food", Description: "Coffee", Date: "2026-10-02"},
		{Amount: -20, Category: "food", Description: "Tea", Date: "2026-10-03"},
		{Amount: -500, Category: "travel", Description: "Train", Date: "2026-11-01"},
	} {
		if _, err := store.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}
	if _, err := store.SetBudget("Food", 30); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}

	report, err := store.MonthlyReport("2026-10")
	if err != nil {
		t.Fatalf("MonthlyReport: %v", err)
	}
	if report.Month != "2026-10" || report.TotalIn != 1000 || report.TotalOut != -30 {
		t.Fatalf("unexpected report totals: %#v", report)
	}
	if report.ByCategory["food"] != -30 {
		t.Fatalf("food spending = %s, want -0.30", report.ByCategory["food"])
	}
	if len(report.OverBudget) != 0 {
		t.Fatalf("spending exactly at budget was marked over budget: %#v", report.OverBudget)
	}

	if _, err := store.SetBudget("food", 29); err != nil {
		t.Fatalf("lower SetBudget: %v", err)
	}
	report, err = store.MonthlyReport("2026-10")
	if err != nil {
		t.Fatalf("MonthlyReport after budget update: %v", err)
	}
	if len(report.OverBudget) != 1 || report.OverBudget[0] != "Food" {
		t.Fatalf("over_budget = %#v, want [Food]", report.OverBudget)
	}
}

func TestMonthlyReportUsesExactCentsAndMonthOnly(t *testing.T) {
	store := NewStore()
	for _, tx := range []Transaction{
		{Amount: 10, Category: "income", Description: "Ten cents", Date: "2026-10-01"},
		{Amount: -10, Category: "food", Description: "Ten cents", Date: "2026-10-02"},
		{Amount: 500, Category: "income", Description: "Other month", Date: "2026-11-01"},
	} {
		if _, err := store.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}

	report, err := store.MonthlyReport("2026-10")
	if err != nil {
		t.Fatalf("MonthlyReport: %v", err)
	}
	if report.TotalIn != 10 || report.TotalOut != -10 || report.ByCategory["food"] != -10 {
		t.Fatalf("unexpected exact monthly totals: %#v", report)
	}
	if _, ok := report.ByCategory["income"]; ok {
		t.Fatalf("income category should not appear in spending breakdown: %#v", report.ByCategory)
	}
}

func TestMonthlyReportRejectsInvalidMonth(t *testing.T) {
	store := NewStore()
	for _, month := range []string{"", "2026", "2026-00", "2026-13", "2026-1", "26-10"} {
		if _, err := store.MonthlyReport(month); err == nil {
			t.Errorf("MonthlyReport(%q) succeeded, want validation error", month)
		}
		if ValidReportMonth(month) {
			t.Errorf("ValidReportMonth(%q) = true, want false", month)
		}
	}
	if !ValidReportMonth("2026-10") {
		t.Fatal("ValidReportMonth rejected a valid month")
	}
}

func TestSetBudgetValidationAndCaseInsensitiveReplacement(t *testing.T) {
	store := NewStore()
	budget, err := store.SetBudget(" food ", 100)
	if err != nil {
		t.Fatalf("SetBudget: %v", err)
	}
	if budget.Category != "food" || budget.MonthlyLimit != 100 {
		t.Fatalf("unexpected budget: %#v", budget)
	}

	replaced, err := store.SetBudget("FOOD", 200)
	if err != nil {
		t.Fatalf("replace SetBudget: %v", err)
	}
	if replaced.Category != "food" || replaced.MonthlyLimit != 200 {
		t.Fatalf("case-insensitive replacement = %#v", replaced)
	}

	for _, invalid := range []struct {
		category string
		limit    Money
	}{
		{category: " ", limit: 100},
		{category: "food", limit: 0},
		{category: "food", limit: -1},
	} {
		if _, err := store.SetBudget(invalid.category, invalid.limit); err == nil {
			t.Errorf("SetBudget(%q, %s) succeeded, want validation error", invalid.category, invalid.limit)
		}
	}
}

func TestMonthlyReportReturnsErrorInsteadOfOverflowing(t *testing.T) {
	store := NewStore()
	for _, amount := range []Money{Money(math.MaxInt64), 1} {
		if _, err := store.AddTransaction(Transaction{
			Amount:      amount,
			Category:    "income",
			Description: "Income",
			Date:        "2026-10-01",
		}); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}
	if _, err := store.MonthlyReport("2026-10"); err == nil {
		t.Fatal("MonthlyReport overflowed total income without returning an error")
	}
}

func TestResetClearsBudgets(t *testing.T) {
	store := NewStore()
	if _, err := store.SetBudget("food", 100); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}
	if err := store.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	report, err := store.MonthlyReport("2026-10")
	if err != nil {
		t.Fatalf("MonthlyReport after reset: %v", err)
	}
	if len(report.OverBudget) != 0 {
		t.Fatalf("reset left budget state: %#v", report.OverBudget)
	}
}
