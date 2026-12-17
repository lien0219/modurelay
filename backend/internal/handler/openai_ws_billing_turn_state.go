package handler

import "sync"

// openAIWSBillingTurnState hands values from the frame reader to the relay
// callbacks. Take and detach transfer ownership exactly once; callers run
// any balance cleanup outside the lock. A new attempt can reuse the zero map.
type openAIWSBillingTurnState[T any] struct {
	mu     sync.Mutex
	byTurn map[int]T
}

func (s *openAIWSBillingTurnState[T]) store(turn int, value T) {
	s.mu.Lock()
	if s.byTurn == nil {
		s.byTurn = make(map[int]T)
	}
	s.byTurn[turn] = value
	s.mu.Unlock()
}

func (s *openAIWSBillingTurnState[T]) take(turn int) (T, bool) {
	s.mu.Lock()
	value, found := s.byTurn[turn]
	delete(s.byTurn, turn)
	s.mu.Unlock()
	return value, found
}

func (s *openAIWSBillingTurnState[T]) detach() map[int]T {
	s.mu.Lock()
	values := s.byTurn
	s.byTurn = nil
	s.mu.Unlock()
	return values
}
