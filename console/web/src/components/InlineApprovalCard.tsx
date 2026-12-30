import React, { useState } from 'react';
import { api, ToolApproval } from '../lib/api';

interface Props {
  approval: ToolApproval;
  onDecided: (updated: ToolApproval) => void;
}

export function InlineApprovalCard({ approval, onDecided }: Props) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [reason, setReason] = useState('');

  const isPending = approval.status === 'pending';
  const summary = approval.review_summary || {};
  const repo = typeof summary.repository === 'string' ? summary.repository : undefined;
  const pullNumber =
    typeof summary.pull_number === 'number' || typeof summary.pull_number === 'string'
      ? String(summary.pull_number)
      : undefined;
  const commentBody = typeof summary.body === 'string' ? summary.body : undefined;

  async function decide(decision: 'approved' | 'rejected') {
    setBusy(true);
    setError(null);
    try {
      const updated = await api.decideApproval(
        approval.id,
        decision,
        reason.trim() || (decision === 'approved' ? 'Approved inline in ThinkPixel Workspace' : 'Rejected inline in ThinkPixel Workspace')
      );
      onDecided(updated);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Approval request failed');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div
      className={`approval-card ${!isPending ? 'decided' : ''} ${
        approval.status === 'rejected' ? 'rejected' : ''
      }`}
    >
      <div className="tool-header">
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <span
            className={`pill ${
              isPending
                ? 'amber'
                : approval.status === 'approved' || approval.status === 'consumed'
                ? 'green'
                : 'red'
            }`}
          >
            {isPending ? 'Human Approval Required' : `Approval: ${approval.status.toUpperCase()}`}
          </span>
          <strong>
            {approval.tool_id}@{approval.tool_version}
          </strong>
        </div>
        <span className="mono muted">AG {approval.id.slice(0, 8)}</span>
      </div>

      <div className="small muted">
        {repo && (
          <span>
            Target: <code style={{ color: 'var(--text)' }}>{repo}</code>
            {pullNumber ? ` · PR #${pullNumber}` : ''}
          </span>
        )}
        {!repo && approval.resource_projection?.length > 0 && (
          <span>Resources: {approval.resource_projection.join(', ')}</span>
        )}
        {' · '}
        <span>Arg digest: </span>
        <span className="mono">{approval.argument_digest.slice(0, 12)}…</span>
      </div>

      {commentBody ? (
        <div>
          <div className="small muted" style={{ marginBottom: 4 }}>
            Proposed comment bound to this exact authorization digest:
          </div>
          <div className="approval-preview">{commentBody}</div>
        </div>
      ) : (
        Object.keys(summary).length > 0 && (
          <div className="approval-preview">{JSON.stringify(summary, null, 2)}</div>
        )
      )}

      {error && <div className="error-banner">{error}</div>}

      {isPending ? (
        <div className="approval-actions">
          <button
            className="btn btn-approve"
            disabled={busy}
            onClick={() => decide('approved')}
          >
            {busy ? 'Authorizing…' : 'Approve & Execute'}
          </button>
          <button
            className="btn btn-danger"
            disabled={busy}
            onClick={() => decide('rejected')}
          >
            Reject
          </button>
          <input
            type="text"
            placeholder="Optional note…"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            style={{
              flex: 1,
              minWidth: 180,
              background: 'var(--bg)',
              border: '1px solid var(--border)',
              color: 'var(--text)',
              borderRadius: 6,
              padding: '6px 10px',
            }}
          />
        </div>
      ) : (
        <div className="small muted">
          {approval.decision_reason ? `Note: ${approval.decision_reason} · ` : ''}
          {approval.consumed_at
            ? `Consumed by TG at ${new Date(approval.consumed_at).toLocaleTimeString()}`
            : approval.decided_at
            ? `Decided at ${new Date(approval.decided_at).toLocaleTimeString()}`
            : ''}
        </div>
      )}
    </div>
  );
}
