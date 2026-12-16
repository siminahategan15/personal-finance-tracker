package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"atad-project/internal/finance"
	"atad-project/internal/version"
)

var started = time.Now()

type appState struct {
	store *finance.Store
}

type createTransactionRequest struct {
	Date        string        `json:"date"`
	Amount      finance.Money `json:"amount"`
	Description string        `json:"description"`
	Category    string        `json:"category"`
}

type importTransactionsRequest struct {
	CSV *string `json:"csv"`
}

type importTransactionsResponse struct {
	Imported int                       `json:"imported"`
	Rejected []finance.ImportRejection `json:"rejected"`
}

type rulesRequest struct {
	Rules *[]finance.Rule `json:"rules"`
}

type budgetRequest struct {
	Category     *string        `json:"category"`
	MonthlyLimit *finance.Money `json:"monthly_limit"`
}

const (
	studentName   = "Hategan Simina"
	studentGroup  = "dmwd"
	projectTitle  = "Personal Finance Tracker"
	projectNumber = 2
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	for _, a := range os.Args[1:] {
		if a == "--version" || a == "-v" {
			return version.WriteJSON(os.Stdout)
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	store := finance.NewStore("data/transactions.json")
	state := &appState{store: store}

	srv := &http.Server{Addr: ":8080", Handler: newHandler(state), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "commit", version.Current().Commit)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func newHandler(state *appState) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = version.WriteJSON(w)
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         "ok",
			"uptime_seconds": int(time.Since(started).Seconds()),
		})
	})

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8">
<title>%s</title><body>
<h1>%s</h1>
<p>%s, group %s</p>
<p>Project %d: %s</p>
</body></html>`,
			html.EscapeString(version.Current().App),
			html.EscapeString(version.Current().App),
			html.EscapeString(studentName),
			html.EscapeString(studentGroup),
			projectNumber,
			html.EscapeString(projectTitle),
		)
	})

	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		if err := state.store.Reset(); err != nil {
			writeError(w, http.StatusInternalServerError, "storage_error", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("PUT /rules", func(w http.ResponseWriter, r *http.Request) {
		var input rulesRequest
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if input.Rules == nil {
			writeError(w, http.StatusBadRequest, "invalid_rules", "rules must be an array")
			return
		}
		if err := state.store.SetRules(*input.Rules); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string][]finance.Rule{"rules": state.store.Rules()})
	})

	mux.HandleFunc("PUT /budgets", func(w http.ResponseWriter, r *http.Request) {
		var input budgetRequest
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if input.Category == nil || input.MonthlyLimit == nil {
			writeError(w, http.StatusBadRequest, "invalid_budget", "category and monthly_limit are required")
			return
		}
		budget, err := state.store.SetBudget(*input.Category, *input.MonthlyLimit)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_budget", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, budget)
	})

	mux.HandleFunc("GET /transactions", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		from, to := query.Get("from"), query.Get("to")
		if from != "" && !validDate(from) {
			writeError(w, http.StatusBadRequest, "invalid_date", "from must be a valid date in YYYY-MM-DD format")
			return
		}
		if to != "" && !validDate(to) {
			writeError(w, http.StatusBadRequest, "invalid_date", "to must be a valid date in YYYY-MM-DD format")
			return
		}
		if from != "" && to != "" && from > to {
			writeError(w, http.StatusBadRequest, "invalid_date_range", "from must not be after to")
			return
		}

		category, search := query.Get("category"), strings.ToLower(query.Get("q"))
		items := state.store.ListTransactions()
		filtered := make([]finance.Transaction, 0, len(items))
		for _, tx := range items {
			if from != "" && tx.Date < from {
				continue
			}
			if to != "" && tx.Date > to {
				continue
			}
			if category != "" && !strings.EqualFold(tx.Category, category) {
				continue
			}
			if search != "" && !strings.Contains(strings.ToLower(tx.Description), search) {
				continue
			}
			filtered = append(filtered, tx)
		}
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].Date != filtered[j].Date {
				return filtered[i].Date > filtered[j].Date
			}
			if !filtered[i].CreatedAt.Equal(filtered[j].CreatedAt) {
				return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
			}
			return filtered[i].ID > filtered[j].ID
		})
		writeJSON(w, http.StatusOK, filtered)
	})

	mux.HandleFunc("POST /transactions/import", func(w http.ResponseWriter, r *http.Request) {
		var input importTransactionsRequest
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if input.CSV == nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "csv must be a string")
			return
		}

		transactions, rejected := finance.ParseCSV(*input.CSV)
		imported := 0
		for _, tx := range transactions {
			if _, err := state.store.AddTransaction(tx); err != nil {
				writeError(w, http.StatusInternalServerError, "storage_error", err.Error())
				return
			}
			imported++
		}
		writeJSON(w, http.StatusOK, importTransactionsResponse{
			Imported: imported,
			Rejected: rejected,
		})
	})

	mux.HandleFunc("POST /transactions", func(w http.ResponseWriter, r *http.Request) {
		var input createTransactionRequest
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if !validDate(input.Date) {
			writeError(w, http.StatusBadRequest, "invalid_transaction", "date must be a valid date in YYYY-MM-DD format")
			return
		}
		tx, err := state.store.AddTransaction(finance.Transaction{
			Amount:      input.Amount,
			Category:    input.Category,
			Description: input.Description,
			Date:        input.Date,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_transaction", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, tx)
	})

	mux.HandleFunc("GET /transactions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, "invalid_id", "transaction ID must be a positive integer")
			return
		}
		tx, ok := state.store.GetTransaction(id)
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "transaction not found")
			return
		}
		writeJSON(w, http.StatusOK, tx)
	})

	mux.HandleFunc("DELETE /transactions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, "invalid_id", "transaction ID must be a positive integer")
			return
		}
		deleted, err := state.store.DeleteTransaction(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "storage_error", err.Error())
			return
		}
		if !deleted {
			writeError(w, http.StatusNotFound, "not_found", "transaction not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /summary", func(w http.ResponseWriter, r *http.Request) {
		month := r.URL.Query().Get("month")
		category := r.URL.Query().Get("category")
		summary := state.store.Summary(month)
		if category != "" {
			summary = state.store.SummaryWithCategory(month, category)
		}
		writeJSON(w, http.StatusOK, summary)
	})

	mux.HandleFunc("GET /reports/monthly", func(w http.ResponseWriter, r *http.Request) {
		month := r.URL.Query().Get("month")
		if !finance.ValidReportMonth(month) {
			writeError(w, http.StatusBadRequest, "invalid_month", "month must be a valid month in YYYY-MM format")
			return
		}
		report, err := state.store.MonthlyReport(month)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "unprocessable", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, report)
	})

	mux.HandleFunc("GET /categories", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, state.store.Categories())
	})

	return mux
}

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}
		return err
	}
	return nil
}

func validDate(value string) bool {
	date, err := time.Parse("2006-01-02", value)
	return err == nil && date.Format("2006-01-02") == value
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
