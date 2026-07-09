package webui

import "net/http"

// Server.registerVLLMMonitorRoutes registers remote vLLM host monitoring routes.
func (s *Server) registerVLLMMonitorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/vllm/monitor/status", s.handleVLLMMonitorStatus)
}
