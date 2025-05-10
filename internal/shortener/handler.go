package shortener

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

// EN-US: Request limits.
// PT-BR: Limites das requisições.
const (
	maxURLLength    = 2048
	maxBodyBytes    = 4 << 10
	defaultTopLimit = 10
	maxTopLimit     = 100
	createAttempts  = 5
)

// EN-US: The web page is embedded in the binary; the image needs no other files.
// PT-BR: A página web fica embutida no binário; a imagem não precisa de outros arquivos.
//
//go:embed web/index.html
var webFiles embed.FS

var indexTemplate = template.Must(template.ParseFS(webFiles, "web/index.html"))

// EN-US: HTTP server: API, redirects, web page and health checks.
// PT-BR: Servidor HTTP: API, redirecionamentos, página web e health checks.
type Server struct {
	store   Store
	version string
	log     *slog.Logger
	ready   atomic.Bool
}

func NewServer(store Store, version string, log *slog.Logger) *Server {
	return &Server{store: store, version: version, log: log}
}

// EN-US: Marks the server ready once the database schema exists.
// PT-BR: Marca o servidor como pronto quando o schema do banco já existe.
func (s *Server) SetReady(ready bool) { s.ready.Store(ready) }

// EN-US: Routes (Go 1.22+ patterns with method and wildcards).
// PT-BR: Rotas (padrões do Go 1.22+ com método e curingas).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /api/links", s.createLink)
	mux.HandleFunc("GET /api/links", s.topLinks)
	mux.HandleFunc("GET /api/links/{code}", s.getLink)
	mux.HandleFunc("GET /r/{code}", s.redirect)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /version", s.versionInfo)
	return s.middleware(mux)
}

// ---------------------------------------------------------------------------
// EN-US: Handlers.
// PT-BR: Handlers.
// ---------------------------------------------------------------------------

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTemplate.Execute(w, map[string]string{"Version": s.version}); err != nil {
		s.log.Error("render index", "error", err)
	}
}

// EN-US: POST /api/links {"url": "..."} -> 201 with the new code and short URL.
// PT-BR: POST /api/links {"url": "..."} -> 201 com o código novo e a URL curta.
func (s *Server) createLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo JSON inválido")
		return
	}
	if msg := validateURL(body.URL); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	// EN-US: A collision is very unlikely, but a new code is drawn a few times if it happens.
	// PT-BR: Uma colisão é muito improvável, mas se acontecer um código novo é sorteado algumas vezes.
	for range createAttempts {
		code, err := newCode()
		if err != nil {
			s.serverError(w, "generate code", err)
			return
		}
		link, err := s.store.Create(r.Context(), code, body.URL)
		if errors.Is(err, ErrCodeTaken) {
			continue
		}
		if err != nil {
			s.serverError(w, "create link", err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"code":       link.Code,
			"url":        link.URL,
			"short_url":  shortURL(r, link.Code),
			"created_at": link.CreatedAt,
		})
		return
	}
	s.serverError(w, "create link", errors.New("no free code after retries"))
}

// EN-US: GET /api/links?limit=N -> most clicked links.
// PT-BR: GET /api/links?limit=N -> links mais clicados.
func (s *Server) topLinks(w http.ResponseWriter, r *http.Request) {
	limit := defaultTopLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxTopLimit {
			writeError(w, http.StatusBadRequest, "limit deve ser um número entre 1 e 100")
			return
		}
		limit = n
	}
	links, err := s.store.Top(r.Context(), limit)
	if err != nil {
		s.serverError(w, "top links", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": links})
}

// EN-US: GET /api/links/{code} -> one link and its click count.
// PT-BR: GET /api/links/{code} -> um link e o número de cliques.
func (s *Server) getLink(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !validCode.MatchString(code) {
		writeError(w, http.StatusNotFound, "link não encontrado")
		return
	}
	link, err := s.store.Get(r.Context(), code)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "link não encontrado")
		return
	}
	if err != nil {
		s.serverError(w, "get link", err)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

// EN-US: GET /r/{code} -> 302 to the target URL, counting the click.
// PT-BR: GET /r/{code} -> 302 para a URL de destino, contando o clique.
func (s *Server) redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !validCode.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	target, err := s.store.Resolve(r.Context(), code)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "resolve link", err)
		return
	}
	// EN-US: No caching, otherwise browsers skip the server and the click is not counted.
	// PT-BR: Sem cache, senão o navegador pula o servidor e o clique não é contado.
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

// EN-US: Liveness: the process answers. It does not check the database, so a database outage
// does not make Kubernetes restart every pod.
// PT-BR: Liveness: o processo responde. Não consulta o banco, para uma queda do banco não
// fazer o Kubernetes reiniciar todos os pods.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// EN-US: Readiness: schema ready and database reachable; otherwise the pod gets no traffic.
// PT-BR: Readiness: schema pronto e banco acessível; se não, o pod não recebe tráfego.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if !s.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "starting"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("readiness: database unreachable", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "database unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// EN-US: Shows which version answered; handy to watch the canary split traffic.
// PT-BR: Mostra qual versão respondeu; útil para ver o canary dividindo o tráfego.
func (s *Server) versionInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": s.version})
}

// ---------------------------------------------------------------------------
// EN-US: Middleware and helpers.
// PT-BR: Middleware e funções auxiliares.
// ---------------------------------------------------------------------------

// EN-US: Adds the version header, recovers from panics and logs every request except probes.
// PT-BR: Adiciona o header de versão, se recupera de panics e registra cada requisição, menos as probes.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		rec.Header().Set("X-App-Version", s.version)

		defer func() {
			if p := recover(); p != nil {
				s.log.Error("panic", "panic", p, "path", r.URL.Path)
				http.Error(rec, "internal server error", http.StatusInternalServerError)
			}
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				return
			}
			s.log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// EN-US: Only absolute http(s) URLs with a host, up to 2048 characters.
// PT-BR: Somente URLs http(s) absolutas, com host, de até 2048 caracteres.
func validateURL(raw string) string {
	if raw == "" {
		return "informe a url"
	}
	if len(raw) > maxURLLength {
		return "url muito longa (máximo 2048 caracteres)"
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "url inválida: use um endereço http:// ou https:// completo"
	}
	return ""
}

// EN-US: Builds the public short URL. Behind the ALB and Traefik the original scheme comes in
// X-Forwarded-Proto and the Host header is kept.
// PT-BR: Monta a URL curta pública. Atrás do ALB e do Traefik o esquema original chega em
// X-Forwarded-Proto e o header Host é mantido.
func shortURL(r *http.Request, code string) string {
	scheme := "http"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" || r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/r/" + code
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// EN-US: Logs the real error and returns a generic message to the client.
// PT-BR: Registra o erro real e devolve uma mensagem genérica ao cliente.
func (s *Server) serverError(w http.ResponseWriter, op string, err error) {
	s.log.Error(op, "error", err)
	writeError(w, http.StatusInternalServerError, "erro interno")
}
