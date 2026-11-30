package api

import (
	"io"
	"net"
	"net/http"
)

func (s *Server) oncallRelay(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !loopbackIP(host) {
		writeError(w, http.StatusForbidden, "on-call relay is loopback-only")
		return
	}
	if s.oncall == nil {
		writeError(w, http.StatusServiceUnavailable, "on-call relay is not configured")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil || len(body) == 0 {
		writeError(w, http.StatusBadRequest, "alert payload is required")
		return
	}
	if err := s.oncall.Deliver(r.Context(), body); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "journaled"})
}

func loopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
