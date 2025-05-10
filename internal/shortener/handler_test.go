package shortener

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// EN-US: Test server with in-memory storage, already marked ready.
// PT-BR: Servidor de teste com armazenamento em memória, já marcado como pronto.
func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	server := NewServer(NewMemoryStore(), "test-version", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.SetReady(true)
	return server, server.Handler()
}

func do(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "short.example"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.NewDecoder(rec.Body).Decode(&value); err != nil {
		t.Fatalf("decode response: %v (body %q)", err, rec.Body.String())
	}
	return value
}

func createLink(t *testing.T, handler http.Handler, target string) string {
	t.Helper()
	rec := do(t, handler, "POST", "/api/links", `{"url":"`+target+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}
	return decode[map[string]string](t, rec)["code"]
}

// EN-US: Full flow: create, redirect (counts a click), read the stats.
// PT-BR: Fluxo completo: criar, redirecionar (conta um clique) e ler as estatísticas.
func TestCreateRedirectAndStats(t *testing.T) {
	_, handler := newTestServer(t)

	rec := do(t, handler, "POST", "/api/links", `{"url":"https://example.com/a/long/path?q=1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	created := decode[map[string]string](t, rec)
	if len(created["code"]) != codeLength {
		t.Fatalf("code %q should have %d characters", created["code"], codeLength)
	}
	if want := "http://short.example/r/" + created["code"]; created["short_url"] != want {
		t.Fatalf("short_url = %q, want %q", created["short_url"], want)
	}

	for range 2 {
		rec = do(t, handler, "GET", "/r/"+created["code"], "")
		if rec.Code != http.StatusFound {
			t.Fatalf("redirect status %d", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "https://example.com/a/long/path?q=1" {
			t.Fatalf("Location = %q", got)
		}
	}

	rec = do(t, handler, "GET", "/api/links/"+created["code"], "")
	if link := decode[Link](t, rec); link.Clicks != 2 {
		t.Fatalf("clicks = %d, want 2", link.Clicks)
	}
}

// EN-US: Bad input is rejected with 400.
// PT-BR: Entradas inválidas são recusadas com 400.
func TestCreateRejectsInvalidInput(t *testing.T) {
	_, handler := newTestServer(t)
	cases := map[string]string{
		"not json":     `not json`,
		"empty url":    `{"url":""}`,
		"relative url": `{"url":"/just/a/path"}`,
		"other scheme": `{"url":"javascript:alert(1)"}`,
		"ftp scheme":   `{"url":"ftp://example.com/file"}`,
		"too long":     `{"url":"https://example.com/` + strings.Repeat("a", maxURLLength) + `"}`,
		"body too big": `{"url":"https://example.com/","pad":"` + strings.Repeat("a", maxBodyBytes) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if rec := do(t, handler, "POST", "/api/links", body); rec.Code != http.StatusBadRequest {
				t.Fatalf("status %d, want 400 (body %s)", rec.Code, rec.Body)
			}
		})
	}
}

// EN-US: Unknown or malformed codes return 404.
// PT-BR: Códigos inexistentes ou malformados devolvem 404.
func TestUnknownCodes(t *testing.T) {
	_, handler := newTestServer(t)
	for _, path := range []string{"/r/doesNotExist", "/r/bad-code!", "/api/links/doesNotExist", "/api/links/bad.code"} {
		if rec := do(t, handler, "GET", path, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status %d, want 404", path, rec.Code)
		}
	}
}

// EN-US: Ranking is ordered by clicks and honors the limit.
// PT-BR: O ranking é ordenado por cliques e respeita o limite.
func TestTopLinks(t *testing.T) {
	_, handler := newTestServer(t)
	low := createLink(t, handler, "https://example.com/low")
	high := createLink(t, handler, "https://example.com/high")
	for range 3 {
		do(t, handler, "GET", "/r/"+high, "")
	}
	do(t, handler, "GET", "/r/"+low, "")

	rec := do(t, handler, "GET", "/api/links?limit=1", "")
	top := decode[struct{ Links []Link }](t, rec).Links
	if len(top) != 1 || top[0].Code != high || top[0].Clicks != 3 {
		t.Fatalf("top = %+v, want only %s with 3 clicks", top, high)
	}

	for _, limit := range []string{"0", "101", "abc"} {
		if rec := do(t, handler, "GET", "/api/links?limit="+limit, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("limit=%s: status %d, want 400", limit, rec.Code)
		}
	}
}

// EN-US: Probes, version endpoint, version header and web page.
// PT-BR: Probes, endpoint de versão, header de versão e página web.
func TestProbesVersionAndPage(t *testing.T) {
	server, handler := newTestServer(t)

	server.SetReady(false)
	if rec := do(t, handler, "GET", "/readyz", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz before ready: %d, want 503", rec.Code)
	}
	if rec := do(t, handler, "GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatalf("healthz: %d, want 200", rec.Code)
	}
	server.SetReady(true)
	if rec := do(t, handler, "GET", "/readyz", ""); rec.Code != http.StatusOK {
		t.Fatalf("readyz after ready: %d, want 200", rec.Code)
	}

	rec := do(t, handler, "GET", "/version", "")
	if decode[map[string]string](t, rec)["version"] != "test-version" {
		t.Fatalf("unexpected /version body")
	}
	if rec.Header().Get("X-App-Version") != "test-version" {
		t.Fatalf("missing X-App-Version header")
	}

	rec = do(t, handler, "GET", "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "test-version") {
		t.Fatalf("index: status %d, version missing from page", rec.Code)
	}
	if rec := do(t, handler, "GET", "/unknown", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("/unknown: %d, want 404", rec.Code)
	}
}
