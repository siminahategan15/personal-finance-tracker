package finance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Money int64

func ParseMoney(value string) (Money, error) {
	negative := strings.HasPrefix(value, "-")
	unsigned := value
	if negative {
		unsigned = value[1:]
	}

	parts := strings.Split(unsigned, ".")
	if len(parts) != 2 || parts[0] == "" || len(parts[1]) != 2 {
		return 0, errors.New("amount must be a decimal string with exactly two fractional digits")
	}
	for _, part := range parts {
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return 0, errors.New("amount must contain only decimal digits")
			}
		}
	}

	cents := parts[0] + parts[1]
	if negative {
		cents = "-" + cents
	}
	valueInCents, err := strconv.ParseInt(cents, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount is outside the supported range: %w", err)
	}
	return Money(valueInCents), nil
}

func (m Money) String() string {
	value := int64(m)
	sign := ""
	var magnitude uint64
	if value < 0 {
		sign = "-"
		magnitude = uint64(-(value + 1)) + 1
	} else {
		magnitude = uint64(value)
	}
	return fmt.Sprintf("%s%d.%02d", sign, magnitude/100, magnitude%100)
}

func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

func (m *Money) UnmarshalJSON(data []byte) error {
	if m == nil {
		return errors.New("cannot unmarshal amount into a nil Money")
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("amount must be a decimal string: %w", err)
	}
	parsed, err := ParseMoney(value)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

type Transaction struct {
	ID          int64     `json:"id"`
	Amount      Money     `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        string    `json:"date"`
	CreatedAt   time.Time `json:"created_at"`
}

type Summary struct {
	Month         string           `json:"month"`
	TotalIncome   Money            `json:"total_income"`
	TotalExpenses Money            `json:"total_expenses"`
	Net           Money            `json:"net"`
	Categories    map[string]Money `json:"categories"`
}

type Store struct {
	mu           sync.Mutex
	transactions []Transaction
	rules        []Rule
	budgets      map[string]Budget
	filePath     string
	nextID       int64
}

func NewStore(paths ...string) *Store {
	filePath := ""
	if len(paths) > 0 && paths[0] != "" {
		filePath = paths[0]
	}
	store := &Store{filePath: filePath, nextID: 1}
	if filePath == "" {
		return store
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		panic(err)
	}
	if err := store.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(err)
	}
	return store
}

func (s *Store) Load() error {
	if s.filePath == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	var transactions []Transaction
	if len(data) > 0 {
		if err := json.Unmarshal(data, &transactions); err != nil {
			return err
		}
	}

	nextID := int64(1)
	seenIDs := make(map[int64]struct{}, len(transactions))
	for _, tx := range transactions {
		if tx.ID < 1 {
			return fmt.Errorf("transaction ID must be positive: %d", tx.ID)
		}
		if _, exists := seenIDs[tx.ID]; exists {
			return fmt.Errorf("duplicate transaction ID: %d", tx.ID)
		}
		seenIDs[tx.ID] = struct{}{}
		if tx.ID >= nextID {
			if tx.ID == int64(^uint64(0)>>1) {
				nextID = 0
				break
			}
			nextID = tx.ID + 1
		}
	}

	s.transactions = transactions
	s.nextID = nextID
	return nil
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if s.filePath == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.transactions, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".transactions-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, s.filePath)
}

func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	transactions, rules, budgets, nextID := s.transactions, s.rules, s.budgets, s.nextID
	s.transactions = nil
	s.rules = nil
	s.budgets = nil
	s.nextID = 1
	if err := s.saveLocked(); err != nil {
		s.transactions, s.rules, s.budgets, s.nextID = transactions, rules, budgets, nextID
		return err
	}
	return nil
}

func (s *Store) ListTransactions() []Transaction {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Transaction, len(s.transactions))
	copy(out, s.transactions)
	return out
}

func (s *Store) GetTransaction(id int64) (Transaction, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, tx := range s.transactions {
		if tx.ID == id {
			return tx, true
		}
	}
	return Transaction{}, false
}

func (s *Store) DeleteTransaction(id int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, tx := range s.transactions {
		if tx.ID == id {
			transactions := append([]Transaction(nil), s.transactions...)
			s.transactions = append(s.transactions[:i], s.transactions[i+1:]...)
			if err := s.saveLocked(); err != nil {
				s.transactions = transactions
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) AddTransaction(tx Transaction) (Transaction, error) {
	if tx.Amount == 0 {
		return Transaction{}, errors.New("amount must not be zero")
	}
	tx.Category = strings.TrimSpace(tx.Category)
	if strings.TrimSpace(tx.Description) == "" {
		return Transaction{}, errors.New("description is required")
	}
	if strings.TrimSpace(tx.Date) == "" {
		tx.Date = time.Now().Format("2006-01-02")
	}
	if tx.CreatedAt.IsZero() {
		tx.CreatedAt = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(tx.Category) == "" {
		tx.Category = categorize(tx.Description, s.rules)
	}
	if s.nextID <= 0 {
		return Transaction{}, errors.New("transaction ID space is exhausted")
	}
	tx.ID = s.nextID
	s.nextID++
	s.transactions = append(s.transactions, tx)
	if err := s.saveLocked(); err != nil {
		s.transactions = s.transactions[:len(s.transactions)-1]
		s.nextID = tx.ID
		return Transaction{}, err
	}
	return tx, nil
}

func (s *Store) Summary(month string) Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return summarize(s.transactions, month, "")
}

func (s *Store) SummaryWithCategory(month, category string) Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return summarize(s.transactions, month, category)
}

func summarize(transactions []Transaction, month, category string) Summary {
	summary := Summary{Month: month, Categories: map[string]Money{}}
	for _, tx := range transactions {
		if month != "" && !strings.HasPrefix(tx.Date, month) {
			continue
		}
		if category != "" && !strings.EqualFold(tx.Category, category) {
			continue
		}
		if tx.Amount > 0 {
			summary.TotalIncome += tx.Amount
		} else {
			summary.TotalExpenses += tx.Amount
		}
		summary.Categories[tx.Category] += tx.Amount
	}
	summary.Net = summary.TotalIncome + summary.TotalExpenses
	return summary
}

func (s *Store) Categories() []string {
	seen := map[string]struct{}{}
	items := make([]string, 0)
	for _, tx := range s.ListTransactions() {
		if _, ok := seen[tx.Category]; ok {
			continue
		}
		seen[tx.Category] = struct{}{}
		items = append(items, tx.Category)
	}
	sort.Strings(items)
	return items
}
