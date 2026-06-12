package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sonic/internal/config"
)

// newTestServer builds a Server whose music dir has a single "rock" station and
// whose Icecast target points at the given fake upstream URL.
func newTestServer(t *testing.T, upstream string) *Server {
	t.Helper()
	music := t.TempDir()
	if err := os.MkdirAll(filepath.Join(music, "rock"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(music, "rock", "a.mp3"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	srv, err := New(config.Config{
		MusicDir:    music,
		ListenAddr:  ":0",
		IcecastHost: u.Hostname(),
		IcecastPort: port,
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestIndexListsStations(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `href="/rock"`) {
		t.Fatalf("index missing rock link:\n%s", rec.Body.String())
	}
}

func TestCategoryPage(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/rock", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `src="/stream/rock"`) {
		t.Fatalf("category page missing stream src:\n%s", rec.Body.String())
	}
}

func TestUnknownCategory404(t *testing.T) {
	srv := newTestServer(t, "http://127.0.0.1:1")
	for _, path := range []string{"/nope", "/stream/nope", "/STREAM", "/favicon.ico"} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, rec.Code)
		}
	}
}

func TestStreamProxiesUpstream(t *testing.T) {
	// Fake Icecast emitting audio bytes on the rock mount.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rock" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "ID3-audio-bytes")
	}))
	defer upstream.Close()

	srv := newTestServer(t, upstream.URL)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/stream/rock", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("content-type %q, want audio/mpeg", ct)
	}
	if rec.Body.String() != "ID3-audio-bytes" {
		t.Fatalf("body %q", rec.Body.String())
	}
}

func TestNowPlaying(t *testing.T) {
	// status-json.xsl with several mounts (array form).
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status-json.xsl" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"icestats":{"source":[
			{"listenurl":"http://localhost:8000/jazz","title":"Other"},
			{"listenurl":"http://localhost:8000/rock","title":"Artist - Song"}
		]}}`)
	}))
	defer upstream.Close()

	srv := newTestServer(t, upstream.URL)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/now/rock", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Artist - Song") {
		t.Fatalf("now body = %q, want title", rec.Body.String())
	}

	// Unknown category -> 404.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/now/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("now/nope status %d, want 404", rec.Code)
	}
}

func TestParseSources(t *testing.T) {
	// Single-source object form (not an array).
	one := parseSources([]byte(`{"listenurl":"http://h/rock","title":"X"}`))
	if len(one) != 1 || one[0].Title != "X" {
		t.Fatalf("object form: %+v", one)
	}
	// Array form.
	many := parseSources([]byte(`[{"listenurl":"http://h/a"},{"listenurl":"http://h/b"}]`))
	if len(many) != 2 {
		t.Fatalf("array form: %+v", many)
	}
	// Missing / null.
	if got := parseSources([]byte(`null`)); got != nil {
		t.Fatalf("null form: %+v", got)
	}
}

func TestStreamBadGatewayWhenUpstreamDown(t *testing.T) {
	// Port 1 refuses connections -> proxy should report 502.
	srv := newTestServer(t, "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/stream/rock", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", rec.Code)
	}
}
