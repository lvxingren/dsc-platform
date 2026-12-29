// API 客户端：同源 /api 代理（next.config.js rewrites），JWT 存 localStorage，401 自动刷新。
"use client";

const ACCESS_KEY = "dsc_access";
const REFRESH_KEY = "dsc_refresh";
const USER_KEY = "dsc_user";

export interface SessionUser {
  id: number;
  username: string;
  display_name: string;
  role: "admin" | "operator" | "reviewer" | "auditor";
}

export function getUser(): SessionUser | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = localStorage.getItem(USER_KEY);
    return raw ? (JSON.parse(raw) as SessionUser) : null;
  } catch {
    return null;
  }
}

export function isLoggedIn(): boolean {
  return typeof window !== "undefined" && !!localStorage.getItem(ACCESS_KEY);
}

export function logout() {
  localStorage.removeItem(ACCESS_KEY);
  localStorage.removeItem(REFRESH_KEY);
  localStorage.removeItem(USER_KEY);
  window.location.href = "/login";
}

export async function login(username: string, password: string): Promise<SessionUser> {
  const res = await fetch("/api/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ username, password }),
  });
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || "登录失败");
  localStorage.setItem(ACCESS_KEY, body.access);
  localStorage.setItem(REFRESH_KEY, body.refresh);
  localStorage.setItem(USER_KEY, JSON.stringify(body.user));
  return body.user as SessionUser;
}

async function refreshAccess(): Promise<boolean> {
  const refresh = localStorage.getItem(REFRESH_KEY);
  if (!refresh) return false;
  const res = await fetch("/api/auth/refresh", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh }),
  });
  if (!res.ok) return false;
  const body = await res.json();
  localStorage.setItem(ACCESS_KEY, body.access);
  return true;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(method: string, path: string, body?: unknown, retried = false): Promise<T> {
  const headers: Record<string, string> = {};
  const token = localStorage.getItem(ACCESS_KEY);
  if (token) headers["Authorization"] = `Bearer ${token}`;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetch(`/api${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 401 && !retried) {
    if (await refreshAccess()) return request<T>(method, path, body, true);
    logout();
    throw new ApiError(401, "会话已过期");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, (data as { error?: string }).error || `请求失败 ${res.status}`);
  return data as T;
}

export const api = {
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body ?? {}),
  put: <T>(path: string, body?: unknown) => request<T>("PUT", path, body ?? {}),
  del: <T>(path: string) => request<T>("DELETE", path),
};

// ---------------------------------------------------------------------------
// 领域类型（与 Go API 响应对齐）
// ---------------------------------------------------------------------------

export interface DataSource {
  id: number;
  name: string;
  kind: "direct_mysql" | "direct_pg" | "archery";
  host: string;
  port: number;
  username: string;
  base_url: string;
  last_test_at: string | null;
  last_test_ok: boolean | null;
  last_test_msg: string;
  created_at: string;
}

export interface ScanTask {
  id: number;
  datasource_id: number;
  name: string;
  status: "pending" | "expanding" | "running" | "done" | "failed" | "cancelled";
  db_include: string;
  db_exclude: string;
  enable_sampling: boolean;
  sample_rows: number;
  min_confidence: number;
  total_jobs: number;
  done_jobs: number;
  failed_jobs: number;
  error: string;
  created_at: string;
  finished_at: string | null;
}

export interface Finding {
  id: number;
  task_id: number;
  instance: string;
  db_name: string;
  table_name: string;
  table_comment: string;
  column_name: string;
  col_type: string;
  length: number | null;
  nullable: boolean;
  key: string;
  comment: string;
  rule_id: string;
  rule_name: string;
  gb_l1: string;
  gb_l2: string;
  sensitive_pi: boolean;
  gb_level: string;
  gb_general_level: number | null;
  jrt0197_level: string;
  floor_basis: string;
  confidence: number;
  status: string;
  evidence: string;
  fragments: string;
  alternatives: string;
  basis: string;
  review_status: "none" | "pending" | "confirmed" | "rejected" | "regraded";
  updated_by: string;
  updated_at: string | null;
  created_at: string;
}

export interface ReviewRecord {
  id: number;
  finding_id: number;
  reviewer_id: number | null;
  reviewer_name: string;
  action: "confirm" | "reject" | "regrade" | "edit";
  new_level: number | null;
  note: string;
  changes: string;
  created_at: string;
}

export interface Schedule {
  id: number;
  datasource_id: number;
  name: string;
  kind: "interval" | "daily";
  interval_minutes: number;
  daily_time: string;
  db_include: string;
  db_exclude: string;
  enable_sampling: boolean;
  sample_rows: number;
  min_confidence: number;
  enabled: boolean;
  last_run_at: string | null;
  next_run_at: string;
  last_task_id: number | null;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface CatalogItem {
  datasource: DataSource;
  latest_task: ScanTask | null;
  instances: { instance: string; databases: number; tables: number; columns: number }[];
}

export interface RuleView {
  rule_id: string;
  name: string;
  gb_l1: string;
  gb_l2: string;
  sensitive_pi: boolean;
  name_patterns: string[];
  comment_keywords: string[];
  type_prefixes: string[];
  min_len: number | null;
  content_regex: string;
  checkdigit: string;
  basis: string;
  note: string;
  enabled: boolean;
}

export interface CustomRule {
  id: number;
  rule_id: string;
  name: string;
  category: string;
  sensitive_pi: boolean;
  level: number;
  name_regex: string;
  comment_keywords: string[];
  value_regex: string;
  enabled: boolean;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface CustomTestResult {
  compiled: boolean;
  name_hit: boolean;
  comment_hit: boolean;
  type_hit: boolean;
  sample_rows: number;
  content_hits: number;
  content_rate: number;
  confidence: number;
  status: string;
  gb_level: string;
  general_level: number | null;
  floor_basis: string;
  fragments: string[] | null;
  matched: boolean;
  reason: string;
}

export interface Stats {
  datasources: number;
  tasks: number;
  running_tasks: number;
  tables: number;
  columns: number;
  findings: number;
  pending_review: number;
  high_risk_pending: number;
  sensitive_pi: number;
  by_l1: { name: string; count: number }[];
  by_level: { name: string; count: number }[];
  by_status: { name: string; count: number }[];
  by_review: { name: string; count: number }[];
  l1_coverage: { l1: string; count: number; covered: boolean }[];
}

export interface DiffItem {
  instance: string;
  db_name: string;
  table_name: string;
  column_name: string;
  rule_id: string;
  rule_name: string;
  gb_l1: string;
  level: number | null;
  confidence: number;
}

export interface DiffChange extends DiffItem {
  old_rule_id: string;
  old_gb_l1: string;
  old_level: number | null;
  changes: string[]; // level / category / rule
}

export interface TaskDiffResp {
  diff: {
    base_task_id: number;
    target_task_id: number;
    added: DiffItem[];
    removed: DiffItem[];
    changed: DiffChange[];
    added_count: number;
    removed_count: number;
    changed_count: number;
    base_findings: number;
    target_findings: number;
  };
  base_task: ScanTask;
  target_task: ScanTask;
}

export interface APIKey {
  id: number;
  name: string;
  key_prefix: string;
  created_by: string;
  created_at: string;
  revoked_at: string | null;
  last_used_at: string | null;
  calls: number;
}

export interface WebhookConfig {
  enabled: boolean;
  url: string;
  on_done: boolean;
  on_failed: boolean;
}

export interface Gap {
  id: number;
  instance: string;
  db_name: string;
  table_name: string;
  stage: string;
  reason: string;
}

export interface ReportRec {
  id: number;
  task_id: number;
  file_size: number;
  created_at: string;
}

export async function downloadReport(id: number): Promise<void> {
  const token = localStorage.getItem(ACCESS_KEY);
  const res = await fetch(`/api/reports/${id}/download`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) throw new Error("下载失败，报告文件可能已被清理");
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `dsc_report_${id}.xlsx`;
  a.click();
  URL.revokeObjectURL(url);
}

export async function downloadAudit(): Promise<void> {
  const token = localStorage.getItem(ACCESS_KEY);
  const res = await fetch("/api/audit/export", {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) throw new Error("审计导出失败");
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `dsc_audit_${new Date().toISOString().slice(0, 10)}.csv`;
  a.click();
  URL.revokeObjectURL(url);
}

export const KIND_LABEL: Record<string, string> = {
  direct_mysql: "MySQL / MariaDB 直连",
  direct_pg: "PostgreSQL 直连",
  archery: "Archery API 通道",
};

export const ROLE_LABEL: Record<string, string> = {
  admin: "管理员",
  operator: "扫描操作员",
  reviewer: "复核员",
  auditor: "审计员（只读）",
};

export const TASK_STATUS_LABEL: Record<string, string> = {
  pending: "排队中",
  expanding: "展开中",
  running: "扫描中",
  done: "已完成",
  failed: "失败",
  cancelled: "已取消",
};