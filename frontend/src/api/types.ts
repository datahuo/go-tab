export type EngineID = string;

export interface WorkspaceVisit {
  id: number;
  user_id: number;
  path: string;
  title: string;
  last_visited_at: string;
}

export interface WorkspaceVisitWrite {
  path: string;
  title: string;
}

export interface QueryParameter {
  type: 'string' | 'number' | 'boolean' | 'null';
  required: boolean;
  default?: unknown;
}

export interface QueryDefinition {
  id: number;
  name: string;
  description: string;
  data_source_id: number;
  sql: string;
  param_schema: Record<string, QueryParameter>;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface QueryDefinitionWrite {
  name: string;
  description: string;
  data_source_id: number;
  sql: string;
  param_schema: Record<string, QueryParameter>;
  enabled: boolean;
}

export interface QueryExecutionResult {
  columns: ResultColumn[];
  rows: Array<Record<string, unknown>>;
  truncated: boolean;
}

export interface QueryDraft {
  title: string;
  sql: string;
  data_source_id: number;
  params: Record<string, unknown>;
  query_id: number;
}

export interface QueryTab {
  id: number;
  title: string;
  sql: string;
  data_source_id: number;
  params: Record<string, unknown>;
  favorite_id: number;
  position: number;
}

export interface QueryHistoryItem {
  id: number;
  kind: 'favorite' | 'history';
  title: string;
  sql: string;
  data_source_id: number;
  params: Record<string, unknown>;
  query_id: number;
  executed_at: string;
}

export interface QueryRecentItem extends Omit<QueryHistoryItem, 'kind' | 'query_id'> {}

export interface QueryExecutionStat { day: string; successes: number; failures: number; total_millis: number }

export interface AuthIdentity {
  user_id: number;
  username: string;
  display_name: string;
  roles: string[];
  capabilities: string[];
}

export interface AuthUser {
  id: number;
  username: string;
  display_name: string;
  enabled: boolean;
  role_ids: number[];
  created_at: string;
  updated_at: string;
}

export interface AuthRole {
  id: number;
  code: string;
  name: string;
  description: string;
  permissions: Array<{ permission_id: number; resource_type: string; resource_id: number }>;
}

export interface AuthPermission { id: number; code: string; name: string; description: string }

export interface DataSourceConnection {
  host?: string;
  port?: number;
  database?: string;
  username?: string;
  password?: string;
  sqlite_path?: string;
}

export interface DataSourceConnectionField {
  name: keyof DataSourceConnection;
  label: string;
  type: 'text' | 'number' | 'password';
  required: boolean;
  placeholder?: string;
}

export interface DataSourceDriver {
  id: string;
  name: string;
  description: string;
  supports_catalog: boolean;
  connection_fields: DataSourceConnectionField[];
}

export interface DataSource {
  id: number;
  name: string;
  description: string;
  driver: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface DataSourceWriteRequest {
  name: string;
  description: string;
  driver: string;
  dsn?: string;
  connection?: DataSourceConnection;
  enabled: boolean;
}

export interface DataSourceTestResult {
  status: 'ok';
  driver: string;
  latency_ms: number;
}

export interface CatalogObjectSummary {
  name: string;
  type: 'table' | 'view';
}

export interface CatalogSchema {
  name: string;
  objects: CatalogObjectSummary[];
}

export interface CatalogTree {
  data_source_id: number;
  name: string;
  driver: string;
  schemas: CatalogSchema[];
}

export interface CatalogColumn {
  name: string;
  type: string;
  nullable: boolean;
  primary_key: boolean;
  comment: string;
  default?: string;
}

export interface CatalogIndex {
  name: string;
  unique: boolean;
  columns: string[];
}

export interface CatalogObject {
  data_source_id: number;
  schema: string;
  name: string;
  type: 'table' | 'view';
  comment: string;
  columns: CatalogColumn[];
  indexes: CatalogIndex[];
}

export interface EngineInfo {
  id: EngineID;
  name: string;
  description: string;
}

export interface ColumnConfig {
  field: string;
  title: string;
  width?: number;
  align?: 'left' | 'center' | 'right';
  format?: 'text' | 'number' | 'currency' | 'percent' | 'datetime';
}

export interface EngineConfig {
  columns: ColumnConfig[];
  [key: string]: unknown;
}

export interface Mount {
  id: number;
  name: string;
  description: string;
  engine: EngineID;
  sql: string;
  params: Record<string, string | number | boolean | null>;
  config: EngineConfig;
  created_at: string;
  updated_at: string;
}

export interface MountWriteRequest {
  name: string;
  description: string;
  engine: EngineID;
  sql: string;
  params: Record<string, string | number | boolean | null>;
  config: EngineConfig;
}

export interface BoardBinding {
  query_key: string;
  params: Record<string, unknown>;
}

export interface BoardWidget {
  id: string;
  type: 'metric' | 'table';
  title: string;
  description: string;
  format: string;
  order: number;
  binding: BoardBinding;
}

export interface BoardManifest {
  id: string;
  version: number;
  name: string;
  description: string;
  order: number;
  required_permission: string;
  widgets: BoardWidget[];
}

export interface ResultColumn {
  field: string;
  title: string;
  type: 'text' | 'number' | 'boolean' | 'datetime';
}

export interface QueryResult {
  columns: ResultColumn[];
  rows: Array<Record<string, unknown>>;
  truncated: boolean;
}

export interface DevtoolsRuntimeInfo {
  version: string;
  go_version: string;
  os: string;
  arch: string;
  pid: number;
  started_at: string;
  uptime_seconds: number;
  database_driver: string;
  database_target: string;
  schema_version: number;
}

export interface DevtoolsTableInfo {
  name: string;
  type: 'table' | 'view';
  rows: number;
}

export interface DevtoolsColumnInfo {
  name: string;
  type: string;
  nullable: boolean;
  default_value: string;
  primary_key: number;
  comment: string;
}

export interface ExternalServiceEntryPoint {
  label: string;
  path: string;
  description: string;
}

export interface ExternalService {
  name: string;
  display_name: string;
  description: string;
  base_url: string;
  enabled: boolean;
  health_path: string;
  icon: string;
  capabilities: string[];
  entry_points: ExternalServiceEntryPoint[];
}

export interface ExternalServiceHealth {
  name: string;
  healthy: boolean;
  status: number;
  latency_ms: number;
  message: string;
}
