package server

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

// newProxy builds the shared reverse proxy that streams Icecast mounts to
// clients. The target host is fixed (internal Icecast); the per-request mount
// path is set by handleStream before the request reaches the proxy.
func newProxy(target *url.URL) *httputil.ReverseProxy {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   100,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	}
	return &httputil.ReverseProxy{
		Transport: transport,
		// FlushInterval -1 flushes every write immediately, which is required for
		// an unbounded live audio stream (no buffering latency, no Content-Length).
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			// Keep the path set by handleStream; only retarget scheme/host.
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host
			pr.Out.Host = target.Host
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("stream proxy error (%s): %v", r.URL.Path, err)
			http.Error(w, "stream unavailable", http.StatusBadGateway)
		},
	}
}

// handleStream proxies GET /stream/{cat} to the internal Icecast mount /{cat}.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	mount := r.PathValue("cat")
	if !validMount(mount) {
		http.NotFound(w, r)
		return
	}
	if _, ok := s.lookup(mount); !ok {
		http.NotFound(w, r)
		return
	}
	// Point the request at the Icecast mountpoint; the proxy's Rewrite fills in
	// scheme/host. The client's request context is propagated, so an upstream
	// Icecast connection is closed (freeing the listener slot) when the client
	// disconnects.
	r.URL.Path = "/" + mount
	r.URL.RawPath = ""
	s.proxy.ServeHTTP(w, r)
}
