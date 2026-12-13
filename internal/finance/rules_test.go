package finance

import "testing"

func TestAddTransactionUsesFirstMatchingRule(t *testing.T) {
	store := NewStore()
	rules := []Rule{
		{Match: "coffee", Category: "food"},
		{Match: "coffee shop", Category: "cafes"},
	}
	if err := store.SetRules(rules); err != nil {
		t.Fatalf("SetRules: %v", err)
	}

	tx, err := store.AddTransaction(Transaction{
		Amount:      -350,
		Description: "Coffee shop",
		Date:        "2026-10-01",
	})
	if err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}
	if tx.Category != "food" {
		t.Fatalf("category = %q, want first matching rule category food", tx.Category)
	}
}

func TestAddTransactionUsesExplicitCategoryAndUncategorisedFallback(t *testing.T) {
	store := NewStore()
	if err := store.SetRules([]Rule{{Match: "coffee", Category: "food"}}); err != nil {
		t.Fatalf("SetRules: %v", err)
	}

	explicit, err := store.AddTransaction(Transaction{
		Amount:      -500,
		Category:    "custom",
		Description: "Coffee",
		Date:        "2026-10-01",
	})
	if err != nil {
		t.Fatalf("AddTransaction with explicit category: %v", err)
	}
	if explicit.Category != "custom" {
		t.Fatalf("explicit category = %q, want custom", explicit.Category)
	}

	unmatched, err := store.AddTransaction(Transaction{
		Amount:      -200,
		Description: "Bus ticket",
		Date:        "2026-10-02",
	})
	if err != nil {
		t.Fatalf("AddTransaction without matching rule: %v", err)
	}
	if unmatched.Category != "uncategorised" {
		t.Fatalf("unmatched category = %q, want uncategorised", unmatched.Category)
	}
}

func TestSetRulesValidatesAndPreservesOrder(t *testing.T) {
	store := NewStore()
	initial := []Rule{
		{Match: " first ", Category: " food "},
		{Match: "second", Category: "other"},
	}
	if err := store.SetRules(initial); err != nil {
		t.Fatalf("SetRules: %v", err)
	}
	initial[0].Category = "mutated"

	got := store.Rules()
	if len(got) != 2 || got[0] != (Rule{Match: "first", Category: "food"}) || got[1].Match != "second" {
		t.Fatalf("Rules() = %#v, want trimmed rules in input order", got)
	}
	got[0].Category = "also mutated"
	if store.Rules()[0].Category != "food" {
		t.Fatal("Rules() exposed the store's internal rule slice")
	}

	for _, invalid := range [][]Rule{
		{{Category: "food"}},
		{{Match: "coffee"}},
	} {
		if err := store.SetRules(invalid); err == nil {
			t.Errorf("SetRules(%#v) succeeded, want validation error", invalid)
		}
	}
	if rules := store.Rules(); len(rules) != 2 || rules[0].Category != "food" {
		t.Fatalf("invalid update changed stored rules: %#v", rules)
	}
}

func TestResetClearsRules(t *testing.T) {
	store := NewStore()
	if err := store.SetRules([]Rule{{Match: "coffee", Category: "food"}}); err != nil {
		t.Fatalf("SetRules: %v", err)
	}
	if err := store.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if rules := store.Rules(); len(rules) != 0 {
		t.Fatalf("Reset left rules behind: %#v", rules)
	}
	tx, err := store.AddTransaction(Transaction{
		Amount:      -100,
		Description: "Coffee",
		Date:        "2026-10-01",
	})
	if err != nil {
		t.Fatalf("AddTransaction after reset: %v", err)
	}
	if tx.Category != "uncategorised" {
		t.Fatalf("category after reset = %q, want uncategorised", tx.Category)
	}
}
