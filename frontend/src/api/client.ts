import type { AuthIdentity, AuthPermission, AuthRole, AuthUser, BoardManifest, CatalogObject, CatalogObjectSummary, CatalogTree, DataSource, DataSourceDriver, DataSourceTestResult, DataSourceWriteRequest, DevtoolsColumnInfo, DevtoolsRuntimeInfo, DevtoolsTableInfo, EngineInfo, ExternalService, ExternalServiceHealth, QueryDefinition, QueryDefinitionWrite, QueryDraft, QueryExecutionResult, QueryTab, QueryHistoryItem, QueryRecentItem, QueryExecutionStat, Mount, MountWriteRequest, QueryResult, WorkspaceVisit, WorkspaceVisitWrite } from './types';

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

const TOKEN_KEY = 'go-tab.token';

export const authToken = {
  get: () => localStorage.getItem(TOKEN_KEY) ?? '',
  set: (token: string) => localStorage.setItem(TOKEN_KEY, token),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const token = authToken.get();
  const headers = new Headers({
    'Content-Type': 'application/json',
    'X-Request-ID': crypto.randomUUID(),
  });
  new Headers(init?.headers).forEach((value, key) => headers.set(key, value));
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const response = await fetch(path, { ...init, headers });
  if (!response.ok) {
    if (response.status === 401) {
      authToken.clear();
      window.dispatchEvent(new Event('go-tab:unauthorized'));
    }
    let message = `请求失败（${response.status}）`;
    let code = 'request_failed';
    try {
      const body = (await response.json()) as { code?: string; message?: string };
      message = body.message ?? message;
      code = body.code ?? code;
    } catch {
      // 非 JSON 错误响应使用默认提示。
    }
    throw new ApiError(response.status, code, message);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export const api = {
  workspaceVisits: () => request<{ items: WorkspaceVisit[] }>('/api/workspace/visits'),
  recordWorkspaceVisit: (body: WorkspaceVisitWrite) => request<WorkspaceVisit>('/api/workspace/visits', { method: 'POST', body: JSON.stringify(body) }),
  clearWorkspaceVisits: () => request<void>('/api/workspace/visits', { method: 'DELETE' }),
  login: async (username: string, password: string) => {
    const result = await request<{ token: string; identity: AuthIdentity }>('/api/auth/login', { method: 'POST', body: JSON.stringify({ username, password }) });
    authToken.set(result.token);
    return result.identity;
  },
  logout: () => request<void>('/api/auth/logout', { method: 'POST' }).finally(() => authToken.clear()),
  me: () => request<AuthIdentity>('/api/auth/me'),
  permissions: () => request<{ items: AuthPermission[] }>('/api/auth/permissions'),
  users: () => request<{ items: AuthUser[] }>('/api/auth/users'),
  roles: () => request<{ items: AuthRole[] }>('/api/auth/roles'),
  createUser: (body: { username: string; display_name: string; password: string; enabled: boolean; role_ids: number[] }) =>
    request<AuthUser>('/api/auth/users', { method: 'POST', body: JSON.stringify(body) }),
  updateUser: (id: number, body: { username: string; display_name: string; password: string; enabled: boolean; role_ids: number[] }) =>
    request<AuthUser>(`/api/auth/users/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  createRole: (body: { code: string; name: string; description: string; permissions: Array<{ permission_id: number; resource_type: string; resource_id: number }> }) =>
    request<AuthRole>('/api/auth/roles', { method: 'POST', body: JSON.stringify(body) }),
  updateRole: (id: number, body: { code: string; name: string; description: string; permissions: Array<{ permission_id: number; resource_type: string; resource_id: number }> }) =>
    request<AuthRole>(`/api/auth/roles/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  queries: () => request<{ items: QueryDefinition[] }>('/api/queries'),
  queryDefinition: (id: number) => request<QueryDefinition>(`/api/queries/${id}`),
  createQuery: (body: QueryDefinitionWrite) =>
    request<QueryDefinition>('/api/queries', { method: 'POST', body: JSON.stringify(body) }),
  updateQuery: (id: number, body: QueryDefinitionWrite) =>
    request<QueryDefinition>(`/api/queries/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteQuery: (id: number) => request<void>(`/api/queries/${id}`, { method: 'DELETE' }),
  executeQuery: (id: number, params: Record<string, unknown>) =>
    request<QueryExecutionResult>(`/api/queries/${id}/execute`, { method: 'POST', body: JSON.stringify({ params }) }),
  querySessions: () => request<{ items: QueryTab[] }>('/api/query-workbench/sessions'),
  saveQuerySessions: (items: Array<Omit<QueryTab, 'id'>>) => request<{ items: QueryTab[] }>('/api/query-workbench/sessions', { method: 'PUT', body: JSON.stringify({ items }) }),
  executeTemporaryQuery: (body: { title: string; sql: string; data_source_id: number; params: Record<string, unknown>; query_id?: number; signal?: AbortSignal }) =>
    request<{ result: QueryExecutionResult; history: QueryHistoryItem; recent: QueryRecentItem }>('/api/query-workbench/execute', { method: 'POST', body: JSON.stringify(body), signal: body.signal }),
  queryHistory: (kind = 'all') => request<{ items: QueryHistoryItem[] }>(`/api/query-workbench/history?kind=${kind}`),
  favoriteQuery: (body: { title: string; sql: string; data_source_id: number; params: Record<string, unknown>; query_id?: number }) =>
    request<QueryHistoryItem>('/api/query-workbench/favorites', { method: 'POST', body: JSON.stringify(body) }),
  deleteQueryHistory: (id: number) => request<void>(`/api/query-workbench/history/${id}`, { method: 'DELETE' }),
  clearQueryHistory: () => request<void>('/api/query-workbench/history', { method: 'DELETE' }),
  queryRecents: () => request<{ items: QueryRecentItem[] }>('/api/query-workbench/recents'),
  queryStats: () => request<{ items: QueryExecutionStat[] }>('/api/query-workbench/stats'),
  dataSourceDrivers: () => request<DataSourceDriver[]>('/api/data-source-drivers'),
  dataSources: () => request<{ items: DataSource[] }>('/api/data-sources'),
  createDataSource: (body: DataSourceWriteRequest) =>
    request<DataSource>('/api/data-sources', { method: 'POST', body: JSON.stringify(body) }),
  updateDataSource: (id: number, body: DataSourceWriteRequest) =>
    request<DataSource>(`/api/data-sources/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteDataSource: (id: number) => request<void>(`/api/data-sources/${id}`, { method: 'DELETE' }),
  testDataSource: (id: number) =>
    request<DataSourceTestResult>(`/api/data-sources/${id}/test`, { method: 'POST' }),
  catalogTree: (sourceID: number) => request<CatalogTree>(`/api/catalogs/tree?data_source_id=${sourceID}`),
  catalogTables: (sourceID: number, schema: string) =>
    request<{ data_source_id: number; schema: string; items: CatalogObjectSummary[] }>(`/api/catalogs/tables?data_source_id=${sourceID}&schema=${encodeURIComponent(schema)}`),
  catalogObject: (sourceID: number, schema: string, object: string, type: string) =>
    request<CatalogObject>(`/api/catalogs/objects?data_source_id=${sourceID}&schema=${encodeURIComponent(schema)}&object=${encodeURIComponent(object)}&type=${encodeURIComponent(type)}`),
  boards: () => request<{ items: BoardManifest[] }>('/api/boards'),
  boardWidgetDraft: (boardID: string, widgetID: string) =>
    request<QueryDraft>(`/api/boards/${encodeURIComponent(boardID)}/widgets/${encodeURIComponent(widgetID)}/draft`),
  executeBoardWidget: (boardID: string, widgetID: string, params: Record<string, unknown>) =>
    request<QueryExecutionResult>(`/api/boards/${encodeURIComponent(boardID)}/widgets/${encodeURIComponent(widgetID)}/execute`, { method: 'POST', body: JSON.stringify({ params }) }),
  engines: () => request<EngineInfo[]>('/api/mount-engines'),
  mounts: () => request<{ items: Mount[] }>('/api/mounts'),
  createMount: (body: MountWriteRequest) =>
    request<Mount>('/api/mounts', { method: 'POST', body: JSON.stringify(body) }),
  updateMount: (id: number, body: MountWriteRequest) =>
    request<Mount>(`/api/mounts/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteMount: (id: number) => request<void>(`/api/mounts/${id}`, { method: 'DELETE' }),
  query: (id: number, params: Record<string, unknown> = {}) =>
    request<QueryResult>(`/api/mounts/${id}/query`, { method: 'POST', body: JSON.stringify({ params }) }),
  devtoolsRuntime: () => request<DevtoolsRuntimeInfo>('/api/devtools/runtime'),
  devtoolsTables: () => request<{ items: DevtoolsTableInfo[] }>('/api/devtools/schema/tables'),
  devtoolsColumns: (table: string) =>
    request<{ items: DevtoolsColumnInfo[] }>(`/api/devtools/schema/tables/${encodeURIComponent(table)}/columns`),
  externalServices: () => request<{ items: ExternalService[] }>('/api/external-services'),
  externalServiceHealth: (name: string) =>
    request<ExternalServiceHealth>(`/api/external-services/${encodeURIComponent(name)}/health`),
};
