"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight, FileSpreadsheet, Search, Pencil, History } from "lucide-react";
import { api, Finding, ReviewRecord, ScanTask, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, KV, LevelBadge, Modal, Select } from "@/components/ui";
import { useDialog } from "@/components/dialog";
import FindingEditModal from "@/components/finding-edit-modal";

const REVIEW_ACTION_LABEL: Record<string, string> = {
  confirm: "确认", reject: "驳回", regrade: "改级", edit: "人工更新",
};
const CHANGE_FIELD_LABEL: Record<string, string> = {
  gb_l1: "一级类别", gb_l2: "二级类别", gb_general_level: "级别",
};

const REVIEW_LABEL: Record<string, { text: string; tone: "slate" | "amber" | "green" | "red" | "purple" }> = {
  none: { text: "自动判定", tone: "slate" },
  pending: { text: "待复核", tone: "amber" },
  confirmed: { text: "已确认", tone: "green" },
  rejected: { text: "已驳回", tone: "red" },
  regraded: { text: "人工改级", tone: "purple" },
};

const PAGE_SIZE = 50;

export default function FindingsPage() {
  return (
    <Suspense fallback={<Empty text="加载中…" />}>
      <FindingsInner />
    </Suspense>
  );
}

function FindingsInner() {
  const params = useSearchParams();
  const [tasks, setTasks] = useState<ScanTask[]>([]);
  const [filters, setFilters] = useState({
    task_id: params.get("task_id") || "",
    gb_l1: "",
    gb_level: "",
    review_status: "",
    keyword: "",
  });
  const [items, setItems] = useState<Finding[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(0);
  const [detail, setDetail] = useState<Finding | null>(null);
  const [reviews, setReviews] = useState<ReviewRecord[]>([]);
  const [editOpen, setEditOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [l1Options, setL1Options] = useState<string[]>([]);
  const dialog = useDialog();
  const canReport = ["admin", "operator", "reviewer"].includes(getUser()?.role || "");
  const canEdit = ["admin", "reviewer"].includes(getUser()?.role || "");

  // 详情打开时拉取复核/更新历史
  useEffect(() => {
    if (!detail) { setReviews([]); return; }
    api.get<{ finding: Finding; reviews: ReviewRecord[] }>(`/findings/${detail.id}`)
      .then((d) => { setReviews(d.reviews || []); setDetail(d.finding); })
      .catch(() => {});
  }, [detail?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    api.get<{ items: ScanTask[] }>("/tasks").then((d) => setTasks(d.items || [])).catch(() => {});
    api.get<{ appendix_b_l1: string[] }>("/rules").then((d) => setL1Options(d.appendix_b_l1 || [])).catch(() => {});
  }, []);

  const load = useCallback(() => {
    const q = new URLSearchParams();
    if (filters.task_id) q.set("task_id", filters.task_id);
    if (filters.gb_l1) q.set("gb_l1", filters.gb_l1);
    if (filters.gb_level) q.set("gb_level", filters.gb_level);
    if (filters.review_status) q.set("review_status", filters.review_status);
    if (filters.keyword.trim()) q.set("keyword", filters.keyword.trim());
    q.set("limit", String(PAGE_SIZE));
    q.set("offset", String(page * PAGE_SIZE));
    api.get<{ items: Finding[]; total: number }>(`/findings?${q}`)
      .then((d) => { setItems(d.items || []); setTotal(d.total); })
      .catch((e) => setError(e.message));
  }, [filters, page]);
  useEffect(load, [load]);

  function set(k: string, v: string) {
    setPage(0);
    setFilters((f) => ({ ...f, [k]: v }));
  }

  async function genReport() {
    if (!filters.task_id) {
      await dialog.alert("请先在筛选条中选择任务，再生成报告。", { tone: "warning", title: "生成报告" });
      return;
    }
    try {
      await api.post(`/tasks/${filters.task_id}/report`);
      await dialog.alert("报告已生成，请到报告中心下载。", { tone: "success", title: "生成报告" });
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "生成失败", { tone: "error", title: "生成报告" });
    }
  }

  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">分类分级清单</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            全量识别结果 · GB/T 43697-2024 附录 B 分类 + 附录 H 一般数据分级 · 共 {total} 条
          </p>
        </div>
        {canReport && (
          <Button variant="secondary" onClick={genReport} disabled={!filters.task_id}>
            <FileSpreadsheet size={15} /> 导出 xlsx 报告
          </Button>
        )}
      </div>
      <ErrorMsg error={error} />

      {/* 筛选条 */}
      <div className="panel p-4 grid md:grid-cols-6 gap-3">
        <Select value={filters.task_id} onChange={(e) => set("task_id", e.target.value)}>
          <option value="">全部任务</option>
          {tasks.map((t) => (
            <option key={t.id} value={t.id}>#{t.id} {t.name || ""}</option>
          ))}
        </Select>
        <Select value={filters.gb_l1} onChange={(e) => set("gb_l1", e.target.value)}>
          <option value="">全部一级类别</option>
          {l1Options.map((l) => <option key={l} value={l}>{l}</option>)}
        </Select>
        <Select value={filters.gb_level} onChange={(e) => set("gb_level", e.target.value)}>
          <option value="">全部级别</option>
          {[1, 2, 3, 4].map((l) => <option key={l} value={l}>一般数据 {l} 级</option>)}
        </Select>
        <Select value={filters.review_status} onChange={(e) => set("review_status", e.target.value)}>
          <option value="">全部状态</option>
          {Object.entries(REVIEW_LABEL).map(([k, v]) => <option key={k} value={k}>{v.text}</option>)}
        </Select>
        <div className="md:col-span-2 relative">
          <Search size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
          <Input
            className="pl-8"
            placeholder="按库/表/字段/注释关键字过滤…"
            value={filters.keyword}
            onChange={(e) => set("keyword", e.target.value)}
          />
        </div>
      </div>

      <Card>
        {items.length === 0 ? (
          <Empty text="无匹配记录" />
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[900px]">
                <thead>
                  <tr className="border-b border-slate-100">
                    <th className="th">位置</th>
                    <th className="th">字段 / 类型</th>
                    <th className="th">命中规则</th>
                    <th className="th">国标分类</th>
                    <th className="th">级别</th>
                    <th className="th">置信度</th>
                    <th className="th">状态</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((f) => (
                    <tr
                      key={f.id}
                      className="border-b border-slate-50 hover:bg-slate-50/60 cursor-pointer"
                      onClick={() => setDetail(f)}
                    >
                      <td className="td text-xs">
                        <div className="text-slate-500">{f.instance}</div>
                        <div className="font-mono">{f.db_name}.{f.table_name}</div>
                      </td>
                      <td className="td">
                        <div className="font-mono text-xs font-medium">{f.column_name}</div>
                        <div className="font-mono text-xs text-slate-400">{f.col_type}</div>
                      </td>
                      <td className="td">
                        <Badge tone={f.sensitive_pi ? "red" : "blue"}>{f.rule_name}</Badge>
                        <div className="text-xs text-slate-400 mt-0.5">{f.rule_id}</div>
                      </td>
                      <td className="td text-xs max-w-52">
                        <div>{f.gb_l1}</div>
                        <div className="text-slate-400 truncate" title={f.gb_l2}>{f.gb_l2}</div>
                      </td>
                      <td className="td"><LevelBadge level={f.gb_general_level} /></td>
                      <td className="td tabular-nums text-sm">{(f.confidence * 100).toFixed(0)}%</td>
                      <td className="td">
                        <Badge tone={REVIEW_LABEL[f.review_status]?.tone || "slate"}>
                          {REVIEW_LABEL[f.review_status]?.text || f.review_status}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="flex items-center justify-between mt-4 text-sm text-slate-500">
              <span className="text-xs tabular-nums">第 {page + 1}/{pages} 页 · 共 {total} 条</span>
              <div className="flex gap-2">
                <Button size="sm" variant="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>
                  <ChevronLeft size={14} /> 上一页
                </Button>
                <Button size="sm" variant="secondary" disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>
                  下一页 <ChevronRight size={14} />
                </Button>
              </div>
            </div>
          </>
        )}
      </Card>

      <Modal open={!!detail} onClose={() => setDetail(null)} title={detail ? `${detail.db_name}.${detail.table_name}.${detail.column_name}` : ""} wide>
        {detail && (
          <div>
            <KV k="实例 / 库 / 表" v={`${detail.instance} / ${detail.db_name} / ${detail.table_name}${detail.table_comment ? `（${detail.table_comment}）` : ""}`} />
            <KV k="字段类型" v={<span className="font-mono text-xs">{detail.col_type}{detail.comment ? ` · 注释：${detail.comment}` : ""}</span>} />
            <KV k="命中规则" v={`${detail.rule_id} ${detail.rule_name}`} />
            <KV k="国标分类" v={`${detail.gb_l1} → ${detail.gb_l2}${detail.sensitive_pi ? "（敏感个人信息）" : ""}`} />
            <KV k="分级" v={<span className="flex items-center gap-2"><LevelBadge level={detail.gb_general_level} />{detail.gb_level && <span className="text-xs text-slate-400">{detail.gb_level}</span>}</span>} />
            <KV k="JR/T 0197 建议值" v={<span className="text-xs">{detail.jrt0197_level || "—"}（仅建议映射，待合规确认）</span>} />
            <KV k="置信度" v={<span className="tabular-nums">{(detail.confidence * 100).toFixed(0)}%</span>} />
            <KV k="判定证据" v={<span className="text-xs leading-5">{detail.evidence}</span>} />
            <KV k="脱敏片段" v={detail.fragments ? <span className="font-mono text-xs">{detail.fragments}</span> : <span className="text-xs text-slate-400">无</span>} />
            <KV k="下限条款依据" v={<span className="text-xs leading-5">{detail.floor_basis || "—"}</span>} />
            {detail.alternatives && <KV k="备选规则" v={<span className="text-xs">{detail.alternatives}</span>} />}
            <KV k="国标依据" v={<span className="text-xs leading-5 text-slate-500">{detail.basis}</span>} />
            {detail.updated_by && (
              <KV k="最后人工更新" v={<span className="text-xs text-amber-600">{detail.updated_by} · {detail.updated_at ? new Date(detail.updated_at).toLocaleString("zh-CN", { hour12: false }) : ""}</span>} />
            )}

            {reviews.length > 0 && (
              <div className="mt-4 border-t border-slate-100 pt-3">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-500 mb-2">
                  <History size={13} /> 复核 / 更新历史（{reviews.length}）
                </div>
                <div className="space-y-2">
                  {reviews.map((r) => {
                    let changes: { field: string; old: unknown; new: unknown }[] = [];
                    try { changes = r.changes ? JSON.parse(r.changes) : []; } catch { /* 忽略 */ }
                    return (
                      <div key={r.id} className="rounded-md bg-slate-50 p-2.5 text-xs">
                        <div className="flex items-center gap-2 flex-wrap">
                          <Badge tone={r.action === "reject" ? "red" : r.action === "edit" ? "purple" : "green"}>
                            {REVIEW_ACTION_LABEL[r.action] || r.action}
                          </Badge>
                          <span className="font-medium text-slate-700">{r.reviewer_name || "未知用户"}</span>
                          <span className="text-slate-400">{new Date(r.created_at).toLocaleString("zh-CN", { hour12: false })}</span>
                          {r.new_level != null && r.action !== "edit" && <span className="text-slate-500">→ {r.new_level} 级</span>}
                        </div>
                        {changes.length > 0 && (
                          <div className="mt-1 text-slate-500">
                            {changes.map((c, i) => (
                              <span key={i} className="mr-3">
                                {CHANGE_FIELD_LABEL[c.field] || c.field}：{String(c.old ?? "—")} → {String(c.new ?? "—")}
                              </span>
                            ))}
                          </div>
                        )}
                        {r.note && <div className="mt-1 text-slate-500">说明：{r.note}</div>}
                      </div>
                    );
                  })}
                </div>
              </div>
            )}

            {canEdit && (
              <div className="mt-4 flex justify-end border-t border-slate-100 pt-3">
                <Button variant="secondary" onClick={() => setEditOpen(true)}>
                  <Pencil size={14} /> 人工更新（类别 / 级别）
                </Button>
              </div>
            )}
          </div>
        )}
      </Modal>

      <FindingEditModal
        finding={detail}
        open={editOpen}
        onClose={() => setEditOpen(false)}
        onSaved={() => {
          load();
          if (detail) {
            api.get<{ finding: Finding; reviews: ReviewRecord[] }>(`/findings/${detail.id}`)
              .then((d) => { setDetail(d.finding); setReviews(d.reviews || []); })
              .catch(() => {});
          }
        }}
        categories={l1Options}
      />
    </div>
  );
}