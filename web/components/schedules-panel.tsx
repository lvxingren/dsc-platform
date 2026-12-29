"use client";

// 定时扫描计划面板：列表 + 新建/编辑 + 立即执行 + 启停 + 删除。

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { CalendarClock, Plus, Play, Pencil, Trash2 } from "lucide-react";
import { api, DataSource, Schedule, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, Modal, Select } from "./ui";
import { useDialog } from "./dialog";

function fmtTime(s: string | null): string {
  if (!s) return "—";
  return new Date(s).toLocaleString("zh-CN", { hour12: false });
}

function scheduleDesc(s: Schedule): string {
  return s.kind === "interval" ? `每 ${s.interval_minutes} 分钟` : `每天 ${s.daily_time}`;
}

export default function SchedulesPanel() {
  const [items, setItems] = useState<Schedule[]>([]);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<Schedule | null>(null);
  const [busy, setBusy] = useState<number | null>(null);
  const dialog = useDialog();
  const canOperate = ["admin", "operator"].includes(getUser()?.role || "");

  const load = useCallback(() => {
    api.get<{ items: Schedule[] }>("/schedules").then((d) => setItems(d.items || [])).catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    load();
    api.get<{ items: DataSource[] }>("/datasources").then((d) => setSources(d.items || [])).catch(() => {});
    const timer = setInterval(load, 10000);
    return () => clearInterval(timer);
  }, [load]);

  const sourceName = (id: number) => sources.find((s) => s.id === id)?.name || `#${id}`;

  async function trigger(s: Schedule) {
    setBusy(s.id);
    try {
      const t = await api.post<{ id: number }>(`/schedules/${s.id}/trigger`);
      await dialog.alert(`已创建任务 #${t.id}，可在「扫描任务」标签页查看进度。`, { tone: "success", title: "立即执行" });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "触发失败", { tone: "error" });
    } finally {
      setBusy(null);
    }
  }

  async function toggle(s: Schedule) {
    setBusy(s.id);
    try {
      await api.put(`/schedules/${s.id}`, { ...s, enabled: !s.enabled });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "操作失败", { tone: "error" });
    } finally {
      setBusy(null);
    }
  }

  async function remove(s: Schedule) {
    const ok = await dialog.confirm(`确认删除定时计划「${s.name || scheduleDesc(s)}」？\n已产生的扫描任务与结果保留。`, {
      title: "删除定时计划", danger: true, okText: "删除",
    });
    if (!ok) return;
    try {
      await api.del(`/schedules/${s.id}`);
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "删除失败", { tone: "error" });
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-xs text-slate-400">
          到点自动创建扫描任务（多 worker 行锁抢占，不重复触发）· 支持固定间隔与每日定点两种模式
        </p>
        {canOperate && (
          <Button onClick={() => { setEditing(null); setOpen(true); }}>
            <Plus size={14} /> 新建计划
          </Button>
        )}
      </div>
      <ErrorMsg error={error} />

      {items.length === 0 ? (
        <Card><Empty text="暂无定时计划。新建后 worker 每 30 秒检查一次到点计划并自动扫描。" /></Card>
      ) : (
        <Card>
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">计划</th><th className="th">数据源</th><th className="th">周期</th>
                <th className="th">下次执行</th><th className="th">上次执行</th><th className="th">状态</th>
                {canOperate && <th className="th">操作</th>}
              </tr>
            </thead>
            <tbody>
              {items.map((s) => (
                <tr key={s.id} className="border-b border-slate-50 hover:bg-slate-50/60">
                  <td className="td">
                    <div className="flex items-center gap-1.5 font-medium text-slate-800">
                      <CalendarClock size={14} className="text-brand-500" />{s.name || "未命名计划"}
                    </div>
                    <div className="text-xs text-slate-400 mt-0.5">创建人 {s.created_by || "—"}</div>
                  </td>
                  <td className="td text-xs">{sourceName(s.datasource_id)}</td>
                  <td className="td text-xs">{scheduleDesc(s)}</td>
                  <td className="td text-xs tabular-nums">{s.enabled ? fmtTime(s.next_run_at) : "—"}</td>
                  <td className="td text-xs tabular-nums">
                    {fmtTime(s.last_run_at)}
                    {s.last_task_id && (
                      <Link href={`/tasks?task_id=${s.last_task_id}`} className="ml-1.5 text-brand-600 hover:underline">#{s.last_task_id}</Link>
                    )}
                  </td>
                  <td className="td">{s.enabled ? <Badge tone="green">启用</Badge> : <Badge tone="slate">停用</Badge>}</td>
                  {canOperate && (
                    <td className="td">
                      <div className="flex items-center gap-2">
                        <button onClick={() => trigger(s)} disabled={busy === s.id} className="text-slate-400 hover:text-brand-600" title="立即执行一次">
                          <Play size={14} />
                        </button>
                        <button
                          onClick={() => toggle(s)}
                          disabled={busy === s.id}
                          className={`relative h-5 w-9 rounded-full transition-colors ${s.enabled ? "bg-brand-500" : "bg-slate-300"}`}
                          title={s.enabled ? "点击停用" : "点击启用"}
                        >
                          <span className={`absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all ${s.enabled ? "left-[18px]" : "left-0.5"}`} />
                        </button>
                        <button onClick={() => { setEditing(s); setOpen(true); }} className="text-slate-400 hover:text-brand-600" title="编辑">
                          <Pencil size={14} />
                        </button>
                        <button onClick={() => remove(s)} className="text-slate-400 hover:text-red-600" title="删除">
                          <Trash2 size={14} />
                        </button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}

      <ScheduleModal
        open={open}
        onClose={() => setOpen(false)}
        onSaved={load}
        editing={editing}
        sources={sources}
      />
    </div>
  );
}

function ScheduleModal({ open, onClose, onSaved, editing, sources }: {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  editing: Schedule | null;
  sources: DataSource[];
}) {
  const [datasourceId, setDatasourceId] = useState("");
  const [name, setName] = useState("");
  const [kind, setKind] = useState<"interval" | "daily">("daily");
  const [interval, setInterval] = useState(1440);
  const [dailyTime, setDailyTime] = useState("02:00");
  const [sampling, setSampling] = useState(true);
  const [sampleRows, setSampleRows] = useState(200);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError(null);
    if (editing) {
      setDatasourceId(String(editing.datasource_id));
      setName(editing.name);
      setKind(editing.kind);
      setInterval(editing.interval_minutes);
      setDailyTime(editing.daily_time);
      setSampling(editing.enable_sampling);
      setSampleRows(editing.sample_rows);
    } else {
      setDatasourceId(sources[0] ? String(sources[0].id) : "");
      setName("");
      setKind("daily");
      setInterval(1440);
      setDailyTime("02:00");
      setSampling(true);
      setSampleRows(200);
    }
  }, [open, editing, sources]);

  async function save() {
    setSaving(true);
    setError(null);
    try {
      const body = {
        datasource_id: Number(datasourceId),
        name: name.trim(),
        kind,
        interval_minutes: interval,
        daily_time: dailyTime,
        enable_sampling: sampling,
        sample_rows: sampleRows,
        min_confidence: editing?.min_confidence ?? 0.3,
        db_include: editing?.db_include ?? "",
        db_exclude: editing?.db_exclude ?? "",
        enabled: editing?.enabled ?? true,
      };
      if (editing) {
        await api.put(`/schedules/${editing.id}`, body);
      } else {
        await api.post("/schedules", body);
      }
      onSaved();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "保存失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title={editing ? `编辑定时计划 #${editing.id}` : "新建定时扫描计划"}>
      <div className="space-y-3">
        <div>
          <label className="label">数据源 *</label>
          <Select value={datasourceId} onChange={(e) => setDatasourceId(e.target.value)}>
            {sources.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </Select>
        </div>
        <div>
          <label className="label">计划名称</label>
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="如：生产库每日低峰扫描" />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="label">调度模式 *</label>
            <Select value={kind} onChange={(e) => setKind(e.target.value as "interval" | "daily")}>
              <option value="daily">每天定点</option>
              <option value="interval">固定间隔</option>
            </Select>
          </div>
          {kind === "daily" ? (
            <div>
              <label className="label">每日时间（HH:MM）*</label>
              <Input value={dailyTime} onChange={(e) => setDailyTime(e.target.value)} placeholder="02:00" />
            </div>
          ) : (
            <div>
              <label className="label">间隔（分钟，≥1）*</label>
              <Input type="number" min={1} value={interval} onChange={(e) => setInterval(Number(e.target.value))} />
            </div>
          )}
        </div>
        <div className="grid grid-cols-2 gap-3">
          <label className="flex items-center gap-2 text-sm text-slate-600 cursor-pointer">
            <input type="checkbox" checked={sampling} onChange={(e) => setSampling(e.target.checked)} className="h-4 w-4 rounded border-slate-300" />
            启用采样识别
          </label>
          <div>
            <label className="label">采样行数（1-1000）</label>
            <Input type="number" min={1} max={1000} value={sampleRows} onChange={(e) => setSampleRows(Number(e.target.value))} />
          </div>
        </div>
        <ErrorMsg error={error} />
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={save} disabled={saving || !datasourceId}>{saving ? "保存中…" : editing ? "保存修改" : "创建计划"}</Button>
        </div>
      </div>
    </Modal>
  );
}