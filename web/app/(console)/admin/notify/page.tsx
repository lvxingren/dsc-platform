"use client";

import { useEffect, useState } from "react";
import { Send } from "lucide-react";
import { api, WebhookConfig, getUser } from "@/lib/api";
import { Button, Card, Empty, Input } from "@/components/ui";
import { useDialog } from "@/components/dialog";

export default function AdminNotifyPage() {
  const role = getUser()?.role || "";
  if (role !== "admin") {
    return <Card><Empty text="当前角色无权访问通知设置" /></Card>;
  }
  return <WebhookPanel />;
}

function WebhookPanel() {
  const [cfg, setCfg] = useState<WebhookConfig>({ enabled: false, url: "", on_done: true, on_failed: true });
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const dialog = useDialog();

  useEffect(() => {
    api.get<WebhookConfig>("/settings/webhook")
      .then((c) => { setCfg({ ...c, on_done: c.on_done ?? true, on_failed: c.on_failed ?? true }); setLoaded(true); })
      .catch(() => setLoaded(true));
  }, []);

  async function save() {
    setBusy(true);
    try {
      const c = await api.put<WebhookConfig>("/settings/webhook", cfg);
      setCfg(c);
      await dialog.alert("通知配置已保存。", { tone: "success", title: "通知设置" });
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "保存失败", { tone: "error", title: "通知设置" });
    } finally {
      setBusy(false);
    }
  }

  async function test() {
    setBusy(true);
    try {
      await api.post("/settings/webhook/test");
      await dialog.alert("测试消息已推送，请到接收端确认。", { tone: "success", title: "测试推送" });
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "推送失败", { tone: "error", title: "测试推送" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">通知设置</h1>
        <p className="text-xs text-slate-400 mt-0.5">扫描终态 Webhook 推送（企业 IM 机器人 / 自建接收端）</p>
      </div>
      {!loaded ? <Card><Empty text="加载中…" /></Card> : (
        <Card title="Webhook 通知">
          <div className="space-y-4 max-w-xl">
            <label className="flex items-center gap-2 text-sm text-slate-700">
              <input type="checkbox" className="h-4 w-4 accent-brand-600" checked={cfg.enabled}
                onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })} />
              启用扫描终态通知
            </label>
            <div>
              <label className="label">Webhook URL（http/https，POST JSON）</label>
              <Input value={cfg.url} placeholder="https://example.com/hook"
                onChange={(e) => setCfg({ ...cfg, url: e.target.value })} />
            </div>
            <div className="flex gap-6 text-sm text-slate-700">
              <label className="flex items-center gap-2">
                <input type="checkbox" className="h-4 w-4 accent-brand-600" checked={cfg.on_done}
                  onChange={(e) => setCfg({ ...cfg, on_done: e.target.checked })} />
                扫描完成
              </label>
              <label className="flex items-center gap-2">
                <input type="checkbox" className="h-4 w-4 accent-brand-600" checked={cfg.on_failed}
                  onChange={(e) => setCfg({ ...cfg, on_failed: e.target.checked })} />
                扫描失败
              </label>
            </div>
            <div className="flex gap-2">
              <Button disabled={busy} onClick={save}>保存配置</Button>
              <Button variant="secondary" disabled={busy || !cfg.url} onClick={test}>
                <Send size={14} /> 测试推送
              </Button>
            </div>
            <p className="text-xs text-slate-400 leading-5">
              任务到终态后推送一次（多 worker 不重复），载荷含任务名/数据源/成功失败表数/识别条数/高危条数/耗时。
              URL 仅管理员可配置；内网地址（如企业 IM 机器人）可用，请确保接收端可信。
            </p>
          </div>
        </Card>
      )}
    </div>
  );
}