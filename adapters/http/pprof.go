package http

import (
	nethttp "net/http"
	"net/http/pprof"
	"time"
)

// NewPprofServer builds the runtime profiling server: the standard
// net/http/pprof endpoints on a dedicated listener, separate from the API.
//
// Two reasons it is its own server rather than a route group on the Fiber app:
// the profiling endpoints must stay reachable when the API's worker pool is
// saturated (which is exactly when a profile is worth taking), and keeping them
// off the API port means they are not exposed by whatever routes the API.
//
// Handlers are registered on a private mux. Importing net/http/pprof also
// populates http.DefaultServeMux from its init, which cannot be prevented — but
// nothing in this process ever serves DefaultServeMux, so that registration
// stays inert and the endpoints are reachable only on this listener.
//
// Profiling is opt-in: main only calls this when PPROF_ADDR is set.
func NewPprofServer(addr string) *nethttp.Server {
	mux := nethttp.NewServeMux()
	// Index also serves the named profiles (/heap, /goroutine, /allocs, ...).
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	return &nethttp.Server{
		Addr:    addr,
		Handler: mux,
		// No write timeout on purpose: /profile and /trace stream for as long as
		// the caller's ?seconds= asks. The read-header timeout is still bounded
		// so an idle connection cannot hold a slot open indefinitely.
		ReadHeaderTimeout: 10 * time.Second,
	}
}
