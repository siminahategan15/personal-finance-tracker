package finance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func money(t *testing.T, value string) Money {
	t.Helper()
	amount, err := ParseMoney(value)
	if err != nil {
		t.Fatalf("ParseMoney(%q): %v", value, err)
	}
	return amount
}

func TestParseMoney(t *testing.T) {
	tests := []struct {
		value string
		want  Money
	}{
		{value: "0.10", want: 10},
		{value: "-0.20", want: -20},
		{value: "12.50", want: 1250},
		{value: "-92233720368547758.08", want: Money(-1 << 63)},
		{value: "92233720368547758.07", want: Money(1<<63 - 1)},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got, err := ParseMoney(test.value)
			if err != nil {
				t.Fatalf("ParseMoney: %v", err)
			}
			if got != test.want {
				t.Fatalf("got %d cents, want %d", got, test.want)
			}
			if got.String() != test.value {
				t.Fatalf("String() = %q, want %q", got.String(), test.value)
			}
		})
	}
}

func TestParseMoneyRejectsInvalidAmounts(t *testing.T) {
	for _, value := range []string{"", "1", "1.0", "1.000", ".50", "+1.00", "1,00", "1.a0", "92233720368547758.08"} {
		t.Run(value, func(t *testing.T) {
			if _, err := ParseMoney(value); err == nil {
				t.Fatalf("ParseMoney(%q) succeeded, want an error", value)
			}
		})
	}

	var amount Money
	if err := json.Unmarshal([]byte("0.10"), &amount); err == nil {
		t.Fatal("Unmarshal accepted a JSON number; amounts must be JSON strings")
	}
}

func TestMoneyJSONUsesDecimalStrings(t *testing.T) {
	encoded, err := json.Marshal(Money(-10))
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(encoded) != `"-0.10"` {
		t.Fatalf("Marshal = %s, want %q", encoded, `"-0.10"`)
	}

	var decoded Money
	if err := json.Unmarshal([]byte(`"0.30"`), &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded != 30 {
		t.Fatalf("Unmarshal = %d cents, want 30", decoded)
	}
}

func TestNewStore(t *testing.T) {
	store := NewStore()
	if store == nil {
		t.Fatal("expected store to be initialized")
	}
}

func TestPersistsTransactionsAndNextID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	store := NewStore(path)
	if _, err := store.AddTransaction(Transaction{
		ID:          99,
		Amount:      money(t, "0.10"),
		Category:    "salary",
		Description: "Pay",
		Date:        "2026-11-07",
	}); err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}

	loaded := NewStore(path)
	first, ok := loaded.GetTransaction(1)
	if !ok {
		t.Fatal("expected transaction ID 1 after reload")
	}
	if first.Amount != 10 {
		t.Fatalf("amount = %s, want 0.10", first.Amount)
	}
	if first.ID != 1 {
		t.Fatalf("ID = %d, want server-assigned ID 1", first.ID)
	}
	if _, err := loaded.AddTransaction(Transaction{
		Amount:      money(t, "0.20"),
		Category:    "salary",
		Description: "Second pay",
		Date:        "2026-11-08",
	}); err != nil {
		t.Fatalf("AddTransaction after reload: %v", err)
	}
	if _, ok := loaded.GetTransaction(2); !ok {
		t.Fatal("expected next transaction ID to be 2")
	}
}

func TestAddTransactionAssignsIDsAndValidates(t *testing.T) {
	store := NewStore()
	transaction := Transaction{
		ID:          100,
		Amount:      money(t, "-25.50"),
		Category:    "food",
		Description: "Lunch",
		Date:        "2026-11-07",
	}

	if _, err := store.AddTransaction(transaction); err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}
	list := store.ListTransactions()
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("transactions = %#v, want one transaction with ID 1", list)
	}

	transaction.Amount = 0
	if _, err := store.AddTransaction(transaction); err == nil {
		t.Fatal("AddTransaction accepted a zero amount")
	}
}

func TestSummaryUsesExactSignedAmounts(t *testing.T) {
	store := NewStore()
	transactions := []Transaction{
		{Amount: money(t, "0.10"), Category: "salary", Description: "Income", Date: "2026-11-01"},
		{Amount: money(t, "-0.20"), Category: "food", Description: "Expense", Date: "2026-11-03"},
	}
	for _, tx := range transactions {
		if _, err := store.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}

	summary := store.Summary("2026-11")
	if summary.TotalIncome != 10 {
		t.Fatalf("income = %s, want 0.10", summary.TotalIncome)
	}
	if summary.TotalExpenses != -20 {
		t.Fatalf("expenses = %s, want -0.20", summary.TotalExpenses)
	}
	if summary.Net != -10 {
		t.Fatalf("net = %s, want -0.10", summary.Net)
	}
	if summary.Categories["food"] != -20 {
		t.Fatalf("food total = %s, want -0.20", summary.Categories["food"])
	}
}

func TestDeleteAndResetPersistChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	store := NewStore(path)
	for _, description := range []string{"First", "Second"} {
		if _, err := store.AddTransaction(Transaction{
			Amount:      money(t, "1.00"),
			Category:    "other",
			Description: description,
			Date:        "2026-11-07",
		}); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}

	deleted, err := store.DeleteTransaction(1)
	if err != nil {
		t.Fatalf("DeleteTransaction: %v", err)
	}
	if !deleted {
		t.Fatal("DeleteTransaction did not find ID 1")
	}
	if _, ok := NewStore(path).GetTransaction(1); ok {
		t.Fatal("deleted transaction persisted")
	}

	if err := store.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if len(NewStore(path).ListTransactions()) != 0 {
		t.Fatal("Reset did not persist an empty store")
	}
	if _, err := store.AddTransaction(Transaction{
		Amount:      money(t, "1.00"),
		Category:    "other",
		Description: "After reset",
		Date:        "2026-11-07",
	}); err != nil {
		t.Fatalf("AddTransaction after reset: %v", err)
	}
	if _, ok := store.GetTransaction(1); !ok {
		t.Fatal("expected IDs to restart at 1 after reset")
	}
}

func TestFailedPersistenceRollsBackMutations(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "store")
	path := filepath.Join(parent, "transactions.json")
	store := NewStore(path)
	if _, err := store.AddTransaction(Transaction{
		Amount:      money(t, "1.00"),
		Category:    "other",
		Description: "Keep me",
		Date:        "2026-11-07",
	}); err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove persisted file: %v", err)
	}
	if err := os.Remove(parent); err != nil {
		t.Fatalf("remove store directory: %v", err)
	}
	if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("replace directory with file: %v", err)
	}

	if err := store.Reset(); err == nil {
		t.Fatal("Reset succeeded despite a persistence failure")
	}
	if got := store.ListTransactions(); len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("Reset did not roll back in-memory state: %#v", got)
	}

	deleted, err := store.DeleteTransaction(1)
	if err == nil || deleted {
		t.Fatalf("DeleteTransaction = (%t, %v), want persistence error", deleted, err)
	}
	if got := store.ListTransactions(); len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("DeleteTransaction did not roll back in-memory state: %#v", got)
	}
}
