"use client";

import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight, Download } from "lucide-react";
import { api, downloadAudit, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg } from "@/components/ui";
import { useDialog } from "@/components/dialog";

interface AuditRec {
  id: number;
  username: string;
  action: string;
  target: string;
  detail: unknown;
  ip: string;
  created_at: string;
}

const ACTION_LABEL: Record<string, string> = {
  "auth.login": "登录",
  "auth.locked": "登录失败锁定",
  "datasource.create": "新建数据源",
  "datasource.delete": "删除数据源",
  "datasource.test": "连通性测试",
  "task.create": "创建扫描任务",
  "task.cancel": "取消任务",
  "finding.review": "复核操作",
  "finding.batch_review": "批量复核",
  "finding.update": "人工更新识别结果",
  "rule.toggle": "规则启停",
  "rule.custom.create": "新建自定义规则",
  "rule.custom.update": "修改自定义规则",
  "rule.custom.delete": "删除自定义规则",
  "schedule.create": "新建定时计划",
  "schedule.update": "修改定时计划",
  "schedule.delete": "删除定时计划",
  "schedule.trigger": "手动触发定时计划",
  "report.generate": "生成报告",
  "report.download": "下载报告",
  "user.create": "创建用户",
  "user.disabled": "用户启停",
  "settings.webhook": "修改通知配置",
  "settings.webhook.test": "测试通知推送",
  "audit.export": "导出审计日志",
  "key.create": "创建 API Key",
  "key.revoke": "吊销 API Key",
  "open.identify": "开放接口实时识别",
};

const PAGE_SIZE = 50;

export default function AdminAuditPage() {
  const role = getUser()?.role || "";
  if (role !== "admin" && role !== "auditor") {
    return <Card><Empty text="当前角色无权访问操作审计" /></Card>;
  }
  return <AuditPanel />;
}

function AuditPanel() {
  const [items, setItems] = useState<AuditRec[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const dialog = useDialog();

  useEffect(() => {
    api.get<{ items: AuditRec[]; total: number }>(`/audit?limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`)
      .then((d) => { setItems(d.items || []); setTotal(d.total); })
      .catch((e) => setError(e.message));
  }, [page]);

  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">操作审计</h1>
        <p className="text-xs text-slate-400 mt-0.5">所有写操作留痕（操作人/对象/来源 IP/详情），支持 CSV 导出</p>
      </div>
      <ErrorMsg error={error} />
      <Card
        title={`审计日志（共 ${total} 条）`}
        extra={
          <Button size="sm" variant="secondary" onClick={async () => {
            try {
              await downloadAudit();
            } catch (e) {
              await dialog.alert(e instanceof Error ? e.message : "导出失败", { tone: "error", title: "审计导出" });
            }
          }}>
            <Download size={14} /> 导出 CSV
          </Button>
        }
      >
        {items.length === 0 ? (
          <Empty text="暂无审计记录" />
        ) : (
          <>
            <table className="w-full">
              <thead>
                <tr className="border-b border-slate-100">
                  <th className="th">时间</th>
                  <th className="th">用户</th>
                  <th className="th">操作</th>
                  <th className="th">对象</th>
                  <th className="th">来源 IP</th>
                  <th className="th">详情</th>
                </tr>
              </thead>
              <tbody>
                {items.map((a) => (
                  <tr key={a.id} className="border-b border-slate-50">
                    <td className="td text-xs text-slate-500 whitespace-nowrap">{new Date(a.created_at).toLocaleString("zh-CN")}</td>
                    <td className="td">{a.username || "—"}</td>
                    <td className="td"><Badge tone="blue">{ACTION_LABEL[a.action] || a.action}</Badge></td>
                    <td className="td font-mono text-xs">{a.target || "—"}</td>
                    <td className="td font-mono text-xs">{a.ip || "—"}</td>
                    <td className="td text-xs text-slate-400 max-w-72 truncate" title={JSON.stringify(a.detail)}>
                      {JSON.stringify(a.detail)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="flex items-center justify-between mt-4 text-sm text-slate-500">
              <span className="text-xs tabular-nums">第 {page + 1}/{pages} 页</span>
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
    </div>
  );
}