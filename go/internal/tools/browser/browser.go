// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package browser implements a lightweight Chrome DevTools Protocol browser controller.
package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Manager owns browser sessions for tool calls.
type Manager struct {
	baseDir  string
	mu       sync.Mutex
	sessions map[string]*Session
}

// Session is one browser/page controlled over CDP.
type Session struct {
	ID        string `json:"session_id"`
	URL       string `json:"url,omitempty"`
	Title     string `json:"title,omitempty"`
	port      int
	cmd       *exec.Cmd
	profile   string
	wsURL     string
	conn      *websocket.Conn
	mu        sync.Mutex
	nextID    int
	closed    bool
	createdAt time.Time
}

type StartInput struct {
	Headless *bool  `json:"headless,omitempty"`
	URL      string `json:"url,omitempty"`
	Viewport *struct {
		Width  int `json:"width,omitempty"`
		Height int `json:"height,omitempty"`
	} `json:"viewport,omitempty"`
}

type NavigateInput struct {
	SessionID string `json:"session_id,omitempty"`
	URL       string `json:"url"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
}

type SnapshotInput struct {
	SessionID    string `json:"session_id,omitempty"`
	IncludeHTML  bool   `json:"include_html,omitempty"`
	MaxTextChars int    `json:"max_text_chars,omitempty"`
}

type ScreenshotInput struct {
	SessionID string `json:"session_id,omitempty"`
	FullPage  bool   `json:"full_page,omitempty"`
}

type ClickInput struct {
	SessionID string `json:"session_id,omitempty"`
	Selector  string `json:"selector,omitempty"`
	Text      string `json:"text,omitempty"`
}

type TypeInput struct {
	SessionID string `json:"session_id,omitempty"`
	Selector  string `json:"selector"`
	Text      string `json:"text"`
	Clear     bool   `json:"clear,omitempty"`
}

type PressInput struct {
	SessionID string `json:"session_id,omitempty"`
	Key       string `json:"key"`
}

type CloseInput struct {
	SessionID string `json:"session_id,omitempty"`
}

type Observation struct {
	SessionID      string    `json:"session_id"`
	URL            string    `json:"url"`
	Title          string    `json:"title"`
	Text           string    `json:"text,omitempty"`
	HTML           string    `json:"html,omitempty"`
	Links          []Element `json:"links,omitempty"`
	Buttons        []Element `json:"buttons,omitempty"`
	Inputs         []Element `json:"inputs,omitempty"`
	ScreenshotPath string    `json:"screenshot_path,omitempty"`
	Status         string    `json:"status"`
}

type Element struct {
	Ref      string `json:"ref"`
	Text     string `json:"text,omitempty"`
	Selector string `json:"selector,omitempty"`
	Href     string `json:"href,omitempty"`
	Type     string `json:"type,omitempty"`
	Name     string `json:"name,omitempty"`
}

// NewManager constructs and returns manager.
func NewManager(baseDir string) *Manager {
	if strings.TrimSpace(baseDir) == "" {
		baseDir, _ = os.Getwd()
	}
	return &Manager{baseDir: baseDir, sessions: make(map[string]*Session)}
}

// Manager.Start starts start for the Manager receiver.
func (m *Manager) Start(ctx context.Context, in StartInput) (*Observation, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	profile, err := os.MkdirTemp(filepath.Join(m.baseDir, ".tastecode"), "browser-profile-*")
	if err != nil {
		_ = os.MkdirAll(filepath.Join(m.baseDir, ".tastecode"), 0o755)
		profile, err = os.MkdirTemp(filepath.Join(m.baseDir, ".tastecode"), "browser-profile-*")
		if err != nil {
			return nil, err
		}
	}
	exe, err := findChrome()
	if err != nil {
		return nil, err
	}
	headless := true
	if in.Headless != nil {
		headless = *in.Headless
	}
	args := []string{fmt.Sprintf("--remote-debugging-port=%d", port), "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--disable-sync", "--disable-extensions", "--user-data-dir=" + profile}
	if headless {
		args = append(args, "--headless=new", "--disable-gpu")
	}
	if in.Viewport != nil && in.Viewport.Width > 0 && in.Viewport.Height > 0 {
		args = append(args, fmt.Sprintf("--window-size=%d,%d", in.Viewport.Width, in.Viewport.Height))
	}
	startURL := "about:blank"
	if strings.TrimSpace(in.URL) != "" {
		startURL = in.URL
	}
	args = append(args, startURL)
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{ID: fmt.Sprintf("browser-%d", time.Now().UnixNano()), port: port, cmd: cmd, profile: profile, createdAt: time.Now()}
	if err := s.connect(ctx); err != nil {
		_ = cmd.Process.Kill()
		_ = os.RemoveAll(profile)
		return nil, err
	}
	m.mu.Lock()
	m.sessions[s.ID] = s
	m.mu.Unlock()
	return s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
}

// Manager.get implements the get operation for the Manager receiver.
func (m *Manager) get(id string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id == "" && len(m.sessions) == 1 {
		for _, s := range m.sessions {
			return s, nil
		}
	}
	s, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("browser session not found: %s", id)
	}
	return s, nil
}

// Manager.Navigate implements the navigate operation for the Manager receiver.
func (m *Manager) Navigate(ctx context.Context, in NavigateInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Navigate(ctx, in)
}

// Manager.Snapshot implements the snapshot operation for the Manager receiver.
func (m *Manager) Snapshot(ctx context.Context, in SnapshotInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Snapshot(ctx, in)
}

// Manager.Screenshot implements the screenshot operation for the Manager receiver.
func (m *Manager) Screenshot(ctx context.Context, in ScreenshotInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Screenshot(ctx, m.baseDir, in)
}

// Manager.Click implements the click operation for the Manager receiver.
func (m *Manager) Click(ctx context.Context, in ClickInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Click(ctx, in)
}

// Manager.Type implements the type operation for the Manager receiver.
func (m *Manager) Type(ctx context.Context, in TypeInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Type(ctx, in)
}

// Manager.Press implements the press operation for the Manager receiver.
func (m *Manager) Press(ctx context.Context, in PressInput) (*Observation, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Press(ctx, in)
}

// Manager.Close closes resources used by close for the Manager receiver.
func (m *Manager) Close(in CloseInput) (map[string]string, error) {
	s, err := m.get(in.SessionID)
	if err != nil {
		return nil, err
	}
	s.close()
	m.mu.Lock()
	delete(m.sessions, s.ID)
	m.mu.Unlock()
	return map[string]string{"session_id": s.ID, "status": "closed"}, nil
}

// Session.connect implements the connect operation for the Session receiver.
func (s *Session) connect(ctx context.Context) error {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		ws, err := pageWebSocket(ctx, s.port)
		if err == nil && ws != "" {
			conn, _, err := websocket.DefaultDialer.DialContext(ctx, ws, nil)
			if err == nil {
				s.wsURL = ws
				s.conn = conn
				_, _ = s.call(ctx, "Page.enable", nil)
				_, _ = s.call(ctx, "Runtime.enable", nil)
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("timed out waiting for browser debugging endpoint")
}

// Session.Navigate implements the navigate operation for the Session receiver.
func (s *Session) Navigate(ctx context.Context, in NavigateInput) (*Observation, error) {
	if strings.TrimSpace(in.URL) == "" {
		return nil, errors.New("url is required")
	}
	if err := validateURL(in.URL); err != nil {
		return nil, err
	}
	_, err := s.call(ctx, "Page.navigate", map[string]any{"url": in.URL})
	if err != nil {
		return nil, err
	}
	wait := 1200 * time.Millisecond
	if in.TimeoutMS > 0 {
		wait = time.Duration(in.TimeoutMS) * time.Millisecond
		if wait > 2500*time.Millisecond {
			wait = 2500 * time.Millisecond
		}
	}
	time.Sleep(wait)
	return s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
}

// Session.Snapshot implements the snapshot operation for the Session receiver.
func (s *Session) Snapshot(ctx context.Context, in SnapshotInput) (*Observation, error) {
	max := in.MaxTextChars
	if max <= 0 {
		max = 12000
	}
	res, err := s.eval(ctx, snapshotJS(max, in.IncludeHTML))
	if err != nil {
		return nil, err
	}
	var obs Observation
	b, _ := json.Marshal(res)
	_ = json.Unmarshal(b, &obs)
	obs.SessionID = s.ID
	obs.Status = "ok"
	s.URL = obs.URL
	s.Title = obs.Title
	return &obs, nil
}

// Session.Screenshot implements the screenshot operation for the Session receiver.
func (s *Session) Screenshot(ctx context.Context, baseDir string, in ScreenshotInput) (*Observation, error) {
	params := map[string]any{"format": "png", "fromSurface": true}
	if in.FullPage {
		params["captureBeyondViewport"] = true
	}
	res, err := s.call(ctx, "Page.captureScreenshot", params)
	if err != nil {
		return nil, err
	}
	data, _ := res["data"].(string)
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(baseDir, ".tastecode", "browser", s.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, fmt.Sprintf("screenshot-%d.png", time.Now().UnixNano()))
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return nil, err
	}
	obs, err := s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
	if err != nil {
		return nil, err
	}
	obs.ScreenshotPath = path
	return obs, nil
}

// Session.Click implements the click operation for the Session receiver.
func (s *Session) Click(ctx context.Context, in ClickInput) (*Observation, error) {
	if in.Selector == "" && in.Text == "" {
		return nil, errors.New("selector or text is required")
	}
	js, _ := json.Marshal(map[string]string{"selector": in.Selector, "text": in.Text})
	_, err := s.eval(ctx, `(function(input){ const q=input.selector; let el=null; if(q) el=document.querySelector(q); if(!el && input.text){ const t=input.text.toLowerCase(); el=[...document.querySelectorAll('button,a,input[type=button],input[type=submit],[role=button]')].find(e=>(e.innerText||e.value||e.getAttribute('aria-label')||'').toLowerCase().includes(t)); } if(!el) throw new Error('element not found'); el.scrollIntoView({block:'center'}); el.click(); return true; })(`+string(js)+`)`)
	if err != nil {
		return nil, err
	}
	time.Sleep(500 * time.Millisecond)
	return s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
}

// Session.Type implements the type operation for the Session receiver.
func (s *Session) Type(ctx context.Context, in TypeInput) (*Observation, error) {
	if in.Selector == "" {
		return nil, errors.New("selector is required")
	}
	js, _ := json.Marshal(in)
	_, err := s.eval(ctx, `(function(input){ const el=document.querySelector(input.selector); if(!el) throw new Error('element not found'); if((el.type||'').toLowerCase()==='password') throw new Error('refusing to type into password field'); el.focus(); if(input.clear) el.value=''; el.value += input.text; el.dispatchEvent(new Event('input',{bubbles:true})); el.dispatchEvent(new Event('change',{bubbles:true})); return true; })(`+string(js)+`)`)
	if err != nil {
		return nil, err
	}
	return s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
}

// Session.Press implements the press operation for the Session receiver.
func (s *Session) Press(ctx context.Context, in PressInput) (*Observation, error) {
	key := in.Key
	if key == "" {
		return nil, errors.New("key is required")
	}
	_, err := s.call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": key})
	if err == nil {
		_, err = s.call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key})
	}
	if err != nil {
		return nil, err
	}
	time.Sleep(400 * time.Millisecond)
	return s.Snapshot(ctx, SnapshotInput{MaxTextChars: 12000})
}

// Session.eval implements the eval operation for the Session receiver.
func (s *Session) eval(ctx context.Context, expression string) (any, error) {
	res, err := s.call(ctx, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true})
	if err != nil {
		return nil, err
	}
	if ex, ok := res["exceptionDetails"]; ok {
		return nil, fmt.Errorf("browser evaluation failed: %v", ex)
	}
	result, _ := res["result"].(map[string]any)
	return result["value"], nil
}

// Session.call implements the call operation for the Session receiver.
func (s *Session) call(ctx context.Context, method string, params map[string]any) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.conn == nil {
		return nil, errors.New("browser session is closed")
	}
	s.nextID++
	id := s.nextID
	msg := map[string]any{"id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if err := s.conn.WriteJSON(msg); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		var resp map[string]any
		if err := s.conn.ReadJSON(&resp); err != nil {
			return nil, err
		}
		if intFrom(resp["id"]) != id {
			continue
		}
		if e, ok := resp["error"]; ok {
			return nil, fmt.Errorf("cdp %s error: %v", method, e)
		}
		if r, ok := resp["result"].(map[string]any); ok {
			return r, nil
		}
		return map[string]any{}, nil
	}
}

// Session.close implements the close operation for the Session receiver.
func (s *Session) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.conn != nil {
		_ = s.conn.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_, _ = s.cmd.Process.Wait()
	}
	profile := s.profile
	s.mu.Unlock()
	if profile != "" {
		_ = os.RemoveAll(profile)
	}
}

// pageWebSocket implements the page web socket operation.
func pageWebSocket(ctx context.Context, port int) (string, error) {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, base+"/json/new", nil)
	if resp, err := client.Do(req); err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	resp, err := client.Get(base + "/json/list")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var pages []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&pages); err != nil {
		return "", err
	}
	for _, p := range pages {
		if ws, _ := p["webSocketDebuggerUrl"].(string); ws != "" {
			return ws, nil
		}
	}
	return "", errors.New("no page websocket")
}

// findChrome implements the find chrome operation.
func findChrome() (string, error) {
	if v := os.Getenv("TASTECODE_BROWSER_CHROME"); v != "" {
		return v, nil
	}
	candidates := []string{"google-chrome", "chromium", "chromium-browser", "chrome", "msedge"}
	if runtime.GOOS == "darwin" {
		candidates = append([]string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}, candidates...)
	}
	for _, c := range candidates {
		if strings.Contains(c, string(os.PathSeparator)) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c, nil
			}
		} else if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Chrome/Chromium not found; set TASTECODE_BROWSER_CHROME to the browser executable")
}

// freePort implements the free port operation.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// validateURL implements the validate url operation.
func validateURL(raw string) error {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || raw == "about:blank" {
		return nil
	}
	return fmt.Errorf("unsupported browser URL %q: only http(s) and about:blank are allowed", raw)
}

// intFrom implements the int from operation.
func intFrom(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	default:
		return 0
	}
}

// snapshotJS implements the snapshot js operation.
func snapshotJS(max int, includeHTML bool) string {
	return fmt.Sprintf(`(function(){
const css=(e)=>{if(e.id)return '#'+CSS.escape(e.id); const name=e.getAttribute('name'); if(name)return e.tagName.toLowerCase()+'[name="'+CSS.escape(name)+'"]'; const aria=e.getAttribute('aria-label'); if(aria)return e.tagName.toLowerCase()+'[aria-label="'+CSS.escape(aria)+'"]'; return e.tagName.toLowerCase();};
const pick=(list,kind)=>[...list].slice(0,80).map((e,i)=>({ref:kind+':'+(i+1),text:(e.innerText||e.value||e.getAttribute('aria-label')||'').trim().slice(0,200),selector:css(e),href:e.href||'',type:e.type||'',name:e.name||e.getAttribute('aria-label')||''}));
return {url:location.href,title:document.title,text:(document.body?document.body.innerText:'').slice(0,%d),html:%t?document.documentElement.outerHTML.slice(0,50000):'',links:pick(document.querySelectorAll('a[href]'),'link'),buttons:pick(document.querySelectorAll('button,input[type=button],input[type=submit],[role=button]'),'button'),inputs:pick(document.querySelectorAll('input,textarea,select'),'input')};
})()`, max, includeHTML)
}

// PrettyJSON marshals browser output for tool responses.
func PrettyJSON(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}
