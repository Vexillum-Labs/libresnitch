package statistics

import "sync/atomic"

type Stats struct {
	total   atomic.Uint64
	allowed atomic.Uint64
	denied  atomic.Uint64
}

func New() *Stats {
	return &Stats{}
}

func (s *Stats) RecordAllowed() {
	s.total.Add(1)
	s.allowed.Add(1)
}

func (s *Stats) RecordDenied() {
	s.total.Add(1)
	s.denied.Add(1)
}

func (s *Stats) Total() uint64   { return s.total.Load() }
func (s *Stats) Allowed() uint64 { return s.allowed.Load() }
func (s *Stats) Denied() uint64  { return s.denied.Load() }
