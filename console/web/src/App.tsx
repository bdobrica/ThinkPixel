import React, { useEffect, useState } from 'react';
import { api, AuthMe, ToolApproval, ToolCallSummary } from './lib/api';
import { WorkspacePage } from './pages/WorkspacePage';
import { InlineApprovalCard } from './components/InlineApprovalCard';

type Screen = 'workspace' | 'agents' | 'approvals' | 'activity';

export default function App() {
  const [auth, setAuth] = useState<AuthMe | null>(null);
  const [tokenInput, setTokenInput] = useState('');
  const [loginError, setLoginError] = useState<string | null>(null);
  const [loggingIn, setLoggingIn] = useState(false);

  const [screen, setScreen] = useState<Screen>('workspace');
  const [components, setComponents] = useState<Record<string, boolean>>({});
  const [pendingApprovalsCount, setPendingApprovalsCount] = useState(0);

  // Secondary screens data (loaded on demand)
  const [agentsData, setAgentsData] = useState<{
    agents: Array<Record<string, unknown>>;
    tools: Array<Record<string, unknown>>;
    models: Array<Record<string, unknown>>;
  } | null>(null);
  const [allApprovals, setAllApprovals] = useState<ToolApproval[]>([]);
  const [activityData, setActivityData] = useState<{
    runs: Array<Record<string, unknown>>;
    tool_calls: ToolCallSummary[];
    llmgw: Record<string, unknown>;
  } | null>(null);

  useEffect(() => {
    api
      .me()
      .then(setAuth)
      .catch(() => setAuth({ authenticated: false }));
  }, []);

  useEffect(() => {
    if (!auth?.authenticated) return;
    api
      .status()
      .then((s) => setComponents(s.components || {}))
      .catch(() => {});
    api
      .listApprovals('pending')
      .then((res) => setPendingApprovalsCount((res.items || []).length))
      .catch(() => {});
  }, [auth?.authenticated]);

  useEffect(() => {
    if (!auth?.authenticated) return;
    if (screen === 'agents') {
      api
        .agents()
        .then((res) =>
          setAgentsData({
            agents: res.agents?.items || [],
            tools: res.tools?.items || [],
            models: res.models?.items || [],
          })
        )
        .catch(() => {});
    } else if (screen === 'approvals') {
      api
        .listApprovals()
        .then((res) => {
          const items = res.items || [];
          setAllApprovals(items);
          setPendingApprovalsCount(items.filter((a) => a.status === 'pending').length);
        })
        .catch(() => {});
    } else if (screen === 'activity') {
      api
        .activity()
        .then((res) =>
          setActivityData({
            runs: res.runs?.items || [],
            tool_calls: res.tool_calls?.items || [],
            llmgw: res.llmgw || {},
          })
        )
        .catch(() => {});
    }
  }, [screen, auth?.authenticated]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setLoggingIn(true);
    setLoginError(null);
    try {
      const me = await api.login(tokenInput);
      setTokenInput('');
      setAuth(me);
    } catch (err) {
      setLoginError(err instanceof Error ? err.message : 'Sign-in failed');
    } finally {
      setLoggingIn(false);
    }
  }

  async function handleLogout() {
    await api.logout();
    setAuth({ authenticated: false });
  }

  if (!auth) {
    return (
      <div className="login-shell">
        <div className="muted">Connecting to ThinkPixel Console…</div>
      </div>
    );
  }

  if (!auth.authenticated) {
    return (
      <div className="login-shell">
        <form className="login-card" onSubmit={handleLogin}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <div className="brand-mark">TP</div>
            <div>
              <div className="brand-name">ThinkPixel Console</div>
              <div className="brand-sub">Governed Agent Platform</div>
            </div>
          </div>
          <p className="muted small" style={{ margin: 0 }}>
            Sign in with a verified RS256 caller token issued by your ThinkPixel identity provider.
            Tokens are validated against the issuer JWKS and held strictly server-side behind an
            HttpOnly cookie.
          </p>
          <textarea
            placeholder="Paste signed RS256 JWT…"
            value={tokenInput}
            onChange={(e) => setTokenInput(e.target.value)}
            required
          />
          {loginError && <div className="error-banner">{loginError}</div>}
          <button className="btn btn-primary" type="submit" disabled={loggingIn || !tokenInput.trim()}>
            {loggingIn ? 'Verifying…' : 'Sign In'}
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <nav className="nav-rail">
        <div className="brand">
          <div className="brand-mark">TP</div>
          <div>
            <div className="brand-name">ThinkPixel</div>
            <div className="brand-sub">Unified Console</div>
          </div>
        </div>

        <button
          className={`nav-btn ${screen === 'workspace' ? 'active' : ''}`}
          onClick={() => setScreen('workspace')}
        >
          <span>Workspace</span>
        </button>

        <button
          className={`nav-btn ${screen === 'agents' ? 'active' : ''}`}
          onClick={() => setScreen('agents')}
        >
          <span>Agents</span>
        </button>

        <button
          className={`nav-btn ${screen === 'approvals' ? 'active' : ''}`}
          onClick={() => setScreen('approvals')}
        >
          <span>Approvals</span>
          {pendingApprovalsCount > 0 && (
            <span className="nav-badge">{pendingApprovalsCount}</span>
          )}
        </button>

        <button
          className={`nav-btn ${screen === 'activity' ? 'active' : ''}`}
          onClick={() => setScreen('activity')}
        >
          <span>Activity</span>
        </button>

        <div className="nav-footer">
          <div className="small muted">Platform Services</div>
          <div className="health-grid">
            {(['ag', 'ar', 'tg', 'llmgw'] as const).map((k) => (
              <div key={k} className="health-pill">
                <span className={`dot ${components[k] ? 'ok' : 'err'}`} />
                <span style={{ textTransform: 'uppercase' }}>{k}</span>
              </div>
            ))}
          </div>
          <div className="small muted mono" title={auth.subject}>
            Principal {auth.subject?.slice(0, 8)}
          </div>
          <button className="btn small" onClick={handleLogout}>
            Sign Out
          </button>
        </div>
      </nav>

      <main className="main-pane">
        {screen === 'workspace' && (
          <WorkspacePage
            defaultAgentId={auth.default_agent_id}
            onPendingCountChange={setPendingApprovalsCount}
          />
        )}

        {screen === 'agents' && (
          <div className="page-scroll">
            <h2 style={{ margin: 0 }}>Agents & Capabilities</h2>
            <div className="card-grid">
              {(agentsData?.agents || []).map((a, idx) => (
                <div key={String(a.id || a.agent_id || idx)} className="panel">
                  <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                    <strong>{String(a.name || a.slug || a.id || 'Agent')}</strong>
                    <span className="pill green">{String(a.status || 'approved')}</span>
                  </div>
                  <div className="mono muted">{String(a.id || a.agent_id || '')}</div>
                  {a.description ? <div className="small">{String(a.description)}</div> : null}
                </div>
              ))}
            </div>
            <h3 style={{ margin: '10px 0 0' }}>Governed Tools (ThinkPixelTG)</h3>
            <div className="card-grid">
              {(agentsData?.tools || []).map((t, idx) => (
                <div key={idx} className="panel">
                  <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                    <strong>
                      {String(t.tool_id)}@{String(t.version)}
                    </strong>
                    <span className={`pill ${t.side_effect ? 'amber' : 'blue'}`}>
                      {String(t.risk)}
                    </span>
                  </div>
                  <div className="small muted">{String(t.description || '')}</div>
                  <div className="small mono muted">Approval: {String(t.approval || 'policy')}</div>
                </div>
              ))}
            </div>
          </div>
        )}

        {screen === 'approvals' && (
          <div className="page-scroll">
            <h2 style={{ margin: 0 }}>Pending & Recent Approvals</h2>
            {allApprovals.length === 0 ? (
              <div className="panel muted">No tool approvals recorded yet.</div>
            ) : (
              allApprovals.map((ap) => (
                <InlineApprovalCard
                  key={ap.id}
                  approval={ap}
                  onDecided={(updated) => {
                    setAllApprovals((prev) =>
                      prev.map((x) => (x.id === updated.id ? updated : x))
                    );
                    setPendingApprovalsCount((c) => Math.max(0, c - 1));
                  }}
                />
              ))
            )}
          </div>
        )}

        {screen === 'activity' && (
          <div className="page-scroll">
            <h2 style={{ margin: 0 }}>Activity & Audit Trail</h2>
            <div className="card-grid">
              <div className="panel">
                <div className="small muted">Governed Runs (AG)</div>
                <div style={{ fontSize: 22, fontWeight: 700 }}>
                  {activityData?.runs?.length ?? 0}
                </div>
              </div>
              <div className="panel">
                <div className="small muted">Governed Tool Calls (TG)</div>
                <div style={{ fontSize: 22, fontWeight: 700 }}>
                  {activityData?.tool_calls?.length ?? 0}
                </div>
              </div>
            </div>
            <h3 style={{ margin: '8px 0 0' }}>Recent Tool Calls</h3>
            {(activityData?.tool_calls || []).map((tc) => (
              <div key={tc.invocation_id} className="tool-card">
                <div className="tool-header">
                  <div>
                    <span className={`pill ${tc.state === 'succeeded' ? 'green' : 'amber'}`}>
                      {tc.state}
                    </span>{' '}
                    <strong>
                      {tc.tool_id}@{tc.version}
                    </strong>
                  </div>
                  <span className="mono muted">
                    Run {tc.run_id.slice(0, 8)} · {new Date(tc.created_at).toLocaleString()}
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </main>
    </div>
  );
}
