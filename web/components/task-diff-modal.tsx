"use client";

import { useEffect, useState } from "react";
import { Plus, Minus, ArrowUpDown } from "lucide-react";
import { api, ScanTask, TaskDiffResp, DiffItem } from "@/lib/api";
import { Badge, Empty, ErrorMsg, LevelBadge, Modal } from "@/components/ui";

const CHANGE_LABEL: Record<string, string> = {
  level: "级别", category: "类别", rule: "命中规则",
};

function loc(f: DiffItem) {
  return `${f.db_name}.${f.table_name}.${f.column_name}`;
}

export default function TaskDiffModal({ task, onClose }: { task: ScanTask | null; onClose: () => void }) {
  const [data, setData] = useState<TaskDiffResp | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!task) { setData(null); setError(null); return; }
    setLoading(true);
    api.get<TaskDiffResp>(`/tasks/${task.id}/diff`)
      .then(setData)
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  }, [task?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  const d = data?.diff;
  return (
    <Modal open={!!task} onClose={onClose} title={`任务 #${task?.id} 与上次扫描对比`} wide>
      {loading ? (
        <Empty text="对比中…" />
      ) : error ? (
        <ErrorMsg error={error} />
      ) : !d ? (
        <Empty text="暂无对比数据" />
      ) : (
        <div className="space-y-4">
          <p className="text-xs text-slate-400">
            基准：任务 #{d.base_task_id}（{data!.base_task.name || "未命名"}，{d.base_findings} 条）
            → 本次：任务 #{d.target_task_id}（{d.target_findings} 条）
          </p>
          <div className="grid grid-cols-3 gap-3">
            <div className="rounded-md border border-emerald-200 bg-emerald-50 px-3 py-2.5">
              <div className="text-xs text-emerald-700 flex items-center gap-1"><Plus size={13} /> 新增识别</div>
              <div className="text-xl font-semibold tabular-nums text-emerald-800">{d.added_count}</div>
            </div>
            <div className="rounded-md border border-slate-200 bg-slate-50 px-3 py-2.5">
              <div className="text-xs text-slate-500 flex items-center gap-1"><Minus size={13} /> 消失字段</div>
              <div className="text-xl font-semibold tabular-nums text-slate-700">{d.removed_count}</div>
            </div>
            <div className="rounded-md border border-amber-200 bg-amber-50 px-3 py-2.5">
              <div className="text-xs text-amber-700 flex items-center gap-1"><ArrowUpDown size={13} /> 判定变化</div>
              <div className="text-xl font-semibold tabular-nums text-amber-800">{d.changed_count}</div>
            </div>
          </div>

          {d.added_count === 0 && d.removed_count === 0 && d.changed_count === 0 && (
            <Empty text="两次扫描识别结果完全一致，无增量变化" />
          )}

          {d.added.length > 0 && (
            <DiffTable title={`新增识别（${d.added_count}）`} tone="green" rows={d.added} />
          )}
          {d.changed.length > 0 && (
            <div>
              <div className="text-sm font-medium text-slate-700 mb-2">判定变化（{d.changed_count}）</div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-slate-100">
                    <th className="th">字段</th>
                    <th className="th">变化项</th>
                    <th className="th">改前</th>
                    <th className="th">改后</th>
                  </tr>
                </thead>
                <tbody>
                  {d.changed.map((c, i) => (
                    <tr key={i} className="border-b border-slate-50">
                      <td className="td font-mono text-xs">{loc(c)}</td>
                      <td className="td">
                        {c.changes.map((k) => <Badge key={k} tone="amber">{CHANGE_LABEL[k] || k}</Badge>)}
                      </td>
                      <td className="td text-xs text-slate-500">
                        {c.old_gb_l1} · <LevelBadge level={c.old_level} /> · {c.old_rule_id}
                      </td>
                      <td className="td text-xs">
                        {c.gb_l1} · <LevelBadge level={c.level} /> · {c.rule_id}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {d.removed.length > 0 && (
            <DiffTable title={`消失字段（${d.removed_count}，本次未再命中）`} tone="slate" rows={d.removed} />
          )}
          {(d.added_count > 500 || d.removed_count > 500 || d.changed_count > 500) && (
            <p className="text-xs text-slate-400">每类至多展示 500 条明细，计数为全量。</p>
          )}
        </div>
      )}
    </Modal>
  );
}

function DiffTable({ title, tone, rows }: { title: string; tone: "green" | "slate"; rows: DiffItem[] }) {
  return (
    <div>
      <div className="text-sm font-medium text-slate-700 mb-2">{title}</div>
      <table className="w-full">
        <thead>
          <tr className="border-b border-slate-100">
            <th className="th">字段</th>
            <th className="th">规则</th>
            <th className="th">类别</th>
            <th className="th">级别</th>
            <th className="th">置信度</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((f, i) => (
            <tr key={i} className="border-b border-slate-50">
              <td className="td font-mono text-xs">{loc(f)}</td>
              <td className="td"><Badge tone={tone}>{f.rule_id} {f.rule_name}</Badge></td>
              <td className="td text-xs">{f.gb_l1}</td>
              <td className="td"><LevelBadge level={f.level} /></td>
              <td className="td text-xs tabular-nums">{(f.confidence * 100).toFixed(0)}%</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}