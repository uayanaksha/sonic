package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// statusResponse mirrors the parts of Icecast's /status-json.xsl we care about.
// The "source" field is an array when several mounts are live but a single
// object when only one is, so it is decoded from a raw message.
type statusResponse struct {
	Icestats struct {
		Source json.RawMessage `json:"source"`
	} `json:"icestats"`
}

type sourceInfo struct {
	ListenURL string `json:"listenurl"`
	Title     string `json:"title"`
}

// parseSources decodes Icecast's "source" value, which may be a single object
// or an array of objects.
func parseSources(raw []byte) []sourceInfo {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []sourceInfo
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	var one sourceInfo
	if err := json.Unmarshal(raw, &one); err == nil {
		return []sourceInfo{one}
	}
	return nil
}

// nowPlaying returns the current track title reported by Icecast for the given
// mount, or "" if unavailable (Icecast down, no metadata yet, etc.).
func (s *Server) nowPlaying(mount string) string {
	resp, err := s.statusClient.Get(s.statusURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	var st statusResponse
	if err := json.Unmarshal(body, &st); err != nil {
		return ""
	}
	want := "/" + mount
	for _, src := range parseSources(st.Icestats.Source) {
		if u, err := url.Parse(src.ListenURL); err == nil && u.Path == want {
			return strings.TrimSpace(src.Title)
		}
	}
	return ""
}

// handleNow serves GET /now/{cat} as JSON: {"title": "..."}.
func (s *Server) handleNow(w http.ResponseWriter, r *http.Request) {
	mount := r.PathValue("cat")
	if !validMount(mount) {
		http.NotFound(w, r)
		return
	}
	if _, ok := s.lookup(mount); !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"title": s.nowPlaying(mount)})
}
