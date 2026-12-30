import React, { useEffect, useRef, useState } from 'react';
import {
  api,
  SessionDetail,
  SessionSummary,
  ToolApproval,
  ToolCallSummary,
} from '../lib/api';
import { InlineApprovalCard } from '../components/InlineApprovalCard';

interface ChatItem {
  id: string;
  kind: 'user' | 'assistant' | 'lifecycle';
  text: string;
  meta?: string;
  timestamp: string;
}

interface Props {
  defaultAgentId?: string;
  onPendingCountChange: (count: number) => void;
}

export function WorkspacePage({ defaultAgentId, onPendingCountChange }: Props) {
  const [sessions, setSessions] = useState<SessionSummary[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detail, setDetail] = useState<SessionDetail | null>(null);
  const [messages, setMessages] = useState<ChatItem[]>([]);
  const [streamingText, setStreamingText] = useState<string>('');
  const [input, setInput] = useState('');
  const [busySend, setBusySend] = useState(false);
  const [busyNew, setBusyNew] = useState(false);
  const [busyDestroy, setBusyDestroy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const timelineEndRef = useRef<HTMLDivElement>(null);

  async function refreshSessions(selectFirstIfNone = false) {
    try {
      const res = await api.listSessions();
      const items = res.items || [];
      setSessions(items);
      if (selectFirstIfNone && !selectedId && items.length > 0) {
        setSelectedId(items[0].session_id);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load sessions');
    }
  }

  useEffect(() => {
    refreshSessions(true);
  }, []);

  useEffect(() => {
    if (!selectedId) return;
    let closed = false;
    setMessages([]);
    setStreamingText('');
    setError(null);

    api
      .getSession(selectedId)
      .then((d) => {
        if (!closed) {
          setDetail(d);
          const pending = (d.approvals || []).filter((a) => a.status === 'pending').length;
          onPendingCountChange(pending);
        }
      })
      .catch((e) => {
        if (!closed) setError(e instanceof Error ? e.message : 'Failed to load session');
      });

    const es = new EventSource(`/api/v1/sessions/${encodeURIComponent(selectedId)}/stream`, {
      withCredentials: true,
    });

    es.addEventListener('workspace.snapshot', (ev) => {
      if (closed) return;
      try {
        const snap = JSON.parse((ev as MessageEvent).data) as SessionDetail;
        setDetail(snap);
        const pending = (snap.approvals || []).filter((a) => a.status === 'pending').length;
        onPendingCountChange(pending);
        setSessions((prev) =>
          prev.map((s) => (s.session_id === snap.session.session_id ? snap.session : s))
        );
      } catch {
        // ignore malformed snapshot
      }
    });

    const handleRuntimeEvent = (raw: string, eventTypeHint?: string) => {
      if (closed) return;
      try {
        const env = JSON.parse(raw) as {
          type?: string;
          event_type?: string;
          sequence?: number;
          payload?: Record<string, unknown>;
          occurred_at?: string;
        };
        const kind = env.type || env.event_type || eventTypeHint || '';
        const payload = env.payload || (env as Record<string, unknown>);
        const ts = env.occurred_at || new Date().toISOString();

        if (kind === 'assistant.message.delta') {
          const chunk = typeof payload.text === 'string' ? payload.text : '';
          if (chunk) setStreamingText((prev) => prev + chunk);
        } else if (kind === 'assistant.message.completed') {
          const text = typeof payload.text === 'string' ? payload.text : '';
          setStreamingText('');
          if (text) {
            setMessages((prev) => {
              const id = `asst-${env.sequence || Date.now()}-${text.slice(0, 12)}`;
              if (prev.some((m) => m.id === id)) return prev;
              return [...prev, { id, kind: 'assistant', text, timestamp: ts }];
            });
          }
        } else if (kind === 'compute.destroyed' || (kind === 'sandbox.state_changed' && payload.action === 'compute.destroyed')) {
          setMessages((prev) => {
            const id = `destroyed-${env.sequence || ts}`;
            if (prev.some((m) => m.id === id)) return prev;
            return [
              ...prev,
              {
                id,
                kind: 'lifecycle',
                text: 'Compute environment destroyed in Kubernetes — durable checkpoint preserved',
                timestamp: ts,
              },
            ];
          });
        } else if (kind === 'compute.restored' || (kind === 'sandbox.state_changed' && payload.action === 'compute.restored')) {
          setMessages((prev) => {
            const id = `restored-${env.sequence || ts}`;
            if (prev.some((m) => m.id === id)) return prev;
            return [
              ...prev,
              {
                id,
                kind: 'lifecycle',
                text: 'Session restored from signed checkpoint onto fresh compute',
                timestamp: ts,
              },
            ];
          });
        } else if (kind === 'checkpoint.committed') {
          const cid = typeof payload.checkpoint_id === 'string' ? payload.checkpoint_id : '';
          setMessages((prev) => {
            const id = `cp-${env.sequence || cid}`;
            if (prev.some((m) => m.id === id)) return prev;
            return [
              ...prev,
              {
                id,
                kind: 'lifecycle',
                text: `Signed checkpoint committed (${cid ? cid.slice(0, 8) : 'durable'})`,
                timestamp: ts,
              },
            ];
          });
        }
      } catch {
        // ignore non-json event
      }
    };

    for (const evType of [
      'assistant.message.delta',
      'assistant.message.completed',
      'execution.started',
      'execution.completed',
      'execution.failed',
      'checkpoint.committed',
      'compute.destroyed',
      'compute.restored',
      'sandbox.state_changed',
      'session.state_changed',
      'ar.event',
      'message',
    ]) {
      es.addEventListener(evType, (ev) => {
        handleRuntimeEvent((ev as MessageEvent).data, evType);
      });
    }

    return () => {
      closed = true;
      es.close();
    };
  }, [selectedId]);

  useEffect(() => {
    timelineEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, streamingText, detail?.approvals?.length, detail?.tool_calls?.length]);

  async function handleNewSession() {
    setBusyNew(true);
    setError(null);
    try {
      const created = await api.createSession();
      const sid = String(created.session_id || created.id || '');
      await refreshSessions(false);
      if (sid) setSelectedId(sid);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to create session');
    } finally {
      setBusyNew(false);
    }
  }

  async function handleSend(e?: React.FormEvent) {
    e?.preventDefault();
    if (!selectedId || !input.trim() || busySend) return;
    const text = input.trim();
    setBusySend(true);
    setError(null);
    setInput('');
    setMessages((prev) => [
      ...prev,
      {
        id: `user-${Date.now()}`,
        kind: 'user',
        text,
        timestamp: new Date().toISOString(),
      },
    ]);
    try {
      await api.sendMessage(selectedId, text, defaultAgentId);
      const updated = await api.getSession(selectedId);
      setDetail(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send message');
    } finally {
      setBusySend(false);
    }
  }

  async function handleDestroyCompute() {
    if (!selectedId || busyDestroy) return;
    setBusyDestroy(true);
    setError(null);
    try {
      await api.destroyCompute(selectedId);
      const updated = await api.getSession(selectedId);
      setDetail(updated);
      await refreshSessions(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to destroy compute');
    } finally {
      setBusyDestroy(false);
    }
  }

  const sess = detail?.session;
  const isSuspended = sess?.state === 'SUSPENDED';
  const isRunning = sess?.state === 'ACTIVE' || sess?.state === 'PROVISIONING';
  const hasLiveCompute = Boolean(sess?.active_sandbox_id) && !isSuspended;

  const toolCalls: ToolCallSummary[] = detail?.tool_calls || [];
  const approvals: ToolApproval[] = detail?.approvals || [];

  return (
    <div className="workspace-grid">
      <aside className="session-list">
        <div className="session-list-header">
          <span style={{ fontWeight: 600 }}>Sessions</span>
          <button className="btn btn-primary small" disabled={busyNew} onClick={handleNewSession}>
            {busyNew ? 'Creating…' : '+ New'}
          </button>
        </div>
        <div className="session-items">
          {sessions.length === 0 && (
            <div className="muted small" style={{ padding: 12 }}>
              No durable sessions yet. Click <strong>+ New</strong> to start a governed workspace.
            </div>
          )}
          {sessions.map((s) => (
            <button
              key={s.session_id}
              className={`session-card ${selectedId === s.session_id ? 'selected' : ''}`}
              onClick={() => setSelectedId(s.session_id)}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span className="mono">{s.session_id.slice(0, 8)}</span>
                <span
                  className={`pill ${
                    s.state === 'ACTIVE'
                      ? 'blue'
                      : s.state === 'SUSPENDED'
                      ? 'purple'
                      : s.state === 'READY' || s.state === 'IDLE'
                      ? 'green'
                      : 'amber'
                  }`}
                  style={{ fontSize: 10, padding: '1px 7px' }}
                >
                  {s.state}
                </span>
              </div>
              <div className="small muted">
                Gen {s.execution_generation} · {s.head_checkpoint_id ? 'Checkpoint saved' : 'Fresh'}
              </div>
            </button>
          ))}
        </div>
      </aside>

      <section className="session-main">
        {!selectedId ? (
          <div className="page-scroll" style={{ justifyContent: 'center', alignItems: 'center' }}>
            <div className="panel" style={{ maxWidth: 460, textAlign: 'center' }}>
              <h3 style={{ margin: 0 }}>ThinkPixel Workspace</h3>
              <p className="muted" style={{ margin: 0 }}>
                Create a durable Session to run a governed agent inside disposable Kata compute,
                approve side effects inline, destroy its sandbox, and continue seamlessly.
              </p>
              <div>
                <button className="btn btn-primary" disabled={busyNew} onClick={handleNewSession}>
                  {busyNew ? 'Provisioning…' : 'Start New Workspace Session'}
                </button>
              </div>
            </div>
          </div>
        ) : (
          <>
            <header className="compute-banner">
              <div className="compute-meta">
                <div>
                  <div className="small muted">Logical Session</div>
                  <div className="mono" style={{ fontWeight: 600 }}>
                    {sess?.session_id || selectedId}
                  </div>
                </div>

                <span
                  className={`pill ${
                    isRunning
                      ? 'blue'
                      : isSuspended
                      ? 'purple'
                      : hasLiveCompute
                      ? 'green'
                      : 'amber'
                  }`}
                >
                  <span
                    className={`dot ${
                      isRunning || hasLiveCompute ? 'ok' : isSuspended ? 'warn' : ''
                    }`}
                  />
                  {isSuspended
                    ? 'Compute Destroyed (Suspended)'
                    : isRunning
                    ? `Executing · Gen ${sess?.execution_generation}`
                    : hasLiveCompute
                    ? `Kata Sandbox Live · Gen ${sess?.execution_generation}`
                    : `${sess?.state || 'Loading'} · Gen ${sess?.execution_generation ?? 0}`}
                </span>

                {sess?.active_sandbox_id && !isSuspended && (
                  <span className="pill mono" title={sess.active_sandbox_ref}>
                    Sandbox {sess.active_sandbox_id.slice(0, 8)}
                  </span>
                )}

                {sess?.head_checkpoint_id && (
                  <span className="pill green mono">
                    Checkpoint {sess.head_checkpoint_id.slice(0, 8)}
                  </span>
                )}
              </div>

              <div style={{ display: 'flex', gap: 8 }}>
                <button
                  className="btn btn-danger"
                  disabled={busyDestroy || isRunning || isSuspended || !sess}
                  onClick={handleDestroyCompute}
                  title="Physically delete the Kata Sandbox & Pod in Kubernetes while preserving the signed durable checkpoint"
                >
                  {busyDestroy ? 'Destroying…' : 'Destroy Compute'}
                </button>
              </div>
            </header>

            <div className="timeline">
              {error && <div className="error-banner">{error}</div>}

              {messages.length === 0 && toolCalls.length === 0 && approvals.length === 0 && (
                <div className="panel" style={{ maxWidth: 680 }}>
                  <div style={{ fontWeight: 600 }}>Try the governed PR review demonstration</div>
                  <div className="small muted">
                    Ask the agent to inspect pull request #1 and post a review comment. ThinkPixelTG
                    will allow the read, pause the comment for your inline ThinkPixelAG approval,
                    and let you destroy compute before continuing the conversation.
                  </div>
                  <div>
                    <button
                      className="btn small"
                      onClick={() =>
                        setInput(
                          'Review pull request #1 on bdobrica/thinkpixel-tg-demo-scratch-20261229 using github.pull.get, then post a concise review comment using github.pull.comment.'
                        )
                      }
                    >
                      Prefill PR #1 Review Prompt
                    </button>
                  </div>
                </div>
              )}

              {messages.map((m) =>
                m.kind === 'lifecycle' ? (
                  <div key={m.id} className="lifecycle-divider">
                    <span>{m.text}</span>
                  </div>
                ) : (
                  <div key={m.id} className={`msg-card ${m.kind}`}>
                    <div className="msg-role">
                      <span>{m.kind === 'user' ? 'You' : 'Agent (Codex in Kata)'}</span>
                      <span>{new Date(m.timestamp).toLocaleTimeString()}</span>
                    </div>
                    <div className="msg-body">{m.text}</div>
                  </div>
                )
              )}

              {streamingText && (
                <div className="msg-card assistant">
                  <div className="msg-role">
                    <span>Agent (streaming…)</span>
                  </div>
                  <div className="msg-body">{streamingText}</div>
                </div>
              )}

              {toolCalls.map((tc) => (
                <div key={tc.invocation_id} className="tool-card">
                  <div className="tool-header">
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <span
                        className={`pill ${
                          tc.state === 'succeeded'
                            ? 'green'
                            : tc.state === 'waiting_for_approval'
                            ? 'amber'
                            : tc.state === 'failed' || tc.state === 'denied'
                            ? 'red'
                            : 'blue'
                        }`}
                      >
                        {tc.state}
                      </span>
                      <strong>
                        {tc.tool_id}@{tc.version}
                      </strong>
                    </div>
                    <span className="mono muted">
                      TG {tc.invocation_id.slice(0, 8)} · Run {tc.run_id.slice(0, 8)}
                    </span>
                  </div>
                  {tc.result && (
                    <div className="approval-preview">
                      {JSON.stringify(tc.result, null, 2)}
                    </div>
                  )}
                  {tc.error_code && (
                    <div className="small" style={{ color: '#f87171' }}>
                      Error: {tc.error_code}
                    </div>
                  )}
                </div>
              ))}

              {approvals.map((ap) => (
                <InlineApprovalCard
                  key={ap.id}
                  approval={ap}
                  onDecided={(updated) => {
                    setDetail((prev) =>
                      prev
                        ? {
                            ...prev,
                            approvals: prev.approvals.map((a) =>
                              a.id === updated.id ? updated : a
                            ),
                          }
                        : prev
                    );
                  }}
                />
              ))}

              {detail?.executions && detail.executions.length > 0 && (
                <div className="small muted mono" style={{ paddingTop: 6 }}>
                  Executions:{' '}
                  {detail.executions
                    .map(
                      (ex) =>
                        `Gen ${ex.generation} (${ex.state}${
                          ex.sandbox_id ? ` · sandbox ${ex.sandbox_id.slice(0, 8)}` : ''
                        }${ex.run_reference ? ` · run ${ex.run_reference.slice(0, 8)}` : ''})`
                    )
                    .join('  →  ')}
                </div>
              )}

              <div ref={timelineEndRef} />
            </div>

            <form className="composer" onSubmit={handleSend}>
              <textarea
                placeholder={
                  isSuspended
                    ? 'Compute is destroyed — send a message to restore from checkpoint onto fresh Kata compute…'
                    : 'Ask the agent to inspect a pull request, explain findings, or continue work…'
                }
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault();
                    handleSend();
                  }
                }}
              />
              <button
                type="submit"
                className="btn btn-primary"
                disabled={busySend || isRunning || !input.trim()}
              >
                {busySend ? 'Dispatching…' : isSuspended ? 'Restore & Send' : 'Send'}
              </button>
            </form>
          </>
        )}
      </section>
    </div>
  );
}
