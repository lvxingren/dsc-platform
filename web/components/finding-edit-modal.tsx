"use client";

// 识别结果人工更新：修改类别/级别，必填修改说明；后端双留痕（复核历史+审计）。

import { useEffect, useState } from "react";
import { api, Finding } from "@/lib/api";
import { Button, ErrorMsg, Input, LevelBadge, Modal, Select } from "./ui";

export default function FindingEditModal({ finding, open, onClose, onSaved, categories }: {
  finding: Finding | null;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  categories: string[];
}) {
  const [l1, setL1] = useState("");
  const [l2, setL2] = useState("");
  const [level, setLevel] = useState(2);
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open || !finding) return;
    setError(null);
    setNote("");
    setL1(finding.gb_l1);
    setL2(finding.gb_l2);
    setLevel(finding.gb_general_level ?? 2);
  }, [open, finding]);

  if (!finding) return null;

  async function save() {
    if (!finding) return;
    setSaving(true);
    setError(null);
    try {
      await api.put(`/findings/${finding.id}`, {
        gb_l1: l1, gb_l2: l2.trim() || "人工核定", gb_general_level: level, note: note.trim(),
      });
      onSaved();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "更新失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title={`人工更新识别结果 · ${finding.db_name}.${finding.table_name}.${finding.column_name}`}>
      <div className="space-y-3">
        <div className="rounded-md bg-slate-50 p-3 text-xs text-slate-500 leading-5">
          当前：{finding.gb_l1} → {finding.gb_l2} · <LevelBadge level={finding.gb_general_level} /> ·
          规则 {finding.rule_id}（{finding.rule_name}）
          {finding.updated_by && (
            <div className="mt-1">最后更新：{finding.updated_by} · {finding.updated_at ? new Date(finding.updated_at).toLocaleString("zh-CN", { hour12: false }) : ""}</div>
          )}
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="label">附录B 类别 *</label>
            <Select value={l1} onChange={(e) => setL1(e.target.value)}>
              {categories.map((c) => <option key={c} value={c}>{c}</option>)}
            </Select>
          </div>
          <div>
            <label className="label">级别（一般数据 1-4）*</label>
            <Select value={level} onChange={(e) => setLevel(Number(e.target.value))}>
              {[1, 2, 3, 4].map((l) => <option key={l} value={l}>{l} 级</option>)}
            </Select>
          </div>
        </div>
        <div>
          <label className="label">二级类别</label>
          <Input value={l2} onChange={(e) => setL2(e.target.value)} placeholder="如：员工工号（留空则记为「人工核定」）" />
        </div>
        <div>
          <label className="label">修改说明 *（审计必填，记录修改理由）</label>
          <textarea
            value={note}
            onChange={(e) => setNote(e.target.value)}
            rows={3}
            placeholder="如：经与业务方确认，该字段为内部员工工号，属个人教育工作信息，定为 2 级"
            className="w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500/40 focus:border-brand-500"
          />
        </div>
        <p className="text-xs text-slate-400 leading-5">
          提交后：结果标记为人工已确认（改级则记为人工改级），修改前后对比与操作人写入复核历史与平台审计日志。
        </p>
        <ErrorMsg error={error} />
        <div className="flex justify-end gap-2 pt-1">
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={save} disabled={saving || !note.trim()}>{saving ? "提交中…" : "提交更新"}</Button>
        </div>
      </div>
    </Modal>
  );
}