"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { CheckCircle2, XCircle, ArrowUpDown, ShieldAlert, ListChecks, Database, ChevronRight } from "lucide-react";
import { api, Finding, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, KV, LevelBadge, Select, Textarea } from "@/components/ui";
import { useDialog } from "@/components/dialog";

interface ReviewRec {
  id: number;
  action: string;
  new_level: number | null;
  note: string;
  created_at: string;
}

const REVIEW_ACTION_LABEL: Record<string, string> = {
  confirm: "确认",
  reject: "驳回",
  regrade: "改级",
};

export default function ReviewPage() {
  const [items, setItems] = useState<Finding[]>([]);
  const [total, setTotal] = useState(0);
  const [current, setCurrent] = useState<Finding | null>(null);
  const [reviews, setReviews] = useState<ReviewRec[]>([]);
  const [note, setNote] = useState("");
  const [newLevel, setNewLevel] = useState("4");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [batchNote, setBatchNote] = useState("");
  const [collapsedDb, setCollapsedDb] = useState<Set<string>>(new Set());
  const [collapsedCat, setCollapsedCat] = useState<Set<string>>(new Set());
  const dialog = useDialog();
  const canReview = ["admin", "reviewer"].includes(getUser()?.role || "");

  const load = useCallback((keepId?: number) => {
    api.get<{ items: Finding[]; total: number }>("/findings?review_status=pending&limit=1000")
      .then((d) => {
        const list = d.items || [];
        setItems(list);
        setTotal(d.total);
        setCurrent((prev) => {
          const id = keepId ?? prev?.id;
          return list.find((f) => f.id === id) || list[0] || null;
        });
      })
      .catch((e) => setError(e.message));
  }, []);

  useEffect(() => { load(); }, [load]);

  // 按库 → 分类分级两级分组：库组按待复核数降序，类组按级别降序（高危优先）
  const groups = useMemo(() => {
    type Cat = { key: string; l1: string; level: number; items: Finding[] };
    type Db = { key: string; instance: string; db: string; count: number; cats: Map<string, Cat> };
    const dbMap = new Map<string, Db>();
    for (const f of items) {
      const dbKey = `${f.instance}\u0000${f.db_name}`;
      let g = dbMap.get(dbKey);
      if (!g) {
        g = { key: dbKey, instance: f.instance, db: f.db_name, count: 0, cats: new Map() };
        dbMap.set(dbKey, g);
      }
      g.count++;
      const catKey = `${dbKey}\u0000${f.gb_l1}\u0000${f.gb_general_level}`;
      let c = g.cats.get(catKey);
      if (!c) {
        c = { key: catKey, l1: f.gb_l1, level: f.gb_general_level ?? 0, items: [] };
        g.cats.set(catKey, c);
      }
      c.items.push(f);
    }
    return Array.from(dbMap.values())
      .map((g) => ({
        ...g,
        cats: Array.from(g.cats.values()).sort((a, b) => b.level - a.level || b.items.length - a.items.length),
      }))
      .sort((a, b) => b.count - a.count);
  }, [items]);
  const catCount = groups.reduce((n, g) => n + g.cats.length, 0);

  function toggleSet(set: Set<string>, key: string): Set<string> {
    const next = new Set(set);
    if (next.has(key)) next.delete(key); else next.add(key);
    return next;
  }

  function selectGroup(list: Finding[]) {
    const ids = list.map((f) => f.id);
    const all = ids.every((id) => selected.has(id));
    setSelected((prev) => {
      const next = new Set(prev);
      for (const id of ids) { if (all) next.delete(id); else next.add(id); }
      return next;
    });
  }

  useEffect(() => {
    if (!current) { setReviews([]); return; }
    api.get<{ reviews: ReviewRec[] }>(`/findings/${current.id}`)
      .then((d) => setReviews(d.reviews || [])).catch(() => {});
    setNote("");
  }, [current?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  async function act(action: "confirm" | "reject" | "regrade") {
    if (!current) return;
    setBusy(true);
    setError(null);
    try {
      await api.post(`/findings/${current.id}/review`, {
        action,
        new_level: action === "regrade" ? parseInt(newLevel, 10) : 0,
        note,
      });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "操作失败");
    } finally {
      setBusy(false);
    }
  }

  function toggle(id: number) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id); else next.add(id);
      return next;
    });
  }

  async function batchAct(action: "confirm" | "reject") {
    if (selected.size === 0) return;
    if (!batchNote.trim()) {
      await dialog.alert("批量复核必须填写说明，写入每条复核记录与审计日志。", { tone: "warning", title: "批量复核" });
      return;
    }
    const label = action === "confirm" ? "确认" : "驳回";
    const ok = await dialog.confirm(`对选中的 ${selected.size} 条记录批量${label}？\n说明：${batchNote.trim()}`, {
      title: `批量${label}`,
      danger: action === "reject",
      okText: `批量${label}`,
    });
    if (!ok) return;
    setBusy(true);
    setError(null);
    try {
      const d = await api.post<{ updated: number }>("/findings/batch-review", {
        ids: Array.from(selected), action, note: batchNote.trim(),
      });
      setSelected(new Set());
      setBatchNote("");
      load();
      await dialog.alert(`已批量${label} ${d.updated} 条，逐条写入复核记录与审计。`, { tone: "success", title: `批量${label}` });
    } catch (e) {
      setError(e instanceof Error ? e.message : "批量操作失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">复核工作台</h1>
        <p className="text-xs text-slate-400 mt-0.5">
          纯内容强命中降档待人工复核 · 确认/驳回/改级全部写入复核记录与审计日志
        </p>
      </div>
      <ErrorMsg error={error} />
      <div className="grid lg:grid-cols-5 gap-5">
        {/* 待复核队列 */}
        <div className="lg:col-span-2">
          <Card
            title={`待复核队列（${total}）`}
            extra={canReview && items.length > 0 ? (
              <button
                className="text-xs text-brand-600 hover:underline"
                onClick={() => setSelected(selected.size === items.length ? new Set() : new Set(items.map((f) => f.id)))}
              >
                {selected.size === items.length ? "清空选择" : "全选"}
              </button>
            ) : undefined}
          >
            {canReview && selected.size > 0 && (
              <div className="mb-3 rounded-md border border-brand-200 bg-brand-50/60 p-3 space-y-2">
                <div className="text-xs font-medium text-brand-700 flex items-center gap-1.5">
                  <ListChecks size={14} /> 已选 {selected.size} 条
                </div>
                <Textarea
                  rows={2}
                  placeholder="批量复核说明（必填，写入每条留痕）"
                  value={batchNote}
                  onChange={(e) => setBatchNote(e.target.value)}
                />
                <div className="flex gap-2">
                  <Button size="sm" disabled={busy} onClick={() => batchAct("confirm")}>
                    <CheckCircle2 size={14} /> 批量确认
                  </Button>
                  <Button size="sm" variant="danger" disabled={busy} onClick={() => batchAct("reject")}>
                    <XCircle size={14} /> 批量驳回
                  </Button>
                </div>
              </div>
            )}
            {items.length === 0 ? (
              <Empty text="暂无待复核记录" />
            ) : (
              <div className="max-h-[65vh] overflow-y-auto -mx-1 px-1 space-y-3">
                <div className="text-xs text-slate-400">
                  按库展示 · {groups.length} 个库 · {catCount} 个分类分级组（高危优先）
                  {total > items.length && ` · 仅加载前 ${items.length} 条`}
                </div>
                {groups.map((g) => (
                  <div key={g.key}>
                    <button
                      className="w-full flex items-center gap-2 rounded-md bg-slate-100/80 px-3 py-2 text-left hover:bg-slate-100"
                      onClick={() => setCollapsedDb((s) => toggleSet(s, g.key))}
                    >
                      <ChevronRight size={14} className={`shrink-0 text-slate-400 transition-transform ${collapsedDb.has(g.key) ? "" : "rotate-90"}`} />
                      <Database size={14} className="shrink-0 text-brand-600" />
                      <span className="text-[13px] font-medium text-slate-800 truncate">{g.db}</span>
                      <span className="text-[11px] text-slate-400 truncate">{g.instance}</span>
                      <span className="ml-auto shrink-0 rounded-full bg-white border border-slate-200 px-2 py-0.5 text-[11px] tabular-nums text-slate-500">{g.count}</span>
                    </button>
                    {!collapsedDb.has(g.key) && (
                      <div className="mt-1.5 ml-3 space-y-2 border-l border-slate-200 pl-3">
                        {g.cats.map((c) => (
                          <div key={c.key}>
                            <div className="flex items-center gap-2 px-1 py-1">
                              <button
                                className="flex items-center gap-1.5 min-w-0 flex-1 text-left"
                                onClick={() => setCollapsedCat((s) => toggleSet(s, c.key))}
                              >
                                <ChevronRight size={12} className={`shrink-0 text-slate-400 transition-transform ${collapsedCat.has(c.key) ? "" : "rotate-90"}`} />
                                <span className="text-xs font-medium text-slate-600 truncate">{c.l1}</span>
                                <LevelBadge level={c.level} />
                                <span className="text-[11px] text-slate-400 tabular-nums">{c.items.length}</span>
                              </button>
                              {canReview && (
                                <button
                                  className="shrink-0 text-[11px] text-brand-600 hover:underline"
                                  onClick={() => selectGroup(c.items)}
                                >
                                  {c.items.every((f) => selected.has(f.id)) ? "取消本组" : "选本组"}
                                </button>
                              )}
                            </div>
                            {!collapsedCat.has(c.key) && (
                              <div className="mt-1 space-y-1.5">
                                {c.items.map((f) => (
                                  <div
                                    key={f.id}
                                    className={`w-full text-left rounded-md border p-2.5 transition-colors cursor-pointer ${
                                      current?.id === f.id
                                        ? "border-brand-500 bg-brand-50/50"
                                        : "border-slate-200 hover:border-brand-300"
                                    }`}
                                    onClick={() => setCurrent(f)}
                                  >
                                    <div className="flex items-center justify-between gap-2">
                                      <div className="flex items-center gap-2 min-w-0">
                                        {canReview && (
                                          <input
                                            type="checkbox"
                                            className="h-4 w-4 shrink-0 accent-brand-600"
                                            checked={selected.has(f.id)}
                                            onClick={(e) => e.stopPropagation()}
                                            onChange={() => toggle(f.id)}
                                          />
                                        )}
                                        <span className="font-mono text-xs font-medium text-slate-800 truncate">
                                          {f.table_name}.{f.column_name}
                                        </span>
                                      </div>
                                      <span className="shrink-0 text-[11px] text-slate-400 tabular-nums">{(f.confidence * 100).toFixed(0)}%</span>
                                    </div>
                                    <div className="mt-1 flex items-center gap-2 text-xs text-slate-400">
                                      <Badge tone={f.sensitive_pi ? "red" : "blue"}>{f.rule_name}</Badge>
                                      {f.sensitive_pi && <span className="text-red-500">敏感个人信息</span>}
                                    </div>
                                  </div>
                                ))}
                              </div>
                            )}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>

        {/* 证据面板 */}
        <div className="lg:col-span-3">
          {!current ? (
            <Card><Empty text="从左侧选择一条待复核记录" /></Card>
          ) : (
            <Card
              title={`${current.db_name}.${current.table_name}.${current.column_name}`}
              extra={<Badge tone={current.sensitive_pi ? "red" : "blue"}>{current.rule_id} {current.rule_name}</Badge>}
            >
              <div className="space-y-4">
                <div>
                  <KV k="实例 / 库 / 表" v={`${current.instance} / ${current.db_name} / ${current.table_name}`} />
                  <KV k="字段类型" v={<span className="font-mono text-xs">{current.col_type}{current.comment ? ` · 注释：${current.comment}` : ""}</span>} />
                  <KV k="国标分类" v={`${current.gb_l1} → ${current.gb_l2}${current.sensitive_pi ? "（敏感个人信息）" : ""}`} />
                  <KV k="分级" v={<span className="flex items-center gap-2"><LevelBadge level={current.gb_general_level} />{current.gb_level && <span className="text-xs text-slate-400">{current.gb_level}</span>}</span>} />
                  <KV k="JR/T 0197 建议值" v={<span className="text-xs">{current.jrt0197_level || "—"}（仅建议映射，待合规确认）</span>} />
                  <KV k="置信度" v={<span className="tabular-nums font-medium">{(current.confidence * 100).toFixed(0)}%</span>} />
                  <KV k="判定证据" v={<span className="text-xs leading-5">{current.evidence}</span>} />
                  <KV k="脱敏片段" v={current.fragments ? <span className="font-mono text-xs">{current.fragments}</span> : <span className="text-xs text-slate-400">无（口令/生物识别类零片段纪律）</span>} />
                  <KV k="下限条款依据" v={<span className="text-xs leading-5">{current.floor_basis || "—"}</span>} />
                  {current.alternatives && <KV k="备选规则" v={<span className="text-xs">{current.alternatives}</span>} />}
                  <KV k="国标依据" v={<span className="text-xs leading-5 text-slate-500">{current.basis}</span>} />
                </div>

                {reviews.length > 0 && (
                  <div className="rounded-md bg-slate-50 p-3">
                    <div className="text-xs font-medium text-slate-500 mb-2">历史复核记录</div>
                    {reviews.map((r) => (
                      <div key={r.id} className="text-xs text-slate-600 py-1 border-b border-slate-100 last:border-0">
                        <Badge tone="slate">{REVIEW_ACTION_LABEL[r.action] || r.action}</Badge>
                        {r.new_level != null && <span className="ml-1.5">→ {r.new_level} 级</span>}
                        {r.note && <span className="ml-1.5 text-slate-400">{r.note}</span>}
                        <span className="ml-1.5 text-slate-300">{new Date(r.created_at).toLocaleString("zh-CN")}</span>
                      </div>
                    ))}
                  </div>
                )}

                {canReview ? (
                  <div className="border-t border-slate-100 pt-4 space-y-3">
                    <Textarea
                      rows={2}
                      placeholder="复核意见（可选，写入复核记录与审计日志）"
                      value={note}
                      onChange={(e) => setNote(e.target.value)}
                    />
                    <div className="flex flex-wrap items-center gap-2">
                      <Button disabled={busy} onClick={() => act("confirm")}>
                        <CheckCircle2 size={15} /> 确认
                      </Button>
                      <Button variant="danger" disabled={busy} onClick={() => act("reject")}>
                        <XCircle size={15} /> 驳回
                      </Button>
                      <div className="flex items-center gap-1.5 ml-2">
                        <Select className="w-40" value={newLevel} onChange={(e) => setNewLevel(e.target.value)}>
                          {[1, 2, 3, 4].map((l) => (
                            <option key={l} value={l}>改为一般数据 {l} 级</option>
                          ))}
                        </Select>
                        <Button variant="secondary" disabled={busy} onClick={() => act("regrade")}>
                          <ArrowUpDown size={14} /> 改级
                        </Button>
                      </div>
                    </div>
                    <p className="text-xs text-slate-400 flex items-start gap-1.5">
                      <ShieldAlert size={13} className="mt-0.5 shrink-0" />
                      改级仅限一般数据 1-4 级；重要/核心数据判定须走人工专项流程（附录 G 口径），平台不做自动判定。
                    </p>
                  </div>
                ) : (
                  <p className="text-xs text-amber-600 border-t border-slate-100 pt-3">
                    当前角色无复核权限（需要 admin / reviewer）。
                  </p>
                )}
              </div>
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}