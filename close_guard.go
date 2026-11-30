package main

import (
	"github.com/google/uuid"
	"sync"
)

// Repeated X clicks reuse the request; stale confirmations cannot exit.
type closeGuard struct {
	mu       sync.Mutex
	pending  string
	approved bool
}

func (g *closeGuard) request(hasWork bool) (bool, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.approved || !hasWork {
		return false, ""
	}
	if g.pending == "" {
		g.pending = uuid.NewString()
	}
	return true, g.pending
}
func (g *closeGuard) dismiss(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if token == g.pending {
		g.pending = ""
	}
}
func (g *closeGuard) approve(token string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if token == "" || token != g.pending || g.approved {
		return false
	}
	g.pending = ""
	g.approved = true
	return true
}
