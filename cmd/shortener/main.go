// EN-US: URL shortener: HTTP API, redirects and web page, backed by Postgres.
// PT-BR: Encurtador de links: API HTTP, redirecionamentos e página web, com Postgres.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lucas-siqueira-chagas/url-shortener/internal/shortener"
)

// EN-US: Set at build time with -ldflags "-X main.version=..." (the Git commit in the pipeline).
// PT-BR: Definida no build com -ldflags "-X main.version=..." (o commit do Git na pipeline).
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// EN-US: SIGTERM (sent by Kubernetes) cancels the context and starts the graceful shutdown.
	// PT-BR: O SIGTERM (enviado pelo Kubernetes) cancela o contexto e inicia o desligamento gracioso.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// EN-US: STORAGE=memory runs without a database (local tests); the default is Postgres.
	// PT-BR: STORAGE=memory roda sem banco (testes locais); o padrão é Postgres.
	var store shortener.Store
	var migrate func(context.Context) error
	if os.Getenv("STORAGE") == "memory" {
		log.Warn("using in-memory storage; data is lost on restart")
		store = shortener.NewMemoryStore()
		migrate = func(context.Context) error { return nil }
	} else {
		// EN-US: An empty connection string makes pgx read PGHOST, PGUSER, PGPASSWORD, PGDATABASE...
		// PT-BR: Uma connection string vazia faz o pgx ler PGHOST, PGUSER, PGPASSWORD, PGDATABASE...
		pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			return err
		}
		defer pool.Close()
		postgres := shortener.NewPostgresStore(pool)
		store, migrate = postgres, postgres.Migrate
	}

	server := shortener.NewServer(store, version, log)
	httpServer := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// EN-US: The server starts right away; readiness only passes after the schema is ready.
	// PT-BR: O servidor sobe na hora; a readiness só passa depois que o schema estiver pronto.
	go migrateUntilReady(ctx, log, migrate, server)

	errs := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", httpServer.Addr, "version", version)
		errs <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	// EN-US: The preStop hook already gave the load balancer time to stop sending traffic;
	// now finish the requests in flight.
	// PT-BR: O hook preStop já deu tempo para o balanceador parar de mandar tráfego;
	// agora termina as requisições em andamento.
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// EN-US: Retries the migration with backoff: Postgres may start after the app.
// PT-BR: Tenta a migração de novo com espera crescente: o Postgres pode subir depois da aplicação.
func migrateUntilReady(ctx context.Context, log *slog.Logger, migrate func(context.Context) error, server *shortener.Server) {
	delay := time.Second
	for {
		attemptCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := migrate(attemptCtx)
		cancel()
		if err == nil {
			log.Info("database ready")
			server.SetReady(true)
			return
		}
		log.Warn("database not ready, retrying", "error", err, "retry_in", delay.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
