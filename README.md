# Personal Finance Tracker

A Go-based personal finance tracker service built as a small HTTP API for recording income and expenses, calculating totals and reviewing monthly summaries.

## Container image

The published image is available from GitHub Container Registry:

- Package page: https://github.com/siminahategan15/personal-finance-tracker/pkgs/container/personal-finance-tracker
- Image: `ghcr.io/siminahategan15/personal-finance-tracker:latest`

```bash
docker pull ghcr.io/siminahategan15/personal-finance-tracker:latest
docker run --rm -p 8080:8080 ghcr.io/siminahategan15/personal-finance-tracker:latest
```

## Features

- Add income and expense transactions with exact decimal amounts
- Categorise transactions with ordered, user-defined description rules
- Set monthly budgets per category and report when spending exceeds them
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

curl -X PUT http://localhost:8080/rules \
  -H 'Content-Type: application/json' \
  -d '{"rules":[{"match":"coffee","category":"food"},{"match":"bus","category":"transport"}]}'

curl -X PUT http://localhost:8080/budgets \
  -H 'Content-Type: application/json' \
  -d '{"category":"food","monthly_limit":"300.00"}'

curl "http://localhost:8080/reports/monthly?month=2026-11"
```

CSV imports accept a `date,amount,description` header (or rows in that order
without a header). Amounts may use a decimal point or decimal comma; dates are
normalized to `YYYY-MM-DD`. The import response reports the number of imported
rows and the line number and reason for each rejected row. Imports are not
deduplicated: CSV rows have no stable transaction identifier, so importing the
same file again creates another transaction for each valid row.

Rules match case-insensitive substrings in transaction descriptions. The first
matching rule wins. Transactions with an explicit category keep it; transactions
without one use the matching rule or `uncategorised` when no rule matches.
The monthly report returns exact decimal-string totals, expense totals by
category, and categories whose spending is greater than their budget. Budgets
and rules are held in memory; they are cleared by `POST /reset` or when the
service restarts.
