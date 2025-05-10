package shortener

import (
	"context"
	"sort"
	"sync"
	"time"
)

// EN-US: In-memory Store for tests and local runs (STORAGE=memory). Data is lost on restart.
// PT-BR: Store em memória para testes e execução local (STORAGE=memory). Os dados somem ao reiniciar.
type MemoryStore struct {
	mu    sync.Mutex
	links map[string]*Link
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{links: map[string]*Link{}}
}

func (m *MemoryStore) Create(_ context.Context, code, url string) (Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.links[code]; exists {
		return Link{}, ErrCodeTaken
	}
	link := &Link{Code: code, URL: url, CreatedAt: time.Now().UTC()}
	m.links[code] = link
	return *link, nil
}

func (m *MemoryStore) Resolve(_ context.Context, code string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	link, ok := m.links[code]
	if !ok {
		return "", ErrNotFound
	}
	link.Clicks++
	return link.URL, nil
}

func (m *MemoryStore) Get(_ context.Context, code string) (Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	link, ok := m.links[code]
	if !ok {
		return Link{}, ErrNotFound
	}
	return *link, nil
}

// EN-US: Same order as Postgres: clicks, then newest first.
// PT-BR: Mesma ordem do Postgres: cliques e, depois, os mais novos primeiro.
func (m *MemoryStore) Top(_ context.Context, limit int) ([]Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	links := make([]Link, 0, len(m.links))
	for _, link := range m.links {
		links = append(links, *link)
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].Clicks != links[j].Clicks {
			return links[i].Clicks > links[j].Clicks
		}
		return links[i].CreatedAt.After(links[j].CreatedAt)
	})
	if len(links) > limit {
		links = links[:limit]
	}
	return links, nil
}

func (m *MemoryStore) Ping(context.Context) error { return nil }
