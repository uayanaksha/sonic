// Package server implements the public HTTP front door: an index of categories,
// a per-category player page, and a streaming reverse proxy to the internal
// Icecast mounts.
package server

import (
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync"
	"time"

	"sonic/internal/catalog"
	"sonic/internal/config"
	"sonic/web"
)

// cacheTTL bounds how long a discovered category snapshot is reused before the
// music volume is re-scanned. Keeps request handling off the filesystem while
// still picking up newly-added categories within a few seconds.
const cacheTTL = 15 * time.Second

// Server holds the parsed templates, the shared Icecast proxy, and a TTL-cached
// snapshot of the discovered categories.
type Server struct {
	cfg   config.Config
	tmpl  *template.Template
	proxy *httputil.ReverseProxy

	statusURL    string       // Icecast status-json.xsl endpoint
	statusClient *http.Client // short-timeout client for now-playing polls

	mu      sync.RWMutex
	cats    []catalog.Category
	byMount map[string]catalog.Category
	expires time.Time
}

// New builds a Server from the given configuration.
func New(cfg config.Config) (*Server, error) {
	tmpl, err := template.ParseFS(web.Files, "templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	host := net.JoinHostPort(cfg.IcecastHost, strconv.Itoa(cfg.IcecastPort))
	target := &url.URL{Scheme: "http", Host: host}
	statusURL := (&url.URL{Scheme: "http", Host: host, Path: "/status-json.xsl"}).String()
	return &Server{
		cfg:          cfg,
		tmpl:         tmpl,
		proxy:        newProxy(target),
		statusURL:    statusURL,
		statusClient: &http.Client{Timeout: 3 * time.Second},
	}, nil
}

// Handler returns the root HTTP handler with all routes registered.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /now/{cat}", s.handleNow)
	mux.HandleFunc("GET /stream/{cat}", s.handleStream)
	mux.HandleFunc("GET /{cat}", s.handleCategory)

	if staticFS, err := fs.Sub(web.Files, "static"); err == nil {
		mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	}
	return logRequests(mux)
}

// categories returns the cached category list, refreshing it if the TTL expired.
func (s *Server) categories() []catalog.Category {
	s.mu.RLock()
	fresh := s.cats != nil && time.Now().Before(s.expires)
	cats := s.cats
	s.mu.RUnlock()
	if fresh {
		return cats
	}
	return s.refresh()
}

// refresh re-scans the music volume and updates the cached snapshot. On error it
// keeps serving the previous snapshot (which may be nil on first call).
func (s *Server) refresh() []catalog.Category {
	cats, err := catalog.Discover(s.cfg.MusicDir)
	if err != nil {
		log.Printf("catalog discovery failed: %v", err)
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.cats
	}
	byMount := make(map[string]catalog.Category, len(cats))
	for _, c := range cats {
		byMount[c.Mount] = c
	}
	s.mu.Lock()
	s.cats = cats
	s.byMount = byMount
	s.expires = time.Now().Add(cacheTTL)
	s.mu.Unlock()
	return cats
}

// lookup resolves a mount slug against the (refreshed) discovered set.
func (s *Server) lookup(mount string) (catalog.Category, bool) {
	s.categories() // ensure the snapshot is fresh
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.byMount[mount]
	return c, ok
}

// logRequests logs one line per incoming request.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
