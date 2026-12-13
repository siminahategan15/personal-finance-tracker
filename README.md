# Personal Finance Tracker

A Go-based personal finance tracker service built as a small HTTP API for recording income and expenses, calculating totals and reviewing monthly summaries.

## Features

- Add income and expense transactions with exact decimal amounts
- List and view individual transactions
- Delete transactions
- Import CSV transactions while reporting invalid rows
- Review totals and net balance by month
- Filter transactions by date range, category and description text
- Persist to a JSON file on disk
- Docker-ready deployment

## Run locally

```bash
go run .
```

Then open:

- http://localhost:8080/
- http://localhost:8080/health
- http://localhost:8080/version

## Example API calls

```bash
curl -X POST http://localhost:8080/transactions \
  -H 'Content-Type: application/json' \
  -d '{"amount":"2500.00","category":"salary","description":"Monthly pay","date":"2026-11-01"}'

curl -X POST http://localhost:8080/transactions/import \
  -H 'Content-Type: application/json' \
  -d '{"csv":"date,amount,description\n2026-11-01,2500.00,Monthly pay\n2026-11-02,-12.50,Lunch"}'

curl http://localhost:8080/summary?month=2026-11
```

CSV imports accept a `date,amount,description` header (or rows in that order
without a header). Amounts may use a decimal point or decimal comma; dates are
normalized to `YYYY-MM-DD`. The import response reports the number of imported
rows and the line number and reason for each rejected row. Imports are not
deduplicated: CSV rows have no stable transaction identifier, so importing the
same file again creates another transaction for each valid row.
