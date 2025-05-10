package shortener

import (
	"context"
	"errors"
	"time"
)

// EN-US: A short link and how many times it was opened.
// PT-BR: Um link curto e quantas vezes ele foi aberto.
type Link struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	Clicks    int64     `json:"clicks"`
	CreatedAt time.Time `json:"created_at"`
}

// EN-US: Errors every Store implementation returns, so the handlers can map them to HTTP codes.
// PT-BR: Erros que toda implementação de Store devolve, para os handlers virarem códigos HTTP.
var (
	ErrNotFound  = errors.New("link not found")
	ErrCodeTaken = errors.New("code already in use")
)

// EN-US: Storage used by the handlers: Postgres in the cluster, memory in tests and local runs.
// PT-BR: Armazenamento usado pelos handlers: Postgres no cluster, memória nos testes e em execução local.
type Store interface {
	// EN-US: Saves a new link; returns ErrCodeTaken if the code already exists.
	// PT-BR: Salva um link novo; devolve ErrCodeTaken se o código já existir.
	Create(ctx context.Context, code, url string) (Link, error)
	// EN-US: Returns the target URL and counts one click.
	// PT-BR: Devolve a URL de destino e conta um clique.
	Resolve(ctx context.Context, code string) (string, error)
	Get(ctx context.Context, code string) (Link, error)
	// EN-US: Most clicked links first.
	// PT-BR: Links mais clicados primeiro.
	Top(ctx context.Context, limit int) ([]Link, error)
	Ping(ctx context.Context) error
}
