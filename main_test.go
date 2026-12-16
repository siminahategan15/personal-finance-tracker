package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"atad-project/internal/finance"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	store := finance.NewStore(filepath.Join(t.TempDir(), "transactions.json"))
	return newHandler(&appState{store: store})
}

func request(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	handler.ServeHTTP(recorder, req)
	return recorder
}

func TestPostTransactionAssignsIDAndDefaultsCategory(t *testing.T) {
	handler := testHandler(t)
	response := request(handler, http.MethodPost, "/transactions", `{
		"date":"2026-11-07",
		"amount":"-0.10",
		"description":"Coffee"
	}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
	}

	var transaction finance.Transaction
	if err := json.Unmarshal(response.Body.Bytes(), &transaction); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if transaction.ID != 1 {
		t.Fatalf("ID = %d, want 1", transaction.ID)
	}
	if transaction.Amount != -10 {
		t.Fatalf("amount = %s, want -0.10", transaction.Amount)
	}
	if transaction.Category != "uncategorised" {
		t.Fatalf("category = %q, want uncategorised", transaction.Category)
	}

	getResponse := request(handler, http.MethodGet, "/transactions/1", "")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", getResponse.Code, http.StatusOK)
	}
}

func TestRulesRouteUpdatesOrderAndCategorisesTransactions(t *testing.T) {
	handler := testHandler(t)
	response := request(handler, http.MethodPut, "/rules", `{"rules":[
		{"match":"coffee","category":"food"},
		{"match":"coffee shop","category":"cafes"}
	]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("PUT /rules status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	var result struct {
		Rules []finance.Rule `json:"rules"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode rules response: %v", err)
	}
	if len(result.Rules) != 2 || result.Rules[0].Category != "food" || result.Rules[1].Category != "cafes" {
		t.Fatalf("rules response did not preserve order: %#v", result.Rules)
	}

	created := request(handler, http.MethodPost, "/transactions", `{
		"date":"2026-11-07",
		"amount":"-0.10",
		"description":"Coffee shop"
	}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST /transactions status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}
	var transaction finance.Transaction
	if err := json.Unmarshal(created.Body.Bytes(), &transaction); err != nil {
		t.Fatalf("decode transaction: %v", err)
	}
	if transaction.Category != "food" {
		t.Fatalf("category = %q, want first matching rule category food", transaction.Category)
	}

	imported := request(handler, http.MethodPost, "/transactions/import", `{"csv":"date,amount,description\n2026-11-08,-1.00,Coffee beans"}`)
	if imported.Code != http.StatusOK {
		t.Fatalf("POST /transactions/import status = %d, want %d: %s", imported.Code, http.StatusOK, imported.Body)
	}
	var list []finance.Transaction
	listResponse := request(handler, http.MethodGet, "/transactions", "")
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode transaction list: %v", err)
	}
	if len(list) != 2 || list[0].Category != "food" || list[1].Category != "food" {
		t.Fatalf("manual and imported transactions did not use rules: %#v", list)
	}

	response = request(handler, http.MethodPut, "/rules", `{"rules":[{"match":"coffee","category":"drinks"}]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("updating rules status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	updated := request(handler, http.MethodPost, "/transactions", `{
		"date":"2026-11-09",
		"amount":"-0.10",
		"description":"Coffee"
	}`)
	if err := json.Unmarshal(updated.Body.Bytes(), &transaction); err != nil {
		t.Fatalf("decode transaction after rule update: %v", err)
	}
	if transaction.Category != "drinks" {
		t.Fatalf("updated category = %q, want drinks", transaction.Category)
	}
}

func TestRulesRouteRejectsInvalidRequests(t *testing.T) {
	handler := testHandler(t)
	for _, body := range []string{
		`{}`,
		`{"rules":null}`,
		`{"rules":[{"match":"coffee"}]}`,
		`{"rules":[{"match":" ","category":"food"}]}`,
		`{"rules":[{"match":"coffee","category":" "}]}`,
	} {
		response := request(handler, http.MethodPut, "/rules", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d: %s", body, response.Code, http.StatusBadRequest, response.Body)
		}
		var errorBody map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &errorBody); err != nil {
			t.Fatalf("decode error response: %v", err)
		}
		if errorBody["error"] == "" || errorBody["message"] == "" {
			t.Errorf("error response missing required fields: %#v", errorBody)
		}
	}
}

func TestBudgetsAndMonthlyReportRoutes(t *testing.T) {
	store := finance.NewStore()
	handler := newHandler(&appState{store: store})
	for _, tx := range []finance.Transaction{
		{Amount: 1000, Category: "salary", Description: "Pay", Date: "2026-10-01"},
		{Amount: -10, Category: "food", Description: "Coffee", Date: "2026-10-02"},
		{Amount: -20, Category: "food", Description: "Tea", Date: "2026-10-03"},
		{Amount: -500, Category: "travel", Description: "Train", Date: "2026-11-01"},
	} {
		if _, err := store.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}

	budgetResponse := request(handler, http.MethodPut, "/budgets", `{"category":"food","monthly_limit":"0.25"}`)
	if budgetResponse.Code != http.StatusOK {
		t.Fatalf("PUT /budgets status = %d, want %d: %s", budgetResponse.Code, http.StatusOK, budgetResponse.Body)
	}
	var budget finance.Budget
	if err := json.Unmarshal(budgetResponse.Body.Bytes(), &budget); err != nil {
		t.Fatalf("decode budget response: %v", err)
	}
	if budget.Category != "food" || budget.MonthlyLimit != 25 {
		t.Fatalf("unexpected budget response: %#v", budget)
	}

	reportResponse := request(handler, http.MethodGet, "/reports/monthly?month=2026-10", "")
	if reportResponse.Code != http.StatusOK {
		t.Fatalf("GET /reports/monthly status = %d, want %d: %s", reportResponse.Code, http.StatusOK, reportResponse.Body)
	}
	var report finance.MonthlyReport
	if err := json.Unmarshal(reportResponse.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode monthly report: %v", err)
	}
	if report.Month != "2026-10" || report.TotalIn != 1000 || report.TotalOut != -30 {
		t.Fatalf("unexpected monthly totals: %#v", report)
	}
	if report.ByCategory["food"] != -30 || len(report.OverBudget) != 1 || report.OverBudget[0] != "food" {
		t.Fatalf("unexpected category spending or over_budget: %#v", report)
	}
	var reportShape map[string]json.RawMessage
	if err := json.Unmarshal(reportResponse.Body.Bytes(), &reportShape); err != nil {
		t.Fatalf("decode monthly report shape: %v", err)
	}
	for _, field := range []string{"month", "total_in", "total_out", "by_category", "over_budget"} {
		if _, ok := reportShape[field]; !ok {
			t.Errorf("monthly report is missing %q: %#v", field, reportShape)
		}
	}
	if string(reportShape["total_out"]) != `"-0.30"` {
		t.Errorf("total_out JSON = %s, want %q", reportShape["total_out"], `"-0.30"`)
	}

	otherMonth := request(handler, http.MethodGet, "/reports/monthly?month=2026-11", "")
	var november finance.MonthlyReport
	if err := json.Unmarshal(otherMonth.Body.Bytes(), &november); err != nil {
		t.Fatalf("decode November report: %v", err)
	}
	if november.TotalOut != -500 || november.TotalIn != 0 {
		t.Fatalf("November report included transactions from another month: %#v", november)
	}

	reset := request(handler, http.MethodPost, "/reset", "")
	if reset.Code != http.StatusNoContent {
		t.Fatalf("POST /reset status = %d, want %d", reset.Code, http.StatusNoContent)
	}
	resetReport := request(handler, http.MethodGet, "/reports/monthly?month=2026-10", "")
	if err := json.Unmarshal(resetReport.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode report after reset: %v", err)
	}
	if len(report.OverBudget) != 0 {
		t.Fatalf("reset left budget state: %#v", report.OverBudget)
	}
}

func TestBudgetAndMonthlyReportRoutesRejectInvalidInputs(t *testing.T) {
	handler := testHandler(t)
	for _, body := range []string{
		`{}`,
		`{"category":"food"}`,
		`{"category":"food","monthly_limit":10}`,
		`{"category":" ","monthly_limit":"10.00"}`,
		`{"category":"food","monthly_limit":"0.00"}`,
		`{"category":"food","monthly_limit":"-1.00"}`,
	} {
		response := request(handler, http.MethodPut, "/budgets", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d: %s", body, response.Code, http.StatusBadRequest, response.Body)
		}
	}

	for _, path := range []string{
		"/reports/monthly",
		"/reports/monthly?month=2026",
		"/reports/monthly?month=2026-00",
		"/reports/monthly?month=2026-13",
	} {
		response := request(handler, http.MethodGet, path, "")
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d: %s", path, response.Code, http.StatusBadRequest, response.Body)
		}
	}
}

func TestPostTransactionRejectsInvalidRequests(t *testing.T) {
	handler := testHandler(t)
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid JSON",
			body: `{"date":`,
		},
		{
			name: "numeric amount",
			body: `{"date":"2026-11-07","amount":0.10,"description":"Coffee"}`,
		},
		{
			name: "invalid date",
			body: `{"date":"2026-02-30","amount":"0.10","description":"Coffee"}`,
		},
		{
			name: "zero amount",
			body: `{"date":"2026-11-07","amount":"0.00","description":"Coffee"}`,
		},
		{
			name: "unknown field",
			body: `{"date":"2026-11-07","amount":"0.10","description":"Coffee","type":"income"}`,
		},
		{
			name: "multiple JSON values",
			body: `{"date":"2026-11-07","amount":"0.10","description":"Coffee"} {}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := request(handler, http.MethodPost, "/transactions", test.body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if body["error"] == "" || body["message"] == "" {
				t.Fatalf("error response missing required fields: %#v", body)
			}
		})
	}
}

func TestGetTransactionsFiltersAndSortsNewestFirst(t *testing.T) {
	store := finance.NewStore()
	transactions := []finance.Transaction{
		{Date: "2026-04-02", Amount: -100, Category: "food", Description: "Coffee"},
		{Date: "2026-04-10", Amount: -200, Category: "food", Description: "Coffee shop"},
		{Date: "2026-04-11", Amount: -300, Category: "groceries", Description: "Groceries"},
	}
	for _, transaction := range transactions {
		if _, err := store.AddTransaction(transaction); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}
	handler := newHandler(&appState{store: store})

	response := request(handler, http.MethodGet, "/transactions", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var all []finance.Transaction
	if err := json.Unmarshal(response.Body.Bytes(), &all); err != nil {
		t.Fatalf("decode transactions: %v", err)
	}
	if len(all) != 3 || all[0].ID != 3 || all[1].ID != 2 || all[2].ID != 1 {
		t.Fatalf("transactions are not newest first: %#v", all)
	}

	response = request(handler, http.MethodGet, "/transactions?from=2026-04-05&to=2026-04-30&category=FOOD&q=COFFEE", "")
	if response.Code != http.StatusOK {
		t.Fatalf("filtered status = %d, want %d", response.Code, http.StatusOK)
	}
	var filtered []finance.Transaction
	if err := json.Unmarshal(response.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("decode filtered transactions: %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != 2 {
		t.Fatalf("filtered transactions = %#v, want only ID 2", filtered)
	}
}

func TestGetTransactionsRejectsInvalidDateRanges(t *testing.T) {
	handler := testHandler(t)
	for _, path := range []string{
		"/transactions?from=2026-02-30",
		"/transactions?to=not-a-date",
		"/transactions?from=2026-04-10&to=2026-04-01",
	} {
		response := request(handler, http.MethodGet, path, "")
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d", path, response.Code, http.StatusBadRequest)
		}
	}
}

func TestImportTransactionsContinuesAfterMalformedRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	handler := newHandler(&appState{store: finance.NewStore(path)})
	response := request(handler, http.MethodPost, "/transactions/import", `{"csv":"date,amount,description\n2026-10-01,-0,10,coffee\n2026-13-45,xx,broken\n2026-10-03,-0.20,\"tea, green\""}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}

	var result struct {
		Imported int                       `json:"imported"`
		Rejected []finance.ImportRejection `json:"rejected"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import response: %v", err)
	}
	if result.Imported != 2 {
		t.Fatalf("imported = %d, want 2", result.Imported)
	}
	if len(result.Rejected) != 1 || result.Rejected[0].Line != 3 || result.Rejected[0].Reason == "" {
		t.Fatalf("rejected = %#v, want malformed row at line 3 with reason", result.Rejected)
	}

	loaded := finance.NewStore(path).ListTransactions()
	if len(loaded) != 2 || loaded[0].ID != 1 || loaded[1].ID != 2 {
		t.Fatalf("persisted transactions = %#v, want two server-assigned IDs", loaded)
	}
	if loaded[0].Amount != -10 || loaded[1].Description != "tea, green" {
		t.Fatalf("unexpected imported transactions: %#v", loaded)
	}
}

func TestImportTransactionsRejectsInvalidJSON(t *testing.T) {
	handler := testHandler(t)
	for _, input := range []string{`{"csv":`, `{"csv":null}`, `{}`} {
		response := request(handler, http.MethodPost, "/transactions/import", input)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want %d: %s", input, response.Code, http.StatusBadRequest, response.Body)
		}
		var body map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode error response: %v", err)
		}
		if body["error"] == "" || body["message"] == "" {
			t.Errorf("error response missing required fields: %#v", body)
		}
	}
}

func TestImportingSameCSVAgainCreatesAdditionalTransactions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	store := finance.NewStore(path)
	handler := newHandler(&appState{store: store})
	body := `{"csv":"date,amount,description\n2026-10-01,-1.00,Coffee"}`

	for i := 0; i < 2; i++ {
		response := request(handler, http.MethodPost, "/transactions/import", body)
		if response.Code != http.StatusOK {
			t.Fatalf("import %d status = %d, want %d: %s", i+1, response.Code, http.StatusOK, response.Body)
		}
	}
	if got := len(finance.NewStore(path).ListTransactions()); got != 2 {
		t.Fatalf("reimported CSV produced %d transactions, want 2", got)
	}
}

func TestCommonRoutesAndResetContract(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	store := finance.NewStore(path)
	if _, err := store.AddTransaction(finance.Transaction{
		Amount:      -100,
		Category:    "food",
		Description: "Lunch",
		Date:        "2026-11-07",
	}); err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}
	handler := newHandler(&appState{store: store})

	health := request(handler, http.MethodGet, "/health", "")
	if health.Code != http.StatusOK {
		t.Fatalf("/health status = %d, want %d", health.Code, http.StatusOK)
	}
	var healthBody struct {
		Status        string `json:"status"`
		UptimeSeconds int    `json:"uptime_seconds"`
	}
	if err := json.Unmarshal(health.Body.Bytes(), &healthBody); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if healthBody.Status != "ok" || healthBody.UptimeSeconds < 0 {
		t.Fatalf("unexpected health response: %#v", healthBody)
	}

	versionResponse := request(handler, http.MethodGet, "/version", "")
	var versionBody map[string]string
	if err := json.Unmarshal(versionResponse.Body.Bytes(), &versionBody); err != nil {
		t.Fatalf("decode version response: %v", err)
	}
	for _, field := range []string{"app", "version", "commit", "built_at"} {
		if versionBody[field] == "" {
			t.Errorf("/version is missing %q: %#v", field, versionBody)
		}
	}

	root := request(handler, http.MethodGet, "/", "")
	for _, text := range []string{versionBody["app"], studentName, studentGroup, "Project 2", projectTitle} {
		if !strings.Contains(root.Body.String(), text) {
			t.Errorf("/ is missing %q", text)
		}
	}

	reset := request(handler, http.MethodPost, "/reset", "")
	if reset.Code != http.StatusNoContent || reset.Body.Len() != 0 {
		t.Fatalf("/reset = (%d, %q), want 204 with no body", reset.Code, reset.Body.String())
	}
	if loaded := finance.NewStore(path); len(loaded.ListTransactions()) != 0 {
		t.Fatalf("/reset left persisted transactions: %#v", loaded.ListTransactions())
	}
}
