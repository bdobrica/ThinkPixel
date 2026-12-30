package clients

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/bdobrica/ThinkPixel/console/internal/config"
)

type UpstreamError struct {
	Service string
	Status  int
	Body    string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("%s returned HTTP %d: %s", e.Service, e.Status, e.Body)
}

type Bundle struct {
	cfg        config.Config
	http       *http.Client
	streamHTTP *http.Client
	arToken    string
	tgToken    string
	llmgwToken string
}

func readOptionalSecret(path string) string {
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func NewBundle(cfg config.Config) *Bundle {
	return &Bundle{
		cfg:        cfg,
		http:       &http.Client{Timeout: cfg.UpstreamTimeout},
		streamHTTP: &http.Client{Timeout: 0},
		arToken:    readOptionalSecret(cfg.ARBearerTokenFile),
		tgToken:    readOptionalSecret(cfg.TGBearerTokenFile),
		llmgwToken: readOptionalSecret(cfg.LLMGWTokenFile),
	}
}

func NewIdempotencyKey(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func (b *Bundle) doJSON(ctx context.Context, service, method, endpoint, bearer string, headers map[string]string, reqBody any, dst any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 512 {
			msg = msg[:512]
		}
		return &UpstreamError{Service: service, Status: resp.StatusCode, Body: msg}
	}
	if dst != nil && len(raw) > 0 {
		return json.Unmarshal(raw, dst)
	}
	return nil
}

// --- ThinkPixelAG ---

func (b *Bundle) AGListAgents(ctx context.Context, userJWT string) (json.RawMessage, error) {
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodGet, b.cfg.AGOrigin+"/v1/agents", userJWT, nil, nil, &out)
	return out, err
}

func (b *Bundle) AGAdmitRun(ctx context.Context, userJWT, agentID, objective string) (map[string]any, error) {
	var out map[string]any
	headers := map[string]string{"Idempotency-Key": NewIdempotencyKey("console-run")}
	obj := strings.TrimSpace(objective)
	if obj == "" {
		obj = "Console workspace turn"
	}
	if len(obj) > 4096 {
		obj = obj[:4096]
	}
	body := map[string]any{"objective": obj}
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodPost, b.cfg.AGOrigin+"/v1/agents/"+url.PathEscape(agentID)+"/runs", userJWT, headers, body, &out)
	return out, err
}

func (b *Bundle) AGListRuns(ctx context.Context, userJWT string, limit int) (json.RawMessage, error) {
	var out json.RawMessage
	if limit <= 0 {
		limit = 25
	}
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodGet, fmt.Sprintf("%s/v1/runs?limit=%d", b.cfg.AGOrigin, limit), userJWT, nil, nil, &out)
	return out, err
}

func (b *Bundle) AGGetRun(ctx context.Context, userJWT, runID string) (map[string]any, error) {
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodGet, b.cfg.AGOrigin+"/v1/runs/"+url.PathEscape(runID), userJWT, nil, nil, &out)
	return out, err
}

func (b *Bundle) AGListApprovals(ctx context.Context, userJWT, status, runID string) (json.RawMessage, error) {
	q := url.Values{}
	if status != "" {
		q.Set("status", status)
	}
	if runID != "" {
		q.Set("run_id", runID)
	}
	endpoint := b.cfg.AGOrigin + "/v1/approvals"
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodGet, endpoint, userJWT, nil, nil, &out)
	return out, err
}

func (b *Bundle) AGDecideApproval(ctx context.Context, userJWT, approvalID, decision, reason string) (json.RawMessage, error) {
	var out json.RawMessage
	headers := map[string]string{"Idempotency-Key": NewIdempotencyKey("console-approval")}
	body := map[string]string{"decision": decision, "reason": reason}
	err := b.doJSON(ctx, "thinkpixel-ag", http.MethodPost, b.cfg.AGOrigin+"/v1/approvals/"+url.PathEscape(approvalID)+"/decisions", userJWT, headers, body, &out)
	return out, err
}

// --- ThinkPixelAR ---

func (b *Bundle) ARListSessions(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodGet, b.cfg.AROrigin+"/v1/sessions", b.arToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) ARCreateSession(ctx context.Context) (map[string]any, error) {
	source := map[string]string{"kind": b.cfg.ARSourceKind}
	if b.cfg.ARSourceKind == "artifact" {
		source["reference"] = b.cfg.ARSourceReference
		source["digest"] = b.cfg.ARSourceDigest
	}
	body := map[string]any{
		"agent_runtime_spec_id": b.cfg.ARRuntimeSpecID,
		"runtime_profile_id":    b.cfg.ARRuntimeProfileID,
		"source":                source,
	}
	headers := map[string]string{"Idempotency-Key": NewIdempotencyKey("console-session")}
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodPost, b.cfg.AROrigin+"/v1/sessions", b.arToken, headers, body, &out)
	return out, err
}

func (b *Bundle) ARGetSession(ctx context.Context, sessionID string) (map[string]any, error) {
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodGet, b.cfg.AROrigin+"/v1/sessions/"+url.PathEscape(sessionID), b.arToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) ARCreateExecution(ctx context.Context, sessionID string, stateVersion int64, input, runReference string) (map[string]any, error) {
	body := map[string]string{"input": input}
	if runReference != "" {
		body["run_reference"] = runReference
	}
	headers := map[string]string{
		"Idempotency-Key": NewIdempotencyKey("console-exec"),
		"If-Match":        fmt.Sprintf(`"%d"`, stateVersion),
	}
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodPost, b.cfg.AROrigin+"/v1/sessions/"+url.PathEscape(sessionID)+"/executions", b.arToken, headers, body, &out)
	return out, err
}

func (b *Bundle) ARSuspendSession(ctx context.Context, sessionID string) (map[string]any, error) {
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodPost, b.cfg.AROrigin+"/v1/sessions/"+url.PathEscape(sessionID)+"/suspend", b.arToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) ARResumeSession(ctx context.Context, sessionID string) (map[string]any, error) {
	var out map[string]any
	err := b.doJSON(ctx, "thinkpixel-ar", http.MethodPost, b.cfg.AROrigin+"/v1/sessions/"+url.PathEscape(sessionID)+"/resume", b.arToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) AROpenSessionStream(ctx context.Context, sessionID, lastEventID string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.cfg.AROrigin+"/v1/sessions/"+url.PathEscape(sessionID)+"/events/stream", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	if b.arToken != "" {
		req.Header.Set("Authorization", "Bearer "+b.arToken)
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	return b.streamHTTP.Do(req)
}

// --- ThinkPixelTG ---

func (b *Bundle) TGListTools(ctx context.Context) (json.RawMessage, error) {
	if b.cfg.TGOrigin == "" {
		return json.RawMessage(`{"items":[]}`), nil
	}
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-tg", http.MethodGet, b.cfg.TGOrigin+"/v1/tools", b.tgToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) TGListToolCalls(ctx context.Context, runID string, limit int) (json.RawMessage, error) {
	if b.cfg.TGOrigin == "" {
		return json.RawMessage(`{"items":[]}`), nil
	}
	q := url.Values{}
	if runID != "" {
		q.Set("run_id", runID)
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", limit))
	}
	endpoint := b.cfg.TGOrigin + "/v1/tool-calls"
	if enc := q.Encode(); enc != "" {
		endpoint += "?" + enc
	}
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-tg", http.MethodGet, endpoint, b.tgToken, nil, nil, &out)
	return out, err
}

// --- ThinkPixelLLMGW ---

func (b *Bundle) LLMGWHealth(ctx context.Context) bool {
	if b.cfg.LLMGWOrigin == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.cfg.LLMGWOrigin+"/health", nil)
	if err != nil {
		return false
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (b *Bundle) LLMGWListModels(ctx context.Context) (json.RawMessage, error) {
	if b.cfg.LLMGWOrigin == "" || b.llmgwToken == "" {
		return json.RawMessage(`{"items":[]}`), nil
	}
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-llmgw", http.MethodGet, b.cfg.LLMGWOrigin+"/admin/models", b.llmgwToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) LLMGWDashboard(ctx context.Context) (json.RawMessage, error) {
	if b.cfg.LLMGWOrigin == "" || b.llmgwToken == "" {
		return json.RawMessage(`{}`), nil
	}
	var out json.RawMessage
	err := b.doJSON(ctx, "thinkpixel-llmgw", http.MethodGet, b.cfg.LLMGWOrigin+"/admin/dashboard?hours=24", b.llmgwToken, nil, nil, &out)
	return out, err
}

func (b *Bundle) Ready(ctx context.Context) map[string]bool {
	check := func(u string) bool {
		if u == "" {
			return false
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return false
		}
		c := &http.Client{Timeout: 3 * time.Second}
		resp, err := c.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode >= 200 && resp.StatusCode < 300
	}
	return map[string]bool{
		"ag":    check(b.cfg.AGOrigin + "/readyz"),
		"ar":    check(b.cfg.AROrigin + "/readyz"),
		"tg":    check(b.cfg.TGOrigin + "/readyz"),
		"llmgw": b.LLMGWHealth(ctx),
	}
}
