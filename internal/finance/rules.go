package finance

import (
	"errors"
	"strings"
)

type Rule struct {
	Match    string `json:"match"`
	Category string `json:"category"`
}

func (s *Store) SetRules(rules []Rule) error {
	normalized := make([]Rule, len(rules))
	for i, rule := range rules {
		rule.Match = strings.TrimSpace(rule.Match)
		rule.Category = strings.TrimSpace(rule.Category)
		if rule.Match == "" {
			return errors.New("rule match is required")
		}
		if rule.Category == "" {
			return errors.New("rule category is required")
		}
		normalized[i] = rule
	}

	s.mu.Lock()
	s.rules = normalized
	s.mu.Unlock()
	return nil
}

func (s *Store) Rules() []Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	rules := make([]Rule, len(s.rules))
	copy(rules, s.rules)
	return rules
}

func categorize(description string, rules []Rule) string {
	for _, rule := range rules {
		if strings.Contains(strings.ToLower(description), strings.ToLower(rule.Match)) {
			return rule.Category
		}
	}
	return "uncategorised"
}
