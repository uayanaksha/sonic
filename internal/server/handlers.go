package server

import (
	"log"
	"net/http"

	"sonic/internal/catalog"
)

type indexData struct {
	Categories []catalog.Category
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	s.render(w, "index.html.tmpl", indexData{Categories: s.categories()})
}

type categoryData struct {
	Name      string
	Mount     string
	StreamURL string
}

func (s *Server) handleCategory(w http.ResponseWriter, r *http.Request) {
	mount := r.PathValue("cat")
	if !validMount(mount) {
		http.NotFound(w, r)
		return
	}
	cat, ok := s.lookup(mount)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "category.html.tmpl", categoryData{
		Name:      cat.Name,
		Mount:     cat.Mount,
		StreamURL: "/stream/" + cat.Mount,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
	}
}

// validMount reports whether s is a well-formed mount slug. It mirrors the
// character set produced by catalog.MountName and rejects path-traversal input
// (`/`, `\`, `..`, NUL) as defense-in-depth on top of the allowlist lookup.
func validMount(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			continue
		}
		return false
	}
	return true
}
