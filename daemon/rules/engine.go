package rules

import (
	"sync"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

type Duration int

const (
	DurationOnce Duration = iota
	DurationSession
	DurationAlways
)

type Operator int

const (
	OpSimple Operator = iota
	OpRegexp
	OpNetwork
	OpList
)

type Rule struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Enabled  bool     `json:"enabled"`
	Action   string   `json:"action"`
	Duration Duration `json:"duration"`
	Operator Operator `json:"operator"`
	Operand  string   `json:"operand"`
}

type Engine struct {
	mu    sync.RWMutex
	rules map[string]*Rule
}

func NewEngine() *Engine {
	return &Engine{
		rules: make(map[string]*Rule),
	}
}

func (e *Engine) Match(conn *core.Connection) *Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// TODO: Implement rule matching logic
	return nil
}

func (e *Engine) Add(r *Rule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules[r.ID] = r
}

func (e *Engine) Remove(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.rules, id)
}

func (e *Engine) All() []*Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	out := make([]*Rule, 0, len(e.rules))
	for _, r := range e.rules {
		out = append(out, r)
	}
	return out
}
