// Package webui exposes the TasteCode interactive runtime through HTTP clients.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

const DefaultAddr = "127.0.0.1:8765"

// Config contains the runtime bridge and static session metadata shown by the web UI.
type Config struct {
	Submit          tui.BubbleREPLSubmit
	Model           string
	Provider        string
	ProviderHealth  string
	ProviderError   string
	SessionID       string
	AutosavePath    string
	PermissionMode  string
	Theme           string
	CWD             string
	BaseCommit      string
	ReasoningEffort string
	BroadCWDAllowed bool
	ContextUsed     uint32
	ContextMax      uint32
	WorkforceStatus func() *tui.BubbleREPLWorkforceEvent
	Addr            string
	Stdout          io.Writer
	OpenURL         func(string) error
}

// Serve starts the web UI HTTP server and blocks until the context is cancelled
// or the HTTP server exits.
func Serve(ctx context.Context, cfg Config) error {
	if cfg.Submit == nil {
		return fmt.Errorf("web ui requires submit handler")
	}
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		addr = DefaultAddr
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()

	server := &http.Server{
		Handler:           NewHandler(cfg),
		ReadHeaderTimeout: 15 * time.Second,
	}
	url := DisplayURL(listener.Addr().String())
	out := cfg.Stdout
	if out == nil {
		out = io.Discard
	}
	fmt.Fprintf(out, "TasteCode web UI\n  URL %s\n  Session %s\n", url, cfg.SessionID)
	if cfg.OpenURL != nil {
		if err := cfg.OpenURL(url); err != nil {
			fmt.Fprintf(out, "  Browser open failed: %v\n", err)
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-done:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

// DisplayURL converts a listener address into the URL users should open.
func DisplayURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
			return addr
		}
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// NewHandler returns an HTTP handler for the web UI and runtime API.
func NewHandler(cfg Config) http.Handler {
	server := &Server{
		cfg:       cfg,
		asks:      make(map[string]pendingAsk),
		terminals: make(map[string]*terminalSession),
	}
	server.createTerminalLocked("Terminal 1", cfg.CWD)
	mux := http.NewServeMux()
	mux.HandleFunc("/", server.handleIndex)
	mux.HandleFunc("/api/session", server.handleSession)
	mux.HandleFunc("/api/files", server.handleFiles)
	mux.HandleFunc("/api/chat-history", server.handleChatHistory)
	mux.HandleFunc("/api/sessions", server.handleSessions)
	mux.HandleFunc("/api/diff", server.handleDiff)
	mux.HandleFunc("/api/turn", server.handleTurn)
	mux.HandleFunc("/api/ask/", server.handleAsk)
	mux.HandleFunc("/api/terminals", server.handleTerminals)
	mux.HandleFunc("/api/terminals/", server.handleTerminalAction)
	return withRuntimeAPICORS(mux)
}

type Server struct {
	cfg       Config
	turnMu    sync.Mutex
	askMu     sync.Mutex
	nextAskID uint64
	asks      map[string]pendingAsk

	terminalMu     sync.Mutex
	nextTerminalID uint64
	terminals      map[string]*terminalSession
}

type pendingAsk struct {
	Reply chan<- string
}

type terminalSession struct {
	ID      string
	Name    string
	CWD     string
	History []terminalEventDTO
}

type sessionResponse struct {
	Model           string `json:"model"`
	Provider        string `json:"provider"`
	ProviderHealth  string `json:"providerHealth,omitempty"`
	ProviderError   string `json:"providerError,omitempty"`
	SessionID       string `json:"sessionId"`
	AutosavePath    string `json:"autosavePath,omitempty"`
	PermissionMode  string `json:"permissionMode,omitempty"`
	Theme           string `json:"theme,omitempty"`
	CWD             string `json:"cwd,omitempty"`
	BaseCommit      string `json:"baseCommit,omitempty"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
	BroadCWDAllowed bool   `json:"broadCwdAllowed,omitempty"`
	ContextUsed     uint32 `json:"contextUsed"`
	ContextMax      uint32 `json:"contextMax"`
}

type turnRequest struct {
	Input string `json:"input"`
}

type askRequest struct {
	Answer string `json:"answer"`
}

type fileTreeResponse struct {
	CWD  string       `json:"cwd"`
	Root fileEntryDTO `json:"root"`
}

type fileEntryDTO struct {
	Name     string         `json:"name"`
	Path     string         `json:"path"`
	IsDir    bool           `json:"isDir"`
	Size     int64          `json:"size,omitempty"`
	Modified string         `json:"modified,omitempty"`
	Children []fileEntryDTO `json:"children,omitempty"`
}

type sessionListResponse struct {
	Sessions []sessionDTO `json:"sessions"`
}

type sessionDTO struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Active   bool   `json:"active"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
}

type chatHistoryResponse struct {
	History []chatHistoryDTO `json:"history"`
}

type chatHistoryDTO struct {
	Title     string `json:"title"`
	Preview   string `json:"preview,omitempty"`
	Updated   string `json:"updated,omitempty"`
	TurnCount int    `json:"turnCount,omitempty"`
	Active    bool   `json:"active,omitempty"`
}

type diffResponse struct {
	Diff       string `json:"diff"`
	HasChanges bool   `json:"hasChanges"`
	Truncated  bool   `json:"truncated,omitempty"`
	Error      string `json:"error,omitempty"`
}

type terminalListResponse struct {
	Terminals []terminalDTO `json:"terminals"`
}

type terminalDTO struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	CWD     string             `json:"cwd"`
	History []terminalEventDTO `json:"history,omitempty"`
}

type terminalCreateRequest struct {
	Name string `json:"name"`
	CWD  string `json:"cwd"`
}

type terminalRunRequest struct {
	Command string `json:"command"`
}

type terminalEventDTO struct {
	Command    string `json:"command"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exitCode"`
	DurationMS int64  `json:"durationMs"`
	StartedAt  string `json:"startedAt"`
	Error      string `json:"error,omitempty"`
}

type streamEvent struct {
	Type         string           `json:"type"`
	Text         string           `json:"text,omitempty"`
	FinishReason string           `json:"finishReason,omitempty"`
	Tool         *toolDTO         `json:"tool,omitempty"`
	Ask          *askDTO          `json:"ask,omitempty"`
	Context      *contextDTO      `json:"context,omitempty"`
	TokenSpeed   *tokenSpeedDTO   `json:"tokenSpeed,omitempty"`
	Compaction   *compactionDTO   `json:"compaction,omitempty"`
	Workforce    *workforceDTO    `json:"workforce,omitempty"`
	Provider     *providerDTO     `json:"provider,omitempty"`
	Result       *submitResultDTO `json:"result,omitempty"`
	Error        string           `json:"error,omitempty"`
	DurationMS   int64            `json:"durationMs,omitempty"`
}

type toolDTO struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Input   string `json:"input,omitempty"`
	Output  string `json:"output,omitempty"`
	IsError bool   `json:"isError,omitempty"`
	Running bool   `json:"running,omitempty"`
}

type askDTO struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
}

type contextDTO struct {
	Used uint32 `json:"used"`
	Max  uint32 `json:"max"`
}

type tokenSpeedDTO struct {
	OutputTokens       uint32  `json:"outputTokens"`
	TokensPerSecond    float64 `json:"tokensPerSecond"`
	PromptProcessingMS int64   `json:"promptProcessingMs"`
	TimeToFirstTokenMS int64   `json:"timeToFirstTokenMs"`
	DecodeMS           int64   `json:"decodeMs"`
}

type compactionDTO struct {
	Reason              string `json:"reason,omitempty"`
	TaskKind            string `json:"taskKind,omitempty"`
	BackupID            string `json:"backupId,omitempty"`
	RemovedMessageCount int    `json:"removedMessageCount,omitempty"`
	BeforeTokens        int    `json:"beforeTokens,omitempty"`
	AfterTokens         int    `json:"afterTokens,omitempty"`
}

type workforceDTO struct {
	Source string                      `json:"source,omitempty"`
	Teams  []tui.BubbleREPLTeamStatus  `json:"teams,omitempty"`
	Agents []tui.BubbleREPLAgentStatus `json:"agents,omitempty"`
}

type providerDTO struct {
	Model          string `json:"model,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHealth string `json:"providerHealth,omitempty"`
	ProviderError  string `json:"providerError,omitempty"`
	ContextMax     uint32 `json:"contextMax,omitempty"`
}

type submitResultDTO struct {
	Output   string       `json:"output,omitempty"`
	Tools    []toolDTO    `json:"tools,omitempty"`
	Context  contextDTO   `json:"context"`
	Provider *providerDTO `json:"provider,omitempty"`
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = indexTemplate.Execute(w, nil)
}

func withRuntimeAPICORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{
		Model:           s.cfg.Model,
		Provider:        s.cfg.Provider,
		ProviderHealth:  s.cfg.ProviderHealth,
		ProviderError:   s.cfg.ProviderError,
		SessionID:       s.cfg.SessionID,
		AutosavePath:    s.cfg.AutosavePath,
		PermissionMode:  s.cfg.PermissionMode,
		Theme:           s.cfg.Theme,
		CWD:             s.cfg.CWD,
		BaseCommit:      s.cfg.BaseCommit,
		ReasoningEffort: s.cfg.ReasoningEffort,
		BroadCWDAllowed: s.cfg.BroadCWDAllowed,
		ContextUsed:     s.cfg.ContextUsed,
		ContextMax:      s.cfg.ContextMax,
	})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	depth := 2
	if raw := strings.TrimSpace(r.URL.Query().Get("depth")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "depth must be a non-negative integer"})
			return
		}
		depth = min(parsed, 5)
	}
	root := strings.TrimSpace(s.cfg.CWD)
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	entry, err := buildFileEntryTree(root, "", depth)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileTreeResponse{CWD: root, Root: entry})
}

func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := filepath.Join(strings.TrimSpace(s.cfg.CWD), ".tastecode", "sessions")
	history := make([]chatHistoryDTO, 0)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry == nil || entry.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil {
			return nil
		}
		item, ok := projectChatHistoryFromFile(path)
		if !ok {
			return nil
		}
		item.Active = path == s.cfg.AutosavePath
		item.Updated = info.ModTime().Format(time.RFC3339)
		history = append(history, item)
		return nil
	})
	sort.SliceStable(history, func(i, j int) bool {
		if history[i].Active != history[j].Active {
			return history[i].Active
		}
		return history[i].Updated > history[j].Updated
	})
	if len(history) > 80 {
		history = history[:80]
	}
	writeJSON(w, http.StatusOK, chatHistoryResponse{History: history})
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := filepath.Join(strings.TrimSpace(s.cfg.CWD), ".tastecode", "sessions")
	sessions := make([]sessionDTO, 0)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry == nil || entry.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(strings.TrimSpace(s.cfg.CWD), path)
		if relErr != nil {
			rel = path
		}
		id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		sessions = append(sessions, sessionDTO{
			ID:       id,
			Path:     filepath.ToSlash(rel),
			Active:   path == s.cfg.AutosavePath,
			Size:     info.Size(),
			Modified: info.ModTime().Format(time.RFC3339),
		})
		return nil
	})
	sort.SliceStable(sessions, func(i, j int) bool {
		if sessions[i].Active != sessions[j].Active {
			return sessions[i].Active
		}
		return sessions[i].Modified > sessions[j].Modified
	})
	writeJSON(w, http.StatusOK, sessionListResponse{Sessions: sessions})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	diff, truncated, err := workspaceGitDiff(r.Context(), s.cfg.CWD)
	resp := diffResponse{
		Diff:       diff,
		HasChanges: strings.TrimSpace(diff) != "",
		Truncated:  truncated,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTurn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.Submit == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "submit handler is not configured"})
		return
	}

	var req turnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	if strings.TrimSpace(req.Input) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "input is required"})
		return
	}
	if !s.turnMu.TryLock() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "another turn is already running"})
		return
	}
	defer s.turnMu.Unlock()

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	start := time.Now()
	encoder := json.NewEncoder(w)
	writer := &streamWriter{encoder: encoder, flusher: flusher}
	writer.Write(streamEvent{Type: "start"})

	result, err := s.cfg.Submit(r.Context(), req.Input, func(event tui.BubbleREPLStreamEvent) {
		for _, outbound := range s.convertStreamEvent(event) {
			writer.Write(outbound)
		}
	})
	if err != nil {
		writer.Write(streamEvent{
			Type:       "error",
			Error:      err.Error(),
			Result:     submitResultFromTUI(result),
			DurationMS: time.Since(start).Milliseconds(),
		})
		return
	}
	writer.Write(streamEvent{
		Type:       "done",
		Result:     submitResultFromTUI(result),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/ask/")
	if strings.TrimSpace(id) == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ask id is required"})
		return
	}
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}

	s.askMu.Lock()
	pending, ok := s.asks[id]
	if ok {
		delete(s.asks, id)
	}
	s.askMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ask prompt is no longer pending"})
		return
	}

	select {
	case pending.Reply <- req.Answer:
		writeJSON(w, http.StatusOK, map[string]string{"status": "answered"})
	case <-time.After(5 * time.Second):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "timed out sending answer"})
	}
}

func (s *Server) handleTerminals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, terminalListResponse{Terminals: s.terminalDTOs()})
	case http.MethodPost:
		var req terminalCreateRequest
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
		}
		s.terminalMu.Lock()
		terminal := s.createTerminalLocked(req.Name, req.CWD)
		s.terminalMu.Unlock()
		writeJSON(w, http.StatusCreated, terminalToDTO(terminal))
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

func (s *Server) handleTerminalAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/terminals/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "run" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	var req terminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	command := strings.TrimSpace(req.Command)
	if command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}

	s.terminalMu.Lock()
	terminal, ok := s.terminals[id]
	s.terminalMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "terminal not found"})
		return
	}
	event := runTerminalCommand(r.Context(), terminal.CWD, command)
	s.terminalMu.Lock()
	terminal.History = append(terminal.History, event)
	if len(terminal.History) > 200 {
		terminal.History = append([]terminalEventDTO(nil), terminal.History[len(terminal.History)-200:]...)
	}
	s.terminalMu.Unlock()
	writeJSON(w, http.StatusOK, event)
}

func (s *Server) terminalDTOs() []terminalDTO {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	terminals := make([]terminalDTO, 0, len(s.terminals))
	for _, terminal := range s.terminals {
		terminals = append(terminals, terminalToDTO(terminal))
	}
	sort.SliceStable(terminals, func(i, j int) bool {
		return terminals[i].ID < terminals[j].ID
	})
	return terminals
}

func (s *Server) createTerminalLocked(name string, cwd string) *terminalSession {
	s.nextTerminalID++
	id := fmt.Sprintf("term-%d", s.nextTerminalID)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("Terminal %d", s.nextTerminalID)
	}
	resolvedCWD := safeTerminalCWD(s.cfg.CWD, cwd)
	terminal := &terminalSession{ID: id, Name: name, CWD: resolvedCWD}
	s.terminals[id] = terminal
	return terminal
}

func (s *Server) convertStreamEvent(event tui.BubbleREPLStreamEvent) []streamEvent {
	events := make([]streamEvent, 0, 8)
	if event.Text != "" {
		events = append(events, streamEvent{Type: "text", Text: event.Text})
	}
	if event.FinishReason != "" {
		events = append(events, streamEvent{Type: "finish", FinishReason: event.FinishReason})
	}
	if event.Tool != nil {
		events = append(events, streamEvent{Type: "tool", Tool: toolFromTUI(*event.Tool)})
	}
	if event.Ask != nil {
		askID := s.registerAsk(event.Ask.Reply)
		events = append(events, streamEvent{Type: "ask", Ask: &askDTO{
			ID:       askID,
			Question: event.Ask.Question,
			Options:  append([]string(nil), event.Ask.Options...),
			Multiple: event.Ask.Multiple,
		}})
	}
	if event.ContextWindow != nil {
		events = append(events, streamEvent{Type: "context", Context: &contextDTO{
			Used: event.ContextWindow.Used,
			Max:  event.ContextWindow.Max,
		}})
	}
	if event.TokenSpeed != nil {
		events = append(events, streamEvent{Type: "token_speed", TokenSpeed: tokenSpeedFromTUI(*event.TokenSpeed)})
	}
	if event.Compaction != nil {
		events = append(events, streamEvent{Type: "compaction", Compaction: compactionFromTUI(*event.Compaction)})
	}
	if event.Workforce != nil {
		events = append(events, streamEvent{Type: "workforce", Workforce: workforceFromTUI(*event.Workforce)})
	}
	if event.Provider != nil {
		events = append(events, streamEvent{Type: "provider", Provider: providerFromTUI(event.Provider)})
	}
	return events
}

func (s *Server) registerAsk(reply chan<- string) string {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	s.nextAskID++
	id := fmt.Sprintf("ask-%d", s.nextAskID)
	s.asks[id] = pendingAsk{Reply: reply}
	return id
}

type streamWriter struct {
	mu      sync.Mutex
	encoder *json.Encoder
	flusher http.Flusher
}

func (w *streamWriter) Write(event streamEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.encoder.Encode(event); err != nil {
		return
	}
	w.flusher.Flush()
}

func submitResultFromTUI(result tui.BubbleREPLSubmitResult) *submitResultDTO {
	tools := make([]toolDTO, 0, len(result.Tools))
	for _, tool := range result.Tools {
		tools = append(tools, *toolFromTUI(tool))
	}
	return &submitResultDTO{
		Output: result.Output,
		Tools:  tools,
		Context: contextDTO{
			Used: result.ContextWindow.Used,
			Max:  result.ContextWindow.Max,
		},
		Provider: providerFromTUI(result.Provider),
	}
}

func toolFromTUI(tool tui.BubbleREPLToolBlock) *toolDTO {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		name = "tool"
	}
	return &toolDTO{
		ID:      tool.ToolUseID,
		Name:    name,
		Input:   tool.Input,
		Output:  tool.Output,
		IsError: tool.IsError,
		Running: tool.Running,
	}
}

func tokenSpeedFromTUI(speed tui.BubbleREPLTokenSpeed) *tokenSpeedDTO {
	return &tokenSpeedDTO{
		OutputTokens:       speed.OutputTokens,
		TokensPerSecond:    speed.TokensPerSecond,
		PromptProcessingMS: speed.PromptProcessingTime.Milliseconds(),
		TimeToFirstTokenMS: speed.TimeToFirstToken.Milliseconds(),
		DecodeMS:           speed.DecodeTime.Milliseconds(),
	}
}

func compactionFromTUI(event tui.BubbleREPLCompactionEvent) *compactionDTO {
	return &compactionDTO{
		Reason:              event.Reason,
		TaskKind:            event.TaskKind,
		BackupID:            event.BackupID,
		RemovedMessageCount: event.RemovedMessageCount,
		BeforeTokens:        event.BeforeTokens,
		AfterTokens:         event.AfterTokens,
	}
}

func workforceFromTUI(event tui.BubbleREPLWorkforceEvent) *workforceDTO {
	return &workforceDTO{
		Source: event.Source,
		Teams:  append([]tui.BubbleREPLTeamStatus(nil), event.Teams...),
		Agents: append([]tui.BubbleREPLAgentStatus(nil), event.Agents...),
	}
}

func providerFromTUI(provider *tui.BubbleREPLProviderInfo) *providerDTO {
	if provider == nil {
		return nil
	}
	return &providerDTO{
		Model:          provider.Model,
		Provider:       provider.Provider,
		ProviderHealth: provider.ProviderHealth,
		ProviderError:  provider.ProviderError,
		ContextMax:     provider.ContextMax,
	}
}

func projectChatHistoryFromFile(path string) (chatHistoryDTO, bool) {
	data, err := os.Open(path)
	if err != nil {
		return chatHistoryDTO{}, false
	}
	defer data.Close()

	decoder := json.NewDecoder(data)
	title := ""
	preview := ""
	turnCount := 0
	for {
		var row map[string]interface{}
		if err := decoder.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			break
		}
		if _stringFromAny(row["type"]) != "message" {
			continue
		}
		message, ok := row["message"].(map[string]interface{})
		if !ok || _stringFromAny(message["role"]) != "user" {
			continue
		}
		text := strings.TrimSpace(messageTextContent(message))
		if text == "" {
			continue
		}
		turnCount++
		if title == "" {
			title = compactHistoryText(text, 72)
		}
		preview = compactHistoryText(text, 140)
		if turnCount >= 200 {
			break
		}
	}
	if title == "" {
		return chatHistoryDTO{}, false
	}
	return chatHistoryDTO{
		Title:     title,
		Preview:   preview,
		TurnCount: turnCount,
	}, true
}

func messageTextContent(message map[string]interface{}) string {
	blocks, ok := message["blocks"].([]interface{})
	if !ok {
		return ""
	}
	var out strings.Builder
	for _, raw := range blocks {
		block, ok := raw.(map[string]interface{})
		if !ok || _stringFromAny(block["type"]) != "text" {
			continue
		}
		text := _stringFromAny(block["text"])
		if strings.TrimSpace(text) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(text)
	}
	return out.String()
}

func compactHistoryText(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	if limit <= 3 {
		return text[:limit]
	}
	return strings.TrimSpace(text[:limit-3]) + "..."
}

func _stringFromAny(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func buildFileEntryTree(root string, rel string, depth int) (fileEntryDTO, error) {
	root = filepath.Clean(root)
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil {
		return fileEntryDTO{}, err
	}
	name := info.Name()
	if rel == "" {
		name = filepath.Base(root)
	}
	entry := fileEntryDTO{
		Name:     name,
		Path:     filepath.ToSlash(rel),
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		Modified: info.ModTime().Format(time.RFC3339),
	}
	if !info.IsDir() || depth <= 0 {
		return entry, nil
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return entry, nil
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].IsDir() != children[j].IsDir() {
			return children[i].IsDir()
		}
		return strings.ToLower(children[i].Name()) < strings.ToLower(children[j].Name())
	})
	for _, child := range children {
		if shouldSkipFileTreeEntry(child.Name()) {
			continue
		}
		childRel := child.Name()
		if rel != "" {
			childRel = filepath.ToSlash(filepath.Join(filepath.FromSlash(rel), child.Name()))
		}
		childEntry, childErr := buildFileEntryTree(root, childRel, depth-1)
		if childErr != nil {
			continue
		}
		entry.Children = append(entry.Children, childEntry)
		if len(entry.Children) >= 200 {
			break
		}
	}
	return entry, nil
}

func shouldSkipFileTreeEntry(name string) bool {
	switch name {
	case ".git", ".dart_tool", "build", "node_modules", "target", ".idea", ".vscode", ".DS_Store":
		return true
	default:
		return false
	}
}

func workspaceGitDiff(ctx context.Context, cwd string) (string, bool, error) {
	if strings.TrimSpace(cwd) == "" {
		return "", false, fmt.Errorf("workspace cwd is not configured")
	}
	var out strings.Builder
	var firstErr error
	for _, part := range []struct {
		Title string
		Args  []string
	}{
		{Title: "Unstaged changes", Args: []string{"diff", "--no-ext-diff", "--"}},
		{Title: "Staged changes", Args: []string{"diff", "--cached", "--no-ext-diff", "--"}},
	} {
		cmd := exec.CommandContext(ctx, "git", part.Args...)
		cmd.Dir = cwd
		data, err := cmd.CombinedOutput()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", part.Title, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("## ")
		out.WriteString(part.Title)
		out.WriteString("\n")
		out.Write(data)
	}
	diff := out.String()
	const maxDiffBytes = 512 * 1024
	if len(diff) > maxDiffBytes {
		return diff[:maxDiffBytes] + "\n\n[diff truncated]\n", true, firstErr
	}
	return diff, false, firstErr
}

func terminalToDTO(terminal *terminalSession) terminalDTO {
	if terminal == nil {
		return terminalDTO{}
	}
	history := append([]terminalEventDTO(nil), terminal.History...)
	return terminalDTO{
		ID:      terminal.ID,
		Name:    terminal.Name,
		CWD:     terminal.CWD,
		History: history,
	}
}

func safeTerminalCWD(root string, requested string) string {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return root
	}
	if !filepath.IsAbs(requested) {
		requested = filepath.Join(root, requested)
	}
	requested = filepath.Clean(requested)
	rel, err := filepath.Rel(root, requested)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return root
	}
	if info, err := os.Stat(requested); err == nil && info.IsDir() {
		return requested
	}
	return root
}

func runTerminalCommand(ctx context.Context, cwd string, command string) terminalEventDTO {
	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.CommandContext(runCtx, shell, "-lc", command)
	cmd.Dir = cwd
	output, err := cmd.CombinedOutput()
	exitCode := 0
	errText := ""
	if err != nil {
		exitCode = 1
		errText = err.Error()
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	}
	if runCtx.Err() == context.DeadlineExceeded {
		errText = "command timed out"
		exitCode = 124
	}
	text := string(output)
	const maxTerminalOutputBytes = 256 * 1024
	if len(text) > maxTerminalOutputBytes {
		text = text[len(text)-maxTerminalOutputBytes:] + "\n[output truncated]\n"
	}
	return terminalEventDTO{
		Command:    command,
		Output:     text,
		ExitCode:   exitCode,
		DurationMS: time.Since(started).Milliseconds(),
		StartedAt:  started.Format(time.RFC3339),
		Error:      errText,
	}
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

var indexTemplate = template.Must(template.New("index").Parse(indexHTML))

const indexHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>TasteCode Web UI</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #151923;
      --panel: #202635;
      --panel-2: #283041;
      --line: #3b4352;
      --text: #f2f4f8;
      --muted: #a8b0c0;
      --yellow: #f0d35a;
      --blue: #7dd3fc;
      --green: #83d982;
      --red: #ff6b8a;
      --shadow: rgba(0, 0, 0, 0.22);
    }
    * { box-sizing: border-box; }
    html, body { height: 100%; }
    body {
      margin: 0;
      background: var(--bg);
      color: var(--text);
      font: 14px/1.45 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    }
    .app {
      min-height: 100%;
      display: grid;
      grid-template-rows: auto 1fr auto;
    }
    header {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 14px;
      align-items: center;
      padding: 14px 18px;
      background: #1b202d;
      border-bottom: 1px solid var(--line);
    }
    .brand {
      display: flex;
      gap: 12px;
      align-items: center;
      min-width: 0;
    }
    .mark {
      width: 34px;
      height: 34px;
      background: var(--yellow);
      box-shadow: 0 8px 18px var(--shadow);
      clip-path: polygon(0 0, 35% 0, 35% 25%, 65% 25%, 65% 0, 100% 0, 100% 100%, 70% 100%, 70% 70%, 30% 70%, 30% 100%, 0 100%);
      flex: none;
    }
    h1 {
      margin: 0;
      font-size: 16px;
      line-height: 1.1;
      letter-spacing: 0;
    }
    .meta {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      margin-top: 5px;
      color: var(--muted);
      min-width: 0;
    }
    .pill {
      border: 1px solid var(--line);
      background: #171c28;
      border-radius: 6px;
      padding: 3px 7px;
      white-space: nowrap;
    }
    .health.error { color: var(--red); border-color: rgba(255, 107, 138, 0.45); }
    .health.ok { color: var(--green); border-color: rgba(131, 217, 130, 0.45); }
    .ctx {
      min-width: 220px;
      text-align: right;
      color: var(--muted);
    }
    .bar {
      height: 8px;
      margin-top: 8px;
      border-radius: 999px;
      background: #11151f;
      overflow: hidden;
      border: 1px solid #2e3544;
    }
    .fill {
      height: 100%;
      width: 0%;
      background: var(--yellow);
      transition: width 160ms ease;
    }
    main {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 320px;
      min-height: 0;
    }
    .log {
      overflow: auto;
      padding: 18px;
    }
    .side {
      border-left: 1px solid var(--line);
      background: #171c28;
      overflow: auto;
      padding: 14px;
    }
    .side h2 {
      font-size: 12px;
      margin: 0 0 10px;
      color: var(--yellow);
      font-weight: 700;
      text-transform: uppercase;
    }
    .message {
      display: grid;
      grid-template-columns: 90px minmax(0, 1fr);
      gap: 12px;
      padding: 12px 0;
      border-bottom: 1px solid rgba(255, 255, 255, 0.06);
    }
    .role {
      color: var(--yellow);
      font-weight: 700;
      white-space: nowrap;
    }
    .message.user .role { color: var(--blue); }
    .content {
      min-width: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
    .assistant-text:empty::after {
      content: "Working...";
      color: var(--muted);
    }
    .tools {
      display: grid;
      gap: 8px;
      margin-top: 12px;
    }
    .tool {
      display: grid;
      gap: 4px;
      padding: 8px 10px;
      border-radius: 6px;
      background: rgba(240, 211, 90, 0.08);
      border: 1px solid rgba(240, 211, 90, 0.24);
    }
    .tool.done {
      background: rgba(168, 176, 192, 0.08);
      border-color: rgba(168, 176, 192, 0.18);
      color: var(--muted);
    }
    .tool.error {
      background: rgba(255, 107, 138, 0.12);
      border-color: rgba(255, 107, 138, 0.35);
      color: var(--red);
    }
    .tool-title {
      display: flex;
      justify-content: space-between;
      gap: 10px;
      font-weight: 700;
    }
    .tool-meta {
      color: var(--muted);
      overflow-wrap: anywhere;
    }
    .tool-output {
      max-height: 160px;
      overflow: auto;
      color: #d9e2f2;
      background: rgba(0, 0, 0, 0.18);
      padding: 8px;
      border-radius: 4px;
      white-space: pre-wrap;
    }
    .ask {
      margin-top: 12px;
      padding: 10px;
      border-radius: 6px;
      background: rgba(125, 211, 252, 0.08);
      border: 1px solid rgba(125, 211, 252, 0.28);
    }
    .ask-title { color: var(--blue); font-weight: 700; margin-bottom: 8px; }
    .ask-options {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
      margin-bottom: 8px;
    }
    button, input, textarea {
      font: inherit;
    }
    button {
      border: 1px solid var(--line);
      background: var(--panel-2);
      color: var(--text);
      border-radius: 6px;
      padding: 7px 10px;
      cursor: pointer;
    }
    button:hover { border-color: var(--yellow); }
    button.primary {
      background: var(--yellow);
      border-color: var(--yellow);
      color: #141821;
      font-weight: 700;
    }
    .composer {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 10px;
      padding: 12px 18px;
      border-top: 1px solid var(--line);
      background: #1b202d;
    }
    textarea {
      min-height: 44px;
      max-height: 160px;
      resize: vertical;
      color: var(--text);
      background: #11151f;
      border: 1px solid var(--line);
      border-radius: 6px;
      padding: 10px;
      outline: none;
    }
    textarea:focus { border-color: var(--yellow); }
    .status {
      color: var(--muted);
      align-self: center;
      margin-right: 6px;
    }
    .side-list {
      display: grid;
      gap: 8px;
    }
    .side-row {
      padding: 8px;
      border-radius: 6px;
      background: rgba(255, 255, 255, 0.04);
      color: var(--muted);
      overflow-wrap: anywhere;
    }
    .notice {
      color: var(--muted);
      padding: 10px 0;
    }
    @media (max-width: 900px) {
      header { grid-template-columns: 1fr; }
      .ctx { text-align: left; }
      main { grid-template-columns: 1fr; }
      .side { display: none; }
      .message { grid-template-columns: 1fr; gap: 6px; }
      .composer { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <div class="app">
    <header>
      <div class="brand">
        <div class="mark" aria-hidden="true"></div>
        <div>
          <h1>TasteCode Web UI</h1>
          <div class="meta">
            <span class="pill" id="provider">provider</span>
            <span class="pill" id="model">model</span>
            <span class="pill" id="session">session</span>
            <span class="pill" id="cwd">cwd</span>
          </div>
        </div>
      </div>
      <div class="ctx">
        <div id="ctx-label">ctx 0/0 0%</div>
        <div class="bar"><div class="fill" id="ctx-fill"></div></div>
      </div>
    </header>
    <main>
      <section class="log" id="log" aria-live="polite"></section>
      <aside class="side">
        <h2>Runtime</h2>
        <div class="side-list" id="runtime"></div>
        <h2 style="margin-top:16px">Tools</h2>
        <div class="side-list" id="tool-feed"><div class="notice">No tool calls yet.</div></div>
      </aside>
    </main>
    <form class="composer" id="composer">
      <textarea id="input" name="input" autocomplete="off" placeholder="Ask TasteCode or run a slash command"></textarea>
      <div style="display:flex; gap:8px; align-items:center;">
        <span class="status" id="status">ready</span>
        <button type="submit" class="primary">Send</button>
      </div>
    </form>
  </div>
	<script>
    const state = {
      session: null,
      busy: false,
      currentAssistant: null,
      tools: new Map()
    };
    const log = document.getElementById('log');
    const input = document.getElementById('input');
    const composer = document.getElementById('composer');
    const statusEl = document.getElementById('status');
    const toolFeed = document.getElementById('tool-feed');

    function text(id, value) {
      const el = document.getElementById(id);
      if (el) el.textContent = value || '';
    }

    function setStatus(value) {
      statusEl.textContent = value;
    }

    function updateContext(ctx) {
      if (!ctx) return;
      const max = Math.max(0, ctx.max || 0);
      const used = Math.max(0, ctx.used || 0);
      const pct = max > 0 ? Math.min(100, Math.round((used / max) * 100)) : 0;
      text('ctx-label', 'ctx ' + used + '/' + max + ' ' + pct + '%');
      document.getElementById('ctx-fill').style.width = pct + '%';
    }

    function renderSession(session) {
      state.session = session;
      text('provider', session.provider || 'provider');
      text('model', session.model || 'model');
      text('session', session.sessionId || 'session');
      text('cwd', session.cwd || '');
      updateContext({ used: session.contextUsed || 0, max: session.contextMax || 0 });
      const rows = [
        ['permission', session.permissionMode],
        ['reasoning', session.reasoningEffort],
        ['autosave', session.autosavePath],
        ['health', session.providerError || session.providerHealth]
      ];
      document.getElementById('runtime').innerHTML = rows
        .filter(([, value]) => value)
        .map(([name, value]) => '<div class="side-row"><strong>' + escapeHTML(name) + '</strong><br>' + escapeHTML(value) + '</div>')
        .join('');
    }

    function addMessage(role, content) {
      const entry = document.createElement('article');
      entry.className = 'message ' + role;
      const roleEl = document.createElement('div');
      roleEl.className = 'role';
      roleEl.textContent = role === 'user' ? 'User' : 'Assistant';
      const body = document.createElement('div');
      body.className = 'content';
      if (role === 'assistant') {
        const assistantText = document.createElement('div');
        assistantText.className = 'assistant-text';
        assistantText.textContent = content || '';
        const tools = document.createElement('div');
        tools.className = 'tools';
        body.appendChild(assistantText);
        body.appendChild(tools);
        entry.assistantText = assistantText;
        entry.tools = tools;
      } else {
        body.textContent = content;
      }
      entry.appendChild(roleEl);
      entry.appendChild(body);
      log.appendChild(entry);
      log.scrollTop = log.scrollHeight;
      return entry;
    }

    function appendAssistantText(value) {
      if (!state.currentAssistant) {
        state.currentAssistant = addMessage('assistant', '');
      }
      state.currentAssistant.assistantText.textContent += value;
      log.scrollTop = log.scrollHeight;
    }

    function toolLabel(tool) {
      const input = tool.input || '';
      const meta = summarizeToolInput(input);
      return meta ? tool.name + ' ' + meta : tool.name;
    }

    function summarizeToolInput(raw) {
      if (!raw) return '';
      try {
        const parsed = JSON.parse(raw);
        for (const key of ['file_path', 'path', 'cmd', 'command', 'query', 'url', 'pattern']) {
          if (parsed[key]) return String(parsed[key]);
        }
      } catch (_) {
      }
      return raw.replace(/\s+/g, ' ').slice(0, 96);
    }

    function renderTool(tool) {
      if (!state.currentAssistant) {
        state.currentAssistant = addMessage('assistant', '');
      }
      const id = tool.id || tool.name + '-' + state.tools.size;
      let el = state.tools.get(id);
      if (!el) {
        el = document.createElement('div');
        el.className = 'tool';
        el.innerHTML = '<div class="tool-title"><span></span><span></span></div><div class="tool-meta"></div>';
        state.currentAssistant.tools.appendChild(el);
        state.tools.set(id, el);
      }
      el.classList.toggle('done', !tool.running && !tool.isError);
      el.classList.toggle('error', !!tool.isError);
      el.querySelector('.tool-title span:first-child').textContent = toolLabel(tool);
      el.querySelector('.tool-title span:last-child').textContent = tool.running ? 'running' : (tool.isError ? 'error' : formatToolOutput(tool.output));
      el.querySelector('.tool-meta').textContent = tool.input ? summarizeToolInput(tool.input) : '';
      if (tool.output && tool.isError) {
        let out = el.querySelector('.tool-output');
        if (!out) {
          out = document.createElement('div');
          out.className = 'tool-output';
          el.appendChild(out);
        }
        out.textContent = tool.output;
      }
      renderToolFeed();
      log.scrollTop = log.scrollHeight;
    }

    function formatToolOutput(output) {
      if (!output) return '';
      const trimmed = output.trim();
      if (!trimmed) return '';
      return trimmed.length > 42 ? trimmed.slice(0, 42) + '...' : trimmed;
    }

    function renderToolFeed() {
      const items = Array.from(state.tools.values()).slice(-20).reverse();
      if (items.length === 0) {
        toolFeed.innerHTML = '<div class="notice">No tool calls yet.</div>';
        return;
      }
      toolFeed.innerHTML = '';
      for (const source of items) {
        const row = document.createElement('div');
        row.className = 'side-row';
        row.textContent = source.querySelector('.tool-title span:first-child').textContent;
        toolFeed.appendChild(row);
      }
    }

    function renderAsk(ask) {
      if (!state.currentAssistant) {
        state.currentAssistant = addMessage('assistant', '');
      }
      const box = document.createElement('div');
      box.className = 'ask';
      const title = document.createElement('div');
      title.className = 'ask-title';
      title.textContent = ask.question || 'Question';
      box.appendChild(title);
      const options = document.createElement('div');
      options.className = 'ask-options';
      (ask.options || []).forEach(option => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.textContent = option;
        btn.addEventListener('click', () => answerAsk(ask.id, option, box));
        options.appendChild(btn);
      });
      box.appendChild(options);
      const answer = document.createElement('input');
      answer.placeholder = 'Type an answer';
      answer.style.width = '100%';
      answer.style.padding = '8px';
      answer.style.borderRadius = '6px';
      answer.style.border = '1px solid var(--line)';
      answer.style.background = '#11151f';
      answer.style.color = 'var(--text)';
      answer.addEventListener('keydown', event => {
        if (event.key === 'Enter') {
          event.preventDefault();
          answerAsk(ask.id, answer.value, box);
        }
      });
      box.appendChild(answer);
      state.currentAssistant.querySelector('.content').appendChild(box);
      answer.focus();
      log.scrollTop = log.scrollHeight;
    }

    async function answerAsk(id, value, box) {
      if (!value) return;
      const res = await fetch('/api/ask/' + encodeURIComponent(id), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ answer: value })
      });
      if (!res.ok) {
        box.querySelector('.ask-title').textContent = 'Answer failed';
        return;
      }
      box.querySelectorAll('button, input').forEach(el => el.disabled = true);
      box.querySelector('.ask-title').textContent = 'Answered: ' + value;
    }

    function handleEvent(event) {
      if (event.type === 'start') {
        setStatus('running');
        return;
      }
      if (event.type === 'text') {
        appendAssistantText(event.text || '');
        return;
      }
      if (event.type === 'tool' && event.tool) {
        renderTool(event.tool);
        return;
      }
      if (event.type === 'ask' && event.ask) {
        setStatus('waiting');
        renderAsk(event.ask);
        return;
      }
      if (event.type === 'context') {
        updateContext(event.context);
        return;
      }
      if (event.type === 'provider' && event.provider) {
        text('provider', event.provider.provider || state.session?.provider || '');
        text('model', event.provider.model || state.session?.model || '');
        if (event.provider.contextMax) updateContext({ used: state.session?.contextUsed || 0, max: event.provider.contextMax });
        return;
      }
      if (event.type === 'token_speed' && event.tokenSpeed) {
        const t = event.tokenSpeed;
        setStatus('prompt ' + t.promptProcessingMs + 'ms / ttft ' + t.timeToFirstTokenMs + 'ms / decode ' + t.decodeMs + 'ms');
        return;
      }
      if (event.type === 'compaction' && event.compaction) {
        appendAssistantText('\n[compacted context: ' + (event.compaction.afterTokens || 0) + ' tokens]\n');
        return;
      }
      if (event.type === 'workforce' && event.workforce) {
        const count = (event.workforce.teams || []).length + (event.workforce.agents || []).length;
        if (count > 0) setStatus('workforce ' + count);
        return;
      }
      if (event.type === 'error') {
        if (event.result && event.result.output) appendAssistantText(event.result.output);
        appendAssistantText('\nError: ' + (event.error || 'unknown error'));
        if (event.result && event.result.context) updateContext(event.result.context);
        setStatus('error');
        return;
      }
      if (event.type === 'done') {
        if (event.result) {
          if (event.result.output && state.currentAssistant && state.currentAssistant.assistantText.textContent.trim() === '') {
            appendAssistantText(event.result.output);
          }
          (event.result.tools || []).forEach(renderTool);
          if (event.result.context) updateContext(event.result.context);
          if (event.result.provider) {
            text('provider', event.result.provider.provider || state.session?.provider || '');
            text('model', event.result.provider.model || state.session?.model || '');
          }
        }
        setStatus('ready');
      }
    }

    async function sendTurn(value) {
      state.busy = true;
      input.disabled = true;
      state.currentAssistant = null;
      state.tools = new Map();
      addMessage('user', value);
      const assistant = addMessage('assistant', '');
      state.currentAssistant = assistant;
      try {
        const res = await fetch('/api/turn', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ input: value })
        });
        if (!res.ok || !res.body) {
          const body = await res.text();
          throw new Error(body || res.statusText);
        }
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        while (true) {
          const { value: chunk, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(chunk, { stream: true });
          const lines = buffer.split('\n');
          buffer = lines.pop() || '';
          for (const line of lines) {
            if (!line.trim()) continue;
            handleEvent(JSON.parse(line));
          }
        }
        if (buffer.trim()) handleEvent(JSON.parse(buffer));
      } catch (err) {
        appendAssistantText('\nError: ' + err.message);
        setStatus('error');
      } finally {
        state.busy = false;
        input.disabled = false;
        input.focus();
      }
    }

    function escapeHTML(value) {
      return String(value || '').replace(/[&<>"']/g, char => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
      }[char]));
    }

    composer.addEventListener('submit', event => {
      event.preventDefault();
      if (state.busy) return;
      const value = input.value.trim();
      if (!value) return;
      input.value = '';
      sendTurn(value);
    });
    input.addEventListener('keydown', event => {
      if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
        composer.requestSubmit();
      }
    });

    fetch('/api/session')
      .then(res => res.json())
      .then(renderSession)
      .catch(err => setStatus('session error: ' + err.message));
  </script>
</body>
</html>`
