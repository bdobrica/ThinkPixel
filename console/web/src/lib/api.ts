export interface AuthMe {
  authenticated: boolean;
  subject?: string;
  tenant_id?: string;
  roles?: string[];
  expires_at?: string;
  default_agent_id?: string;
}

export interface SessionSummary {
  session_id: string;
  state: string;
  state_version: number;
  execution_generation: number;
  agent_id: string;
  agent_version_id: string;
  workspace_id?: string;
  current_execution_id?: string;
  head_checkpoint_id?: string;
  active_sandbox_id?: string;
  active_sandbox_ref?: string;
  active_sandbox_state?: string;
  created_at: string;
  updated_at: string;
}

export interface ExecutionSummary {
  execution_id: string;
  session_id: string;
  generation: number;
  state: string;
  run_reference?: string;
  sandbox_id?: string;
  provider_reference?: string;
  sandbox_state?: string;
  created_at: string;
  terminal_at?: string;
}

export interface ToolApproval {
  id: string;
  tenant_id: string;
  run_id: string;
  invocation_id: string;
  agent_id: string;
  agent_version: string;
  tool_id: string;
  tool_version: string;
  operation: string;
  connector_type: string;
  resource_projection: string[];
  argument_digest: string;
  resource_digest: string;
  review_summary?: Record<string, unknown>;
  status: 'pending' | 'approved' | 'rejected' | 'expired' | 'consumed';
  decision?: string;
  decision_reason?: string;
  decided_by?: string;
  decided_at?: string;
  consumed_at?: string;
  expires_at: string;
  created_at: string;
}

export interface ToolCallSummary {
  invocation_id: string;
  run_id: string;
  tool_call_id: string;
  tool_id: string;
  version: string;
  state: string;
  result?: Record<string, unknown>;
  error_code?: string | null;
  created_at: string;
  updated_at: string;
}

export interface SessionDetail {
  session: SessionSummary;
  executions: ExecutionSummary[];
  approvals: ToolApproval[];
  tool_calls: ToolCallSummary[];
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
    ...init,
  });
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    const errMsg =
      data && typeof data === 'object' && 'error' in data && typeof (data as { error: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `HTTP ${res.status}`;
    throw new Error(errMsg);
  }
  return data as T;
}

export const api = {
  me: () => request<AuthMe>('/api/v1/auth/me'),
  login: (token: string) =>
    request<AuthMe>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ token }),
    }),
  logout: () => request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),
  status: () => request<{ components: Record<string, boolean>; default_agent_id?: string }>('/api/v1/status'),
  agents: () => request<{ agents: { items?: Array<Record<string, unknown>> }; tools: { items?: Array<Record<string, unknown>> }; models: { items?: Array<Record<string, unknown>> } }>('/api/v1/agents'),
  listSessions: () => request<{ items: SessionSummary[] }>('/api/v1/sessions'),
  createSession: () => request<Record<string, unknown>>('/api/v1/sessions', { method: 'POST' }),
  getSession: (id: string) => request<SessionDetail>(`/api/v1/sessions/${encodeURIComponent(id)}`),
  sendMessage: (sessionId: string, input: string, agentId?: string) =>
    request<{ session_id: string; run: Record<string, unknown>; execution: Record<string, unknown> }>(
      `/api/v1/sessions/${encodeURIComponent(sessionId)}/messages`,
      {
        method: 'POST',
        body: JSON.stringify({ input, agent_id: agentId || '' }),
      }
    ),
  destroyCompute: (sessionId: string) =>
    request<SessionSummary>(`/api/v1/sessions/${encodeURIComponent(sessionId)}/destroy-compute`, {
      method: 'POST',
    }),
  listApprovals: (status?: string) =>
    request<{ items: ToolApproval[] }>(
      `/api/v1/approvals${status ? `?status=${encodeURIComponent(status)}` : ''}`
    ),
  decideApproval: (approvalId: string, decision: 'approved' | 'rejected', reason: string) =>
    request<ToolApproval>(`/api/v1/approvals/${encodeURIComponent(approvalId)}/decision`, {
      method: 'POST',
      body: JSON.stringify({ decision, reason }),
    }),
  activity: () =>
    request<{
      runs: { items?: Array<Record<string, unknown>> };
      tool_calls: { items?: ToolCallSummary[] };
      llmgw: Record<string, unknown>;
    }>('/api/v1/activity'),
};
