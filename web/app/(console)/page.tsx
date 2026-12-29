"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, Cell, PieChart, Pie, Legend,
} from "recharts";
import { api, Stats } from "@/lib/api";
import { Card, StatCard, Badge, Empty, ErrorMsg } from "@/components/ui";

const LEVEL_COLORS: Record<string, string> = {
  "一般数据-1级": "#10b981",
  "一般数据-2级": "#3b6fe0",
  "一般数据-3级": "#f59e0b",
  "一般数据-4级": "#ef4444",
};

const REVIEW_LABEL: Record<string, string> = {
  none: "自动判定", pending: "待复核", confirmed: "已确认", rejected: "已驳回", regraded: "人工改级",
};
const REVIEW_COLORS: Record<string, string> = {
  none: "#94a3b8", pending: "#f59e0b", confirmed: "#10b981", rejected: "#ef4444", regraded: "#8b5cf6",
};

export default function DashboardPage() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.get<Stats>("/stats").then(setStats).catch((e) => setError(String(e.message || e)));
    const timer = setInterval(() => {
      api.get<Stats>("/stats").then(setStats).catch(() => {});
    }, 15000);
    return () => clearInterval(timer);
  }, []);

  if (error) return <ErrorMsg error={error} />;
  if (!stats) return <Empty text="加载中…" />;

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">安全总览</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            只读旁路识别 · 采样值不落盘 · 分级依据 GB/T 43697-2024 附录H
          </p>
        </div>
        {stats.pending_review > 0 && (
          <Link
            href="/review"
            className="rounded-md bg-amber-50 border border-amber-200 px-4 py-2 text-sm text-amber-700 hover:bg-amber-100"
          >
            {stats.pending_review} 个字段待人工复核 →
          </Link>
        )}
      </div>

      <div className="grid grid-cols-2 lg:grid-cols-5 gap-4">
        <StatCard label="数据源" value={stats.datasources} hint={`${stats.tasks} 个扫描任务`} />
        <StatCard label="资产表 / 字段" value={`${stats.tables} / ${stats.columns}`} hint="最近快照累计" />
        <StatCard label="敏感字段命中" value={stats.findings} hint={`敏感个人信息 ${stats.sensitive_pi} 个`} accent="blue" />
        <StatCard label="待人工复核" value={stats.pending_review} hint="自动判定不采信的必须人工确认" accent="amber" />
        <StatCard label="高危待处置" value={stats.high_risk_pending} hint="3 级及以上且未确认/未复核" accent="red" />
      </div>

      <div className="grid lg:grid-cols-2 gap-5">
        <Card title="按 GB/T 43697 一般数据级别分布">
          {stats.by_level.length === 0 ? (
            <Empty text="暂无识别结果，先创建扫描任务" />
          ) : (
            <ResponsiveContainer width="100%" height={240}>
              <BarChart data={stats.by_level}>
                <XAxis dataKey="name" tick={{ fontSize: 12 }} />
                <YAxis allowDecimals={false} tick={{ fontSize: 12 }} />
                <Tooltip />
                <Bar dataKey="count" name="字段数" radius={[4, 4, 0, 0]}>
                  {stats.by_level.map((entry) => (
                    <Cell key={entry.name} fill={LEVEL_COLORS[entry.name] || "#8b5cf6"} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          )}
        </Card>
        <Card title="按判定状态分布">
          {stats.by_status.length === 0 ? (
            <Empty text="暂无数据" />
          ) : (
            <ResponsiveContainer width="100%" height={240}>
              <PieChart>
                <Pie
                  data={stats.by_status}
                  dataKey="count"
                  nameKey="name"
                  innerRadius={55}
                  outerRadius={85}
                  paddingAngle={2}
                >
                  {stats.by_status.map((entry, i) => (
                    <Cell
                      key={entry.name}
                      fill={["#3b6fe0", "#f59e0b", "#10b981", "#ef4444"][i % 4]}
                    />
                  ))}
                </Pie>
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <Tooltip />
              </PieChart>
            </ResponsiveContainer>
          )}
        </Card>
      </div>

      <div className="grid lg:grid-cols-2 gap-5">
        <Card title="敏感类别 Top 8（附录B 一级类别）">
          {stats.by_l1.length === 0 ? (
            <Empty text="暂无数据" />
          ) : (
            <ResponsiveContainer width="100%" height={240}>
              <BarChart data={stats.by_l1.slice(0, 8)} layout="vertical" margin={{ left: 30 }}>
                <XAxis type="number" allowDecimals={false} tick={{ fontSize: 12 }} />
                <YAxis type="category" dataKey="name" width={110} tick={{ fontSize: 11 }} />
                <Tooltip />
                <Bar dataKey="count" name="字段数" fill="#3b6fe0" radius={[0, 4, 4, 0]} />
              </BarChart>
            </ResponsiveContainer>
          )}
        </Card>
        <Card title="复核进度分布">
          {(stats.by_review || []).length === 0 ? (
            <Empty text="暂无数据" />
          ) : (
            <ResponsiveContainer width="100%" height={240}>
              <PieChart>
                <Pie
                  data={(stats.by_review || []).map((r) => ({ ...r, label: REVIEW_LABEL[r.name] || r.name }))}
                  dataKey="count"
                  nameKey="label"
                  innerRadius={55}
                  outerRadius={85}
                  paddingAngle={2}
                >
                  {(stats.by_review || []).map((entry) => (
                    <Cell key={entry.name} fill={REVIEW_COLORS[entry.name] || "#64748b"} />
                  ))}
                </Pie>
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <Tooltip />
              </PieChart>
            </ResponsiveContainer>
          )}
        </Card>
      </div>

      <Card
        title="附录B 表B.1 个人信息 16 类覆盖矩阵"
        extra={<span className="text-xs text-slate-400">规则库未覆盖类别如实标注，不冒充全覆盖</span>}
      >
        <div className="grid grid-cols-2 md:grid-cols-4 gap-2.5">
          {stats.l1_coverage.map((c) => (
            <div
              key={c.l1}
              className={
                c.covered
                  ? "rounded-md border border-brand-100 bg-brand-50 px-3 py-2.5"
                  : "rounded-md border border-slate-200 bg-slate-50 px-3 py-2.5"
              }
            >
              <div className="text-xs font-medium text-slate-700">{c.l1}</div>
              <div className="mt-1 flex items-center justify-between">
                <span className="text-lg font-semibold tabular-nums text-slate-900">{c.count}</span>
                {c.covered ? (
                  <Badge tone="blue">已覆盖</Badge>
                ) : (
                  <Badge tone="slate">规则库未覆盖</Badge>
                )}
              </div>
            </div>
          ))}
        </div>
      </Card>

      <Card title="口径声明">
        <ul className="text-xs text-slate-500 space-y-1.5 list-disc pl-4">
          <li>本平台为只读旁路识别：不写目标库任何表，不改任何配置；采样值只在扫描进程内存中参与统计。</li>
          <li>落盘内容仅计数、命中率、校验位通过率与每字段至多 2 条脱敏片段；口令/生物识别类零片段。</li>
          <li>重要数据/核心数据判定不在自动识别范围，须按 GB/T 43697-2024 附录G 与主管部门目录人工判定。</li>
          <li>JR/T 0197-2020 映射为建议值（原文未取得），需合规/法务确认后方可作为定级依据。</li>
        </ul>
      </Card>
    </div>
  );
}