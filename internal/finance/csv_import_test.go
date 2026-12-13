package finance

import (
	"strings"
	"testing"
)

func TestParseCSVImportsRowsAndRejectsBadRows(t *testing.T) {
	content := "date,amount,description\n" +
		"2026-10-01,-0,10,coffee\n" +
		"2026-10-02,\"-0,20\",\"tea, green\"\n" +
		"2026-13-45,xx,broken\n" +
		"2026-10-04,0.30,lunch\n"

	transactions, rejected := ParseCSV(content)
	if len(transactions) != 3 {
		t.Fatalf("imported %d transactions, want 3: %#v", len(transactions), transactions)
	}
	if transactions[0].Amount != -10 || transactions[0].Description != "coffee" {
		t.Fatalf("unexpected first transaction: %#v", transactions[0])
	}
	if transactions[1].Amount != -20 || transactions[1].Description != "tea, green" {
		t.Fatalf("unexpected quoted transaction: %#v", transactions[1])
	}
	if transactions[2].Amount != 30 || transactions[2].Date != "2026-10-04" {
		t.Fatalf("unexpected transaction after malformed row: %#v", transactions[2])
	}
	if transactions[0].Category != "uncategorised" {
		t.Fatalf("missing category defaulted to %q, want uncategorised", transactions[0].Category)
	}
	if len(rejected) != 1 || rejected[0].Line != 4 {
		t.Fatalf("rejections = %#v, want malformed row at line 4", rejected)
	}
	if rejected[0].Reason == "" {
		t.Fatal("rejection has no reason")
	}
}

func TestParseCSVSupportsSemicolonHeadersAndDateFormats(t *testing.T) {
	content := "\ufeffamount;description;date;category\r\n" +
		"1.234,56;Lunch, cafe;31.10.2026;Food\r\n" +
		"-2,75;Groceries;01/11/2026;food\r\n"

	transactions, rejected := ParseCSV(content)
	if len(rejected) != 0 {
		t.Fatalf("rejected rows: %#v", rejected)
	}
	if len(transactions) != 2 {
		t.Fatalf("imported %d transactions, want 2", len(transactions))
	}
	if transactions[0].Amount != 123456 || transactions[0].Date != "2026-10-31" {
		t.Fatalf("unexpected first transaction: %#v", transactions[0])
	}
	if transactions[0].Description != "Lunch, cafe" || transactions[0].Category != "Food" {
		t.Fatalf("quoted/separated fields were not preserved: %#v", transactions[0])
	}
	if transactions[1].Amount != -275 || transactions[1].Date != "2026-11-01" {
		t.Fatalf("unexpected second transaction: %#v", transactions[1])
	}
}

func TestParseCSVWithoutHeader(t *testing.T) {
	transactions, rejected := ParseCSV("07/11/2026,1.25,Payday\n")
	if len(rejected) != 0 {
		t.Fatalf("rejected rows: %#v", rejected)
	}
	if len(transactions) != 1 || transactions[0].Date != "2026-11-07" || transactions[0].Amount != 125 {
		t.Fatalf("unexpected imported transactions: %#v", transactions)
	}
}

func TestParseCSVHandlesUnquotedDecimalCommaWithCategory(t *testing.T) {
	content := "date,amount,description,category\n2026-10-01,-0,10,coffee,food\n"
	transactions, rejected := ParseCSV(content)
	if len(rejected) != 0 {
		t.Fatalf("rejected rows: %#v", rejected)
	}
	if len(transactions) != 1 {
		t.Fatalf("imported %d transactions, want 1", len(transactions))
	}
	if transactions[0].Amount != -10 || transactions[0].Description != "coffee" || transactions[0].Category != "food" {
		t.Fatalf("unexpected imported transaction: %#v", transactions[0])
	}
}

func TestParseCSVRejectsWrongColumnCountsAndInvalidAmounts(t *testing.T) {
	content := "date,amount,description\n" +
		"2026-10-01,1.00\n" +
		"2026-10-02,1.000,not a valid amount\n" +
		"2026-10-03,1.00,valid row\n"

	transactions, rejected := ParseCSV(content)
	if len(transactions) != 1 || transactions[0].Description != "valid row" {
		t.Fatalf("unexpected imported rows: %#v", transactions)
	}
	if len(rejected) != 2 || rejected[0].Line != 2 || rejected[1].Line != 3 {
		t.Fatalf("unexpected row rejections: %#v", rejected)
	}
}

func TestParseCSVContinuesAfterMalformedCSVRecord(t *testing.T) {
	content := "date,amount,description\n" +
		"2026-10-01,1.00,\"bad\"tail\n" +
		"2026-10-02,2.00,valid row\n"

	transactions, rejected := ParseCSV(content)
	if len(transactions) != 1 || transactions[0].Description != "valid row" {
		t.Fatalf("valid row after malformed CSV was not imported: %#v", transactions)
	}
	if len(rejected) != 1 || rejected[0].Line != 2 || !strings.Contains(rejected[0].Reason, "CSV") {
		t.Fatalf("malformed CSV rejection = %#v, want line 2 with CSV reason", rejected)
	}
}
