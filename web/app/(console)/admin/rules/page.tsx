"use client";

import { useCallback, useEffect, useState } from "react";
import { BookOpen, Fingerprint, Plus, Pencil, Trash2 } from "lucide-react";
import { api, RuleView, CustomRule, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg } from "@/components/ui";
import { useDialog } from "@/components/dialog";
import CustomRuleModal from "@/components/custom-rule-modal";

const CHECKDIGIT_LABEL: Record<string, string> = {
  luhn: "Luhn 校验位",
  iso7064_mod11_2: "ISO 7064 MOD 11-2（身份证第 18 位）",
  th_national_id: "泰国 13 位国民身份证号 mod 11",
};

export default function RulesPage() {
  const [rules, setRules] = useState<RuleView[]>([]);
  const [customs, setCustoms] = useState<CustomRule[]>([]);
  const [l1List, setL1List] = useState<string[]>([]);
  const [jrtBasis, setJrtBasis] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<CustomRule | null>(null);
  const dialog = useDialog();
  const isAdmin = getUser()?.role === "admin";

  const load = useCallback(() => {
    api.get<{ items: RuleView[]; appendix_b_l1: string[]; jrt0197_basis: string; custom_rules: CustomRule[] }>("/rules")
      .then((d) => {
        setRules(d.items || []);
        setL1List(d.appendix_b_l1 || []);
        setJrtBasis(d.jrt0197_basis || "");
        setCustoms(d.custom_rules || []);
      })
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function toggle(r: RuleView) {
    setBusy(r.rule_id);
    try {
      await api.put(`/rules/${r.rule_id}`, { enabled: !r.enabled });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "操作失败", { tone: "error", title: "规则启停" });
    } finally {
      setBusy(null);
    }
  }

  async function toggleCustom(c: CustomRule) {
    setBusy(c.rule_id);
    try {
      await api.put(`/rules/custom/${c.id}`, {
        name: c.name, category: c.category, sensitive_pi: c.sensitive_pi, level: c.level,
        name_regex: c.name_regex, comment_keywords: c.comment_keywords, value_regex: c.value_regex,
        enabled: !c.enabled,
      });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "操作失败", { tone: "error", title: "规则启停" });
    } finally {
      setBusy(null);
    }
  }

  async function removeCustom(c: CustomRule) {
    const ok = await dialog.confirm(`确认删除自定义规则「${c.name}」（${c.rule_id}）？\n历史扫描结果中的引用保留，后续扫描不再使用该规则。`, {
      title: "删除自定义规则", danger: true, okText: "删除",
    });
    if (!ok) return;
    try {
      await api.del(`/rules/custom/${c.id}`);
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "删除失败", { tone: "error" });
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">规则库</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            22 条内置规则 + {customs.length} 条自定义规则 · 名称/注释 + 内容正则三信号 · 每条附国标依据原文
          </p>
        </div>
        {isAdmin && (
          <Button onClick={() => { setEditing(null); setEditorOpen(true); }}>
            <Plus size={14} /> 新建自定义规则
          </Button>
        )}
      </div>
      <ErrorMsg error={error} />

      <Card title="口径声明">
        <ul className="text-xs text-slate-500 space-y-1.5 leading-5">
          <li>· 分类依据 GB/T 43697-2024 附录 B，一级类别共 {l1List.length} 类：{l1List.join("、")}</li>
          <li>· 分级采用附录 H 一般数据 1-4 级，H.4 下限取全部适用条款最大值；重要/核心数据一律留空待人工专项判定（附录 G）</li>
          <li>· {jrtBasis || "JR/T 0197 映射仅为建议值，最终以合规部门确认为准"}</li>
          <li>· 自定义规则支持字段名正则 / 注释关键词（语义）/ 内容正则三类信号，保存前可用真实引擎做匹配验证；最终级别 = max(H.4 下限, 建议级别)</li>
        </ul>
      </Card>

      {/* 自定义规则区 */}
      <Card title={`自定义规则（${customs.length}）`} extra={isAdmin ? <span className="text-xs text-slate-400">admin 可编辑 / 启停 / 删除</span> : undefined}>
        {customs.length === 0 ? (
          <Empty text={isAdmin ? "暂无自定义规则，点击右上角「新建自定义规则」创建，支持正则与注释语义匹配并在线验证" : "暂无自定义规则"} />
        ) : (
          <div className="grid md:grid-cols-2 gap-4">
            {customs.map((c) => (
              <div key={c.rule_id} className={`rounded-lg border border-brand-100 bg-brand-50/30 p-4 ${!c.enabled ? "opacity-60" : ""}`}>
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-mono text-xs text-slate-400">{c.rule_id}</span>
                      <span className="font-semibold text-slate-800">{c.name}</span>
                      <Badge tone="purple">自定义</Badge>
                      <Badge tone="blue">{c.level} 级建议</Badge>
                      {c.sensitive_pi && <Badge tone="red">敏感个人信息</Badge>}
                      {!c.enabled && <Badge tone="slate">已停用</Badge>}
                    </div>
                    <div className="mt-1 text-xs text-slate-400">{c.category} · 创建人 {c.created_by || "—"}</div>
                  </div>
                  {isAdmin && (
                    <div className="flex items-center gap-2 shrink-0">
                      <button
                        onClick={() => toggleCustom(c)}
                        disabled={busy === c.rule_id}
                        className={`relative h-5 w-9 rounded-full transition-colors ${c.enabled ? "bg-brand-500" : "bg-slate-300"}`}
                        title={c.enabled ? "点击停用" : "点击启用"}
                      >
                        <span className={`absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all ${c.enabled ? "left-[18px]" : "left-0.5"}`} />
                      </button>
                      <button onClick={() => { setEditing(c); setEditorOpen(true); }} className="text-slate-400 hover:text-brand-600" title="编辑">
                        <Pencil size={14} />
                      </button>
                      <button onClick={() => removeCustom(c)} className="text-slate-400 hover:text-red-600" title="删除">
                        <Trash2 size={14} />
                      </button>
                    </div>
                  )}
                </div>
                <div className="mt-3 space-y-1.5 text-xs">
                  {c.name_regex && (
                    <div><span className="text-slate-400">字段名正则：</span><span className="font-mono text-slate-600 break-all">{c.name_regex}</span></div>
                  )}
                  {c.comment_keywords.length > 0 && (
                    <div><span className="text-slate-400">注释关键词：</span><span className="text-slate-600">{c.comment_keywords.join("、")}</span></div>
                  )}
                  {c.value_regex && (
                    <div><span className="text-slate-400">内容正则：</span><span className="font-mono text-slate-600 break-all">{c.value_regex}</span></div>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      {rules.length === 0 ? (
        <Card><Empty text="加载中…" /></Card>
      ) : (
        <div className="grid md:grid-cols-2 gap-4">
          {rules.map((r) => (
            <div key={r.rule_id} className={`panel p-5 ${!r.enabled ? "opacity-60" : ""}`}>
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-xs text-slate-400">{r.rule_id}</span>
                    <span className="font-semibold text-slate-800">{r.name}</span>
                    {r.sensitive_pi && <Badge tone="red">敏感个人信息</Badge>}
                    {!r.enabled && <Badge tone="slate">已停用</Badge>}
                  </div>
                  <div className="mt-1 text-xs text-slate-400">{r.gb_l1} → {r.gb_l2}</div>
                </div>
                {isAdmin && (
                  <button
                    onClick={() => toggle(r)}
                    disabled={busy === r.rule_id}
                    className={`relative h-5 w-9 shrink-0 rounded-full transition-colors ${r.enabled ? "bg-brand-500" : "bg-slate-300"}`}
                    title={r.enabled ? "点击停用" : "点击启用"}
                  >
                    <span className={`absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all ${r.enabled ? "left-[18px]" : "left-0.5"}`} />
                  </button>
                )}
              </div>

              <div className="mt-3 space-y-2 text-xs">
                <div>
                  <span className="text-slate-400">名称正则：</span>
                  <span className="font-mono text-slate-600 break-all">{r.name_patterns.join(" | ") || "—"}</span>
                </div>
                {r.comment_keywords.length > 0 && (
                  <div>
                    <span className="text-slate-400">注释关键词：</span>
                    <span className="text-slate-600">{r.comment_keywords.join("、")}</span>
                  </div>
                )}
                {(r.type_prefixes.length > 0 || r.min_len != null) && (
                  <div>
                    <span className="text-slate-400">类型下限：</span>
                    <span className="text-slate-600">
                      {r.type_prefixes.join("/") || "任意"}{r.min_len != null ? ` · 容量 ≥ ${r.min_len}` : ""}
                    </span>
                  </div>
                )}
                {r.content_regex && (
                  <div>
                    <span className="text-slate-400">内容正则：</span>
                    <span className="font-mono text-slate-600 break-all">{r.content_regex}</span>
                  </div>
                )}
                {r.checkdigit && (
                  <div className="flex items-center gap-1.5">
                    <Fingerprint size={13} className="text-brand-500" />
                    <span className="text-slate-600">{CHECKDIGIT_LABEL[r.checkdigit] || r.checkdigit}</span>
                  </div>
                )}
                <div className="rounded-md bg-slate-50 p-2.5 leading-5 text-slate-500 flex gap-1.5">
                  <BookOpen size={13} className="mt-0.5 shrink-0 text-slate-400" />
                  <span>{r.basis}</span>
                </div>
                {r.note && <div className="text-slate-400 leading-5">备注：{r.note}</div>}
              </div>
            </div>
          ))}
        </div>
      )}

      <CustomRuleModal
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        onSaved={load}
        editing={editing}
        categories={l1List}
      />
    </div>
  );
}