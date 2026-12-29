"use client";

// 自定义规则编辑器：定义三类匹配信号 + 实时匹配验证（与扫描同一引擎评分）。

import { useEffect, useState } from "react";
import { FlaskConical, Check, X } from "lucide-react";
import { api, CustomRule, CustomTestResult } from "@/lib/api";
import { Badge, Button, ErrorMsg, Input, Modal, Select } from "./ui";

interface Props {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  editing: CustomRule | null; // null=新建
  categories: string[];
}

function SignalMark({ hit, label }: { hit: boolean; label: string }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs ${hit ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-400"}`}>
      {hit ? <Check size={12} /> : <X size={12} />} {label}
    </span>
  );
}

export default function CustomRuleModal({ open, onClose, onSaved, editing, categories }: Props) {
  const [name, setName] = useState("");
  const [category, setCategory] = useState("");
  const [level, setLevel] = useState(2);
  const [sensitive, setSensitive] = useState(false);
  const [nameRegex, setNameRegex] = useState("");
  const [keywords, setKeywords] = useState("");
  const [valueRegex, setValueRegex] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // 匹配验证
  const [fieldName, setFieldName] = useState("");
  const [comment, setComment] = useState("");
  const [samples, setSamples] = useState("");
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState<CustomTestResult | null>(null);
  const [testError, setTestError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setResult(null);
    setTestError(null);
    if (editing) {
      setName(editing.name);
      setCategory(editing.category);
      setLevel(editing.level);
      setSensitive(editing.sensitive_pi);
      setNameRegex(editing.name_regex);
      setKeywords(editing.comment_keywords.join("、"));
      setValueRegex(editing.value_regex);
      setEnabled(editing.enabled);
    } else {
      setName("");
      setCategory(categories[0] || "");
      setLevel(2);
      setSensitive(false);
      setNameRegex("");
      setKeywords("");
      setValueRegex("");
      setEnabled(true);
    }
  }, [open, editing, categories]);

  function buildDef() {
    return {
      name: name.trim(),
      category,
      sensitive_pi: sensitive,
      level,
      name_regex: nameRegex.trim(),
      comment_keywords: keywords.split(/[,，、;；\s]+/).map((s) => s.trim()).filter(Boolean),
      value_regex: valueRegex.trim(),
    };
  }

  async function runTest() {
    setTesting(true);
    setTestError(null);
    setResult(null);
    try {
      const res = await api.post<CustomTestResult>("/rules/test", {
        rule: buildDef(),
        field_name: fieldName.trim(),
        comment: comment.trim(),
        samples: samples.split("\n").map((s) => s.trim()).filter(Boolean),
      });
      setResult(res);
    } catch (e) {
      setTestError(e instanceof Error ? e.message : "验证失败");
    } finally {
      setTesting(false);
    }
  }

  async function save() {
    setSaving(true);
    setError(null);
    try {
      const def = buildDef();
      if (editing) {
        await api.put(`/rules/custom/${editing.id}`, { ...def, enabled });
      } else {
        await api.post("/rules/custom", def);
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
    <Modal open={open} onClose={onClose} title={editing ? `编辑自定义规则 ${editing.rule_id}` : "新建自定义规则"} wide>
      <div className="grid md:grid-cols-2 gap-6">
        {/* 左：规则定义 */}
        <div className="space-y-3">
          <div className="text-xs font-semibold text-slate-500 uppercase tracking-wide">规则定义</div>
          <div>
            <label className="label">规则名称 *</label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="如：内部员工工号" />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="label">附录B 类别 *</label>
              <Select value={category} onChange={(e) => setCategory(e.target.value)}>
                {categories.map((c) => <option key={c} value={c}>{c}</option>)}
              </Select>
            </div>
            <div>
              <label className="label">建议级别（1-4）*</label>
              <Select value={level} onChange={(e) => setLevel(Number(e.target.value))}>
                {[1, 2, 3, 4].map((l) => <option key={l} value={l}>{l} 级</option>)}
              </Select>
            </div>
          </div>
          <label className="flex items-center gap-2 text-sm text-slate-600 cursor-pointer">
            <input type="checkbox" checked={sensitive} onChange={(e) => setSensitive(e.target.checked)} className="h-4 w-4 rounded border-slate-300" />
            按敏感个人信息处理（H.4 强制下限 4 级，建议级别不可调低）
          </label>
          <div>
            <label className="label">字段名正则（忽略大小写，RE2 语法）</label>
            <Input value={nameRegex} onChange={(e) => setNameRegex(e.target.value)} placeholder="如：^(emp_no|staff_id)$" className="font-mono" />
          </div>
          <div>
            <label className="label">注释关键词（语义信号，顿号/逗号分隔，包含即命中）</label>
            <Input value={keywords} onChange={(e) => setKeywords(e.target.value)} placeholder="如：工号、员工编号" />
          </div>
          <div>
            <label className="label">内容正则（对采样值全串匹配）</label>
            <Input value={valueRegex} onChange={(e) => setValueRegex(e.target.value)} placeholder="如：EMP\d{6}" className="font-mono" />
          </div>
          <p className="text-xs text-slate-400 leading-5">至少配置一种信号。三类信号与内置规则同口径评分；最终级别 = max(H.4 下限, 建议级别)。</p>
          {editing && (
            <label className="flex items-center gap-2 text-sm text-slate-600 cursor-pointer">
              <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="h-4 w-4 rounded border-slate-300" />
              启用该规则（参与后续扫描）
            </label>
          )}
          <ErrorMsg error={error} />
        </div>

        {/* 右：匹配验证 */}
        <div className="space-y-3">
          <div className="text-xs font-semibold text-slate-500 uppercase tracking-wide flex items-center gap-1.5">
            <FlaskConical size={13} /> 匹配验证（真实引擎试跑，不写库）
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="label">待测字段名</label>
              <Input value={fieldName} onChange={(e) => setFieldName(e.target.value)} placeholder="emp_no" className="font-mono" />
            </div>
            <div>
              <label className="label">字段注释</label>
              <Input value={comment} onChange={(e) => setComment(e.target.value)} placeholder="员工工号" />
            </div>
          </div>
          <div>
            <label className="label">样本值（每行一条，最多 200 条）</label>
            <textarea
              value={samples}
              onChange={(e) => setSamples(e.target.value)}
              rows={5}
              placeholder={"EMP000001\nEMP000002\nEMP000003"}
              className="w-full rounded-md border border-slate-300 bg-white px-3 py-2 text-sm font-mono placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500/40 focus:border-brand-500"
            />
          </div>
          <Button variant="secondary" onClick={runTest} disabled={testing}>
            <FlaskConical size={14} /> {testing ? "验证中…" : "运行匹配验证"}
          </Button>
          <ErrorMsg error={testError} />

          {result && (
            <div className={`rounded-md border p-3 space-y-2 text-xs ${result.matched ? "border-emerald-200 bg-emerald-50/50" : "border-slate-200 bg-slate-50"}`}>
              <div className="flex items-center gap-2">
                {result.matched
                  ? <Badge tone="green">命中 · 置信度 {result.confidence.toFixed(2)}</Badge>
                  : <Badge tone="slate">未达采信阈值</Badge>}
                <span className="text-slate-500">{result.status}</span>
                {result.general_level != null && <Badge tone="blue">一般数据-{result.general_level}级</Badge>}
              </div>
              <div className="flex flex-wrap gap-1.5">
                <SignalMark hit={result.name_hit} label="字段名" />
                <SignalMark hit={result.comment_hit} label="注释语义" />
                <SignalMark hit={result.content_hits > 0} label={`内容 ${result.content_hits}/${result.sample_rows}（${(result.content_rate * 100).toFixed(0)}%）`} />
              </div>
              {result.fragments && result.fragments.length > 0 && (
                <div className="text-slate-500">脱敏片段：<span className="font-mono">{result.fragments.join(" | ")}</span></div>
              )}
              {result.floor_basis && <div className="text-slate-400 leading-5">定级依据：{result.floor_basis}</div>}
              {!result.matched && result.reason && <div className="text-slate-400">{result.reason}</div>}
            </div>
          )}
        </div>
      </div>

      <div className="mt-6 flex justify-end gap-2 border-t border-slate-100 pt-4">
        <Button variant="secondary" onClick={onClose}>取消</Button>
        <Button onClick={save} disabled={saving}>{saving ? "保存中…" : editing ? "保存修改" : "创建规则"}</Button>
      </div>
    </Modal>
  );
}