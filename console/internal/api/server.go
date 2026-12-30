package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/bdobrica/ThinkPixel/console/internal/auth"
	"github.com/bdobrica/ThinkPixel/console/internal/clients"
	"github.com/bdobrica/ThinkPixel/console/internal/config"
)

type Server struct {
	cfg      config.Config
	verifier *auth.Verifier
	sessions *auth.SessionStore
	clients  *clients.Bundle
	staticFS fs.FS
}

func NewServer(cfg config.Config, verifier *auth.Verifier, sessions *auth.SessionStore, bundle *clients.Bundle, staticFS fs.FS) *Server {
	return &Server{cfg: cfg, verifier: verifier, sessions: sessions, clients: bundle, staticFS: staticFS}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		deps := s.clients.Ready(r.Context())
		code := http.StatusOK
		if !deps["ag"] || !deps["ar"] {
			code = http.StatusServiceUnavailable
		}
		writeJSON(w, code, map[string]any{"status": code == http.StatusOK, "components": deps})
	})

	// Auth routes (server-side HttpOnly cookie, zero token exposure to browser JS).
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)

	// Authenticated platform routes.
	mux.HandleFunc("GET /api/v1/status", s.requireAuth(s.handleStatus))
	mux.HandleFunc("GET /api/v1/agents", s.requireAuth(s.handleAgents))
	mux.HandleFunc("GET /api/v1/sessions", s.requireAuth(s.handleListSessions))
	mux.HandleFunc("POST /api/v1/sessions", s.requireAuth(s.handleCreateSession))
	mux.HandleFunc("GET /api/v1/sessions/{session_id}", s.requireAuth(s.handleGetSession))
	mux.HandleFunc("POST /api/v1/sessions/{session_id}/messages", s.requireAuth(s.handleSendMessage))
	mux.HandleFunc("POST /api/v1/sessions/{session_id}/destroy-compute", s.requireAuth(s.handleDestroyCompute))
	mux.HandleFunc("GET /api/v1/sessions/{session_id}/stream", s.requireAuth(s.handleSessionStream))
	mux.HandleFunc("GET /api/v1/approvals", s.requireAuth(s.handleListApprovals))
	mux.HandleFunc("POST /api/v1/approvals/{approval_id}/decision", s.requireAuth(s.handleDecideApproval))
	mux.HandleFunc("GET /api/v1/activity", s.requireAuth(s.handleActivity))

	// Embedded React SPA with client-side route fallback.
	mux.Handle("/", s.spaHandler())
	return mux
}

type authedHandler func(w http.ResponseWriter, r *http.Request, p auth.Principal)

func (s *Server) requireAuth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(auth.CookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		p, ok := s.sessions.Get(cookie.Value)
		if !ok {
			writeError(w, http.StatusUnauthorized, "session expired or invalid")
			return
		}
		next(w, r, p)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil || strings.TrimSpace(body.Token) == "" {
		writeError(w, http.StatusBadRequest, "signed bearer token is required")
		return
	}
	p, err := s.verifier.Verify(r.Context(), body.Token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "token verification failed: "+err.Error())
		return
	}
	handle, err := s.sessions.Create(p)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "could not establish session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    handle,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		Expires:  p.ExpiresAt,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"subject":       p.Subject,
		"tenant_id":     p.TenantID,
		"roles":         p.Roles,
		"expires_at":    p.ExpiresAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(auth.CookieName); err == nil {
		s.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(auth.CookieName)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	p, ok := s.sessions.Get(cookie.Value)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":    true,
		"subject":          p.Subject,
		"tenant_id":        p.TenantID,
		"roles":            p.Roles,
		"expires_at":       p.ExpiresAt,
		"default_agent_id": s.cfg.DefaultAgentID,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	writeJSON(w, http.StatusOK, map[string]any{
		"components":       s.clients.Ready(r.Context()),
		"default_agent_id": s.cfg.DefaultAgentID,
	})
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	agents, err := s.clients.AGListAgents(r.Context(), p.RawToken)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	tools, _ := s.clients.TGListTools(r.Context())
	models, _ := s.clients.LLMGWListModels(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"agents": agents,
		"tools":  tools,
		"models": models,
	})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	sessions, err := s.clients.ARListSessions(r.Context())
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(sessions)
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	created, err := s.clients.ARCreateSession(r.Context())
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	sid := r.PathValue("session_id")
	detail, err := s.clients.ARGetSession(r.Context(), sid)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	// Correlate AG approvals and TG tool calls across all Runs belonging to this Session.
	runIDs := extractRunIDs(detail)
	approvals := make([]json.RawMessage, 0)
	toolCalls := make([]json.RawMessage, 0)
	for _, runID := range runIDs {
		if raw, err := s.clients.AGListApprovals(r.Context(), p.RawToken, "", runID); err == nil {
			var page struct {
				Items []json.RawMessage `json:"items"`
			}
			if json.Unmarshal(raw, &page) == nil {
				approvals = append(approvals, page.Items...)
			}
		}
		if raw, err := s.clients.TGListToolCalls(r.Context(), runID, 50); err == nil {
			var page struct {
				Items []json.RawMessage `json:"items"`
			}
			if json.Unmarshal(raw, &page) == nil {
				toolCalls = append(toolCalls, page.Items...)
			}
		}
	}
	detail["approvals"] = approvals
	detail["tool_calls"] = toolCalls
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	sid := r.PathValue("session_id")
	var body struct {
		Input   string `json:"input"`
		AgentID string `json:"agent_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&body); err != nil || strings.TrimSpace(body.Input) == "" {
		writeError(w, http.StatusBadRequest, "non-empty message input is required")
		return
	}
	agentID := strings.TrimSpace(body.AgentID)
	if agentID == "" {
		agentID = s.cfg.DefaultAgentID
	}
	if agentID == "" {
		writeError(w, http.StatusBadRequest, "agent_id is required")
		return
	}

	// 1. Inspect current AR Session state (wait briefly if still PROVISIONING).
	detail, err := s.clients.ARGetSession(r.Context(), sid)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	sessMap, _ := detail["session"].(map[string]any)
	state, _ := sessMap["state"].(string)
	if state == "PROVISIONING" {
		for range 45 {
			time.Sleep(1 * time.Second)
			detail, err = s.clients.ARGetSession(r.Context(), sid)
			if err != nil {
				break
			}
			sessMap, _ = detail["session"].(map[string]any)
			state, _ = sessMap["state"].(string)
			if state != "PROVISIONING" {
				break
			}
		}
	}

	// 2. If SUSPENDED (after Destroy Compute), restore checkpoint to IDLE seamlessly.
	if state == "SUSPENDED" {
		resumed, err := s.clients.ARResumeSession(r.Context(), sid)
		if err != nil {
			writeUpstreamErr(w, err)
			return
		}
		sessMap = resumed
		state, _ = sessMap["state"].(string)
	}
	if state != "READY" && state != "IDLE" {
		writeError(w, http.StatusConflict, fmt.Sprintf("session is %s and cannot accept a new turn right now", state))
		return
	}

	stateVersion := int64(0)
	if v, ok := sessMap["state_version"].(float64); ok {
		stateVersion = int64(v)
	}
	if stateVersion <= 0 {
		writeError(w, http.StatusBadGateway, "session state_version missing")
		return
	}

	// 3. Admit a governed Run in ThinkPixelAG under the signed-in caller's identity.
	run, err := s.clients.AGAdmitRun(r.Context(), p.RawToken, agentID, body.Input)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	runID, _ := run["run_id"].(string)
	if runID == "" {
		runID, _ = run["id"].(string)
	}
	if runID == "" {
		writeError(w, http.StatusBadGateway, "AG did not return a run_id")
		return
	}

	// 4. Create the bounded Execution in ThinkPixelAR bound to the AG Run.
	exec, err := s.clients.ARCreateExecution(r.Context(), sid, stateVersion, body.Input, runID)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"session_id": sid,
		"run":        run,
		"execution":  exec,
	})
}

func (s *Server) handleDestroyCompute(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	sid := r.PathValue("session_id")
	res, err := s.clients.ARSuspendSession(r.Context(), sid)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	status := r.URL.Query().Get("status")
	runID := r.URL.Query().Get("run_id")
	raw, err := s.clients.AGListApprovals(r.Context(), p.RawToken, status, runID)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleDecideApproval(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	aid := r.PathValue("approval_id")
	var body struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	raw, err := s.clients.AGDecideApproval(r.Context(), p.RawToken, aid, body.Decision, body.Reason)
	if err != nil {
		writeUpstreamErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	runs, _ := s.clients.AGListRuns(r.Context(), p.RawToken, 30)
	toolCalls, _ := s.clients.TGListToolCalls(r.Context(), "", 50)
	dashboard, _ := s.clients.LLMGWDashboard(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"runs":       runs,
		"tool_calls": toolCalls,
		"llmgw":      dashboard,
	})
}

// handleSessionStream multiplexes AR's durable SSE event stream with live
// AG approvals and TG tool-call state snapshots for the active Session.
func (s *Server) handleSessionStream(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	sid := r.PathValue("session_id")
	lastID := r.Header.Get("Last-Event-ID")
	if lastID == "" {
		lastID = r.URL.Query().Get("last_event_id")
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	type sseMsg struct {
		event string
		id    string
		data  string
	}
	outCh := make(chan sseMsg, 64)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Goroutine 1: Proxy AR session event stream.
	go func() {
		defer cancel()
		resp, err := s.clients.AROpenSessionStream(ctx, sid, lastID)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		var evName, evID string
		var dataLines []string
		flush := func() {
			if len(dataLines) == 0 {
				return
			}
			ev := evName
			if ev == "" {
				ev = "ar.event"
			}
			select {
			case outCh <- sseMsg{event: ev, id: evID, data: strings.Join(dataLines, "\n")}:
			case <-ctx.Done():
			}
			evName, evID, dataLines = "", "", nil
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				flush()
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if v, ok := strings.CutPrefix(line, "event:"); ok {
				evName = strings.TrimSpace(v)
			} else if v, ok := strings.CutPrefix(line, "id:"); ok {
				evID = strings.TrimSpace(v)
			} else if v, ok := strings.CutPrefix(line, "data:"); ok {
				dataLines = append(dataLines, strings.TrimSpace(v))
			}
		}
	}()

	// Goroutine 2: Poll AG approvals + TG tool calls + AR session compute snapshot.
	go func() {
		ticker := time.NewTicker(1200 * time.Millisecond)
		defer ticker.Stop()
		var lastSnapshot string
		emitSnapshot := func() {
			detail, err := s.clients.ARGetSession(ctx, sid)
			if err != nil {
				return
			}
			runIDs := extractRunIDs(detail)
			approvals := make([]json.RawMessage, 0)
			toolCalls := make([]json.RawMessage, 0)
			for _, runID := range runIDs {
				if raw, err := s.clients.AGListApprovals(ctx, p.RawToken, "", runID); err == nil {
					var page struct {
						Items []json.RawMessage `json:"items"`
					}
					if json.Unmarshal(raw, &page) == nil {
						approvals = append(approvals, page.Items...)
					}
				}
				if raw, err := s.clients.TGListToolCalls(ctx, runID, 50); err == nil {
					var page struct {
						Items []json.RawMessage `json:"items"`
					}
					if json.Unmarshal(raw, &page) == nil {
						toolCalls = append(toolCalls, page.Items...)
					}
				}
			}
			snap, _ := json.Marshal(map[string]any{
				"session":    detail["session"],
				"executions": detail["executions"],
				"approvals":  approvals,
				"tool_calls": toolCalls,
			})
			if string(snap) != lastSnapshot {
				lastSnapshot = string(snap)
				select {
				case outCh <- sseMsg{event: "workspace.snapshot", data: lastSnapshot}:
				case <-ctx.Done():
				}
			}
		}
		emitSnapshot()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				emitSnapshot()
			}
		}
	}()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-outCh:
			if msg.id != "" {
				fmt.Fprintf(w, "id: %s\n", msg.id)
			}
			if msg.event != "" {
				fmt.Fprintf(w, "event: %s\n", msg.event)
			}
			for _, line := range strings.Split(msg.data, "\n") {
				fmt.Fprintf(w, "data: %s\n", line)
			}
			fmt.Fprint(w, "\n")
			flusher.Flush()
		case <-heartbeat.C:
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) spaHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		clean := strings.TrimPrefix(r.URL.Path, "/")
		if clean == "" {
			clean = "index.html"
		}
		if f, err := s.staticFS.Open(clean); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		indexBytes, err := fs.ReadFile(s.staticFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexBytes)
	})
}

func extractRunIDs(detail map[string]any) []string {
	execs, _ := detail["executions"].([]any)
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, item := range execs {
		m, _ := item.(map[string]any)
		ref, _ := m["run_reference"].(string)
		if ref != "" {
			if _, ok := seen[ref]; !ok {
				seen[ref] = struct{}{}
				out = append(out, ref)
			}
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeUpstreamErr(w http.ResponseWriter, err error) {
	var ue *clients.UpstreamError
	if errors.As(err, &ue) {
		status := ue.Status
		if status >= 500 {
			status = http.StatusBadGateway
		}
		writeError(w, status, ue.Error())
		return
	}
	writeError(w, http.StatusBadGateway, err.Error())
}
