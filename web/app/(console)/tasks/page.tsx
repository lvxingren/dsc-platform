"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus, FileSpreadsheet, AlertTriangle, Ban, GitCompare } from "lucide-react";
import { api, DataSource, Gap, ScanTask, TASK_STATUS_LABEL, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, Modal, Progress, Select } from "@/components/ui";
import { useDialog } from "@/components/dialog";
import TaskDiffModal from "@/components/task-diff-modal";

const STATUS_TONE: Record<string, "blue" | "green" | "red" | "amber" | "slate"> = {
  pending: "slate",
  expanding: "blue",
  running: "blue",
  done: "green",
  failed: "red",
  cancelled: "slate",
};

export default function TasksPage() {
  const [items, setItems] = useState<ScanTask[]>([]);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [gapsTask, setGapsTask] = useState<ScanTask | null>(null);
  const [diffTask, setDiffTask] = useState<ScanTask | null>(null);
  const dialog = useDialog();
  const canOperate = ["admin", "operator"].includes(getUser()?.role || "");
  const canReport = ["admin", "operator", "reviewer"].includes(getUser()?.role || "");

  const load = useCallback(() => {
    api.get<{ items: ScanTask[] }>("/tasks").then((d) => setItems(d.items || [])).catch((e) => setError(e.message));
  }, []);

  useEffect(() => {
    load();
    api.get<{ items: DataSource[] }>("/datasources").then((d) => setSources(d.items || [])).catch(() => {});
    const timer = setInterval(load, 5000);
    return () => clearInterval(timer);
  }, [load]);

  async function cancel(t: ScanTask) {
    const ok = await dialog.confirm(`确认取消任务 #${t.id}？\n已完成的表级结果保留，未执行的子任务不再派发。`, {
      title: "取消扫描任务",
      danger: true,
      okText: "取消任务",
      cancelText: "继续扫描",
    });
    if (!ok) return;
    try {
      await api.post(`/tasks/${t.id}/cancel`);
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "取消失败", { tone: "error" });
    }
  }

  async function genReport(t: ScanTask) {
    try {
      await api.post(`/tasks/${t.id}/report`);
      await dialog.alert("报告已生成，请到报告中心下载。", { tone: "success", title: "生成报告" });
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "生成失败", { tone: "error", title: "生成报告" });
    }
  }

  const srcName = (id: number) => sources.find((s) => s.id === id)?.name || `#${id}`;

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">扫描任务</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            表级子任务由分布式 worker 抢占执行（SKIP LOCKED），崩溃自动重派
          </p>
        </div>
        {canOperate && (
          <Button onClick={() => setOpen(true)}>
            <Plus size={15} /> 新建扫描
          </Button>
        )}
      </div>
      <ErrorMsg error={error} />
      <Card>
        {items.length === 0 ? (
          <Empty text="暂无扫描任务" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">ID</th>
                <th className="th">名称 / 数据源</th>
                <th className="th">状态</th>
                <th className="th">进度</th>
                <th className="th">采样</th>
                <th className="th">创建时间</th>
                <th className="th">操作</th>
              </tr>
            </thead>
            <tbody>
              {items.map((t) => (
                <tr key={t.id} className="border-b border-slate-50 hover:bg-slate-50/60">
                  <td className="td tabular-nums">#{t.id}</td>
                  <td className="td">
                    <div className="font-medium">{t.name || `任务 ${t.id}`}</div>
                    <div className="text-xs text-slate-400">{srcName(t.datasource_id)}</div>
                  </td>
                  <td className="td">
                    <Badge tone={STATUS_TONE[t.status]}>{TASK_STATUS_LABEL[t.status]}</Badge>
                    {t.error && (
                      <div className="text-xs text-red-500 mt-1 max-w-56 truncate" title={t.error}>{t.error}</div>
                    )}
                  </td>
                  <td className="td">
                    <Progress value={t.done_jobs + t.failed_jobs} total={t.total_jobs} />
                    <div className="text-xs text-slate-400 mt-1 tabular-nums">
                      {t.done_jobs}/{t.total_jobs} 完成{t.failed_jobs > 0 && ` · ${t.failed_jobs} 失败`}
                    </div>
                  </td>
                  <td className="td text-xs">
                    {t.enable_sampling ? `每表 ${t.sample_rows} 行` : "仅元数据"}
                  </td>
                  <td className="td text-xs text-slate-500">
                    {new Date(t.created_at).toLocaleString("zh-CN")}
                  </td>
                  <td className="td">
                    <div className="flex gap-1.5 flex-wrap">
                      <Link href={`/assets?task_id=${t.id}`}>
                        <Button size="sm" variant="secondary">资产</Button>
                      </Link>
                      <Link href={`/assets/findings?task_id=${t.id}`}>
                        <Button size="sm" variant="secondary">清单</Button>
                      </Link>
                      <Button size="sm" variant="ghost" onClick={() => setGapsTask(t)}>
                        <AlertTriangle size={13} /> gaps
                      </Button>
                      {canReport && t.status === "done" && (
                        <Button size="sm" variant="ghost" onClick={() => genReport(t)}>
                          <FileSpreadsheet size={13} /> 报告
                        </Button>
                      )}
                      {t.status === "done" && (
                        <Button size="sm" variant="ghost" onClick={() => setDiffTask(t)}>
                          <GitCompare size={13} /> 对比
                        </Button>
                      )}
                      {canOperate && ["pending", "expanding", "running"].includes(t.status) && (
                        <Button size="sm" variant="ghost" onClick={() => cancel(t)}>
                          <Ban size={13} />
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <CreateModal open={open} onClose={() => setOpen(false)} sources={sources} onCreated={load} />
      <GapsModal task={gapsTask} onClose={() => setGapsTask(null)} />
      <TaskDiffModal task={diffTask} onClose={() => setDiffTask(null)} />
    </div>
  );
}

function CreateModal({
  open, onClose, sources, onCreated,
}: {
  open: boolean;
  onClose: () => void;
  sources: DataSource[];
  onCreated: () => void;
}) {
  const [form, setForm] = useState({
    datasource_id: "", name: "", db_include: "", db_exclude: "",
    enable_sampling: true, sample_rows: "200", min_confidence: "0.30",
  });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit() {
    setSaving(true);
    setError(null);
    try {
      await api.post("/tasks", {
        datasource_id: parseInt(form.datasource_id, 10),
        name: form.name,
        db_include: form.db_include,
        db_exclude: form.db_exclude,
        enable_sampling: form.enable_sampling,
        sample_rows: parseInt(form.sample_rows, 10),
        min_confidence: parseFloat(form.min_confidence),
      });
      onCreated();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "创建失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="新建扫描任务">
      <div className="space-y-4">
        <ErrorMsg error={error} />
        <div>
          <label className="label">数据源</label>
          <Select value={form.datasource_id} onChange={(e) => setForm({ ...form, datasource_id: e.target.value })}>
            <option value="">请选择…</option>
            {sources.map((s) => (
              <option key={s.id} value={s.id}>{s.name}</option>
            ))}
          </Select>
        </div>
        <div>
          <label className="label">任务名称（可选）</label>
          <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="label">库包含正则（可选）</label>
            <Input value={form.db_include} onChange={(e) => setForm({ ...form, db_include: e.target.value })} placeholder="如 ^biz_" />
          </div>
          <div>
            <label className="label">库排除正则（留空用系统库默认）</label>
            <Input value={form.db_exclude} onChange={(e) => setForm({ ...form, db_exclude: e.target.value })} />
          </div>
        </div>
        <div className="grid grid-cols-3 gap-3 items-end">
          <div>
            <label className="label">内容采样</label>
            <Select
              value={form.enable_sampling ? "1" : "0"}
              onChange={(e) => setForm({ ...form, enable_sampling: e.target.value === "1" })}
            >
              <option value="1">开启</option>
              <option value="0">关闭（仅元数据信号）</option>
            </Select>
          </div>
          <div>
            <label className="label">每表采样行数</label>
            <Input value={form.sample_rows} onChange={(e) => setForm({ ...form, sample_rows: e.target.value })} />
          </div>
          <div>
            <label className="label">最低置信度</label>
            <Input value={form.min_confidence} onChange={(e) => setForm({ ...form, min_confidence: e.target.value })} />
          </div>
        </div>
        <p className="text-xs text-slate-400">
          采样值只在 worker 内存中参与识别；落盘仅计数/命中率/校验位通过率与脱敏片段。
        </p>
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={submit} disabled={saving || !form.datasource_id}>
            {saving ? "提交中…" : "开始扫描"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function GapsModal({ task, onClose }: { task: ScanTask | null; onClose: () => void }) {
  const [gaps, setGaps] = useState<Gap[]>([]);
  useEffect(() => {
    if (!task) return;
    api.get<{ items: Gap[] }>(`/tasks/${task.id}/gaps`).then((d) => setGaps(d.items || [])).catch(() => {});
  }, [task]);
  return (
    <Modal open={!!task} onClose={onClose} title={`任务 #${task?.id} 未覆盖与错误`} wide>
      {gaps.length === 0 ? (
        <Empty text="无未覆盖/错误条目" />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-slate-100">
              <th className="th">实例</th>
              <th className="th">库</th>
              <th className="th">表</th>
              <th className="th">环节</th>
              <th className="th">原因</th>
            </tr>
          </thead>
          <tbody>
            {gaps.map((g) => (
              <tr key={g.id} className="border-b border-slate-50">
                <td className="td">{g.instance}</td>
                <td className="td">{g.db_name}</td>
                <td className="td">{g.table_name}</td>
                <td className="td"><Badge tone="amber">{g.stage}</Badge></td>
                <td className="td text-xs text-slate-500">{g.reason}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Modal>
  );
}