# Personal Finance Tracker Architecture

## The shape

The service uses Go's `net/http` router. A request is matched to a handler in
`main.go`, which validates the input and calls the finance store. The store
assigns transaction IDs, applies the first matching description rule when no
category was supplied, and updates the in-memory state. Transaction changes
are written to a JSON file before a successful response is returned. The
monthly report reads the transactions and in-memory category budgets, then
returns exact totals and categories over budget.

## The data

Transactions have an integer ID, a signed amount, a category, a description,
and a date. Amounts are stored as signed 64-bit integer cents: income is
positive and spending is negative. The API encodes amounts as decimal strings
with exactly two fractional digits, so calculations do not use floating-point
arithmetic.

Transactions are stored in memory while the service runs and persisted to
`data/transactions.json`. They survive a process restart as long as that file is
kept. The Docker image does not configure a persistent volume, so removing its
container can discard the file unless a volume is mounted. Categorisation rules
and monthly budgets are currently held only in memory. Restarting the process
or calling `POST /reset` clears those settings; reset also clears transactions
and their persisted file contents.

## Three decisions

1. I used Go's built-in `net/http` router instead of adding a web framework. It
   keeps the service small and avoids an extra dependency.
2. I chose a JSON file for transaction persistence because it keeps this
   version easy to run and inspect.
3. I store money as integer cents rather than `float64`. This makes values such
   as `0.10 + 0.20` exact and keeps the monthly totals reliable.

## What is not built yet

All features in the project requirements are implemented: manual transaction
entry, CSV import with a line number and reason for each rejected row,
user-defined category rules applied in order, category budgets with
over-budget reporting, exact monthly reports, and transaction filtering by
date range, category, and description text.

Importing the same CSV more than once creates additional transactions. This
behavior is documented and covered by tests.
