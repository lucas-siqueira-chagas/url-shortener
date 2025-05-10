package shortener

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EN-US: Store backed by Postgres through a pgx connection pool.
// PT-BR: Store em Postgres, usando um pool de conexões do pgx.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// EN-US: Arbitrary key for the advisory lock that serializes migrations across replicas.
// PT-BR: Chave arbitrária do advisory lock que impede réplicas de migrarem ao mesmo tempo.
const migrationLockKey = 74_726_501

// EN-US: Schema statements; each one is safe to run again.
// PT-BR: Comandos do schema; cada um pode rodar de novo sem problema.
var schema = []string{
	`CREATE TABLE IF NOT EXISTS links (
		code       TEXT PRIMARY KEY,
		url        TEXT NOT NULL,
		clicks     BIGINT NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	`CREATE INDEX IF NOT EXISTS links_top_idx ON links (clicks DESC, created_at DESC)`,
}

// EN-US: Creates the schema. During a rollout several pods start together, so a lock keeps
// only one of them migrating at a time.
// PT-BR: Cria o schema. Num rollout vários pods sobem juntos, então um lock deixa só um
// deles migrar por vez.
func (s *PostgresStore) Migrate(ctx context.Context) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("advisory lock: %w", err)
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLockKey) //nolint:errcheck

	for _, statement := range schema {
		if _, err := conn.Exec(ctx, statement); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) Create(ctx context.Context, code, url string) (Link, error) {
	link := Link{Code: code, URL: url}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO links (code, url) VALUES ($1, $2) RETURNING created_at`,
		code, url,
	).Scan(&link.CreatedAt)
	// EN-US: 23505 = unique_violation: the random code already exists.
	// PT-BR: 23505 = unique_violation: o código aleatório já existe.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Link{}, ErrCodeTaken
	}
	if err != nil {
		return Link{}, fmt.Errorf("insert link: %w", err)
	}
	return link, nil
}

// EN-US: One statement reads the URL and counts the click, so concurrent clicks are not lost.
// PT-BR: Um único comando lê a URL e conta o clique, para cliques simultâneos não se perderem.
func (s *PostgresStore) Resolve(ctx context.Context, code string) (string, error) {
	var url string
	err := s.pool.QueryRow(ctx,
		`UPDATE links SET clicks = clicks + 1 WHERE code = $1 RETURNING url`, code,
	).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve link: %w", err)
	}
	return url, nil
}

func (s *PostgresStore) Get(ctx context.Context, code string) (Link, error) {
	var link Link
	err := s.pool.QueryRow(ctx,
		`SELECT code, url, clicks, created_at FROM links WHERE code = $1`, code,
	).Scan(&link.Code, &link.URL, &link.Clicks, &link.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("get link: %w", err)
	}
	return link, nil
}

func (s *PostgresStore) Top(ctx context.Context, limit int) ([]Link, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT code, url, clicks, created_at FROM links
		 ORDER BY clicks DESC, created_at DESC LIMIT $1`, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("top links: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Link])
	if err != nil {
		return nil, fmt.Errorf("top links: %w", err)
	}
	return links, nil
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}
