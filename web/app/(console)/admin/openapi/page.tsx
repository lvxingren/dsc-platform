"use client";

import { useCallback, useEffect, useState } from "react";
import { Plus, KeyRound, Ban, Copy, Check, BookOpen } from "lucide-react";
import { api, APIKey, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, Modal } from "@/components/ui";
import { useDialog } from "@/components/dialog";

export default function AdminOpenAPIPage() {
  const role = getUser()?.role || "";
  if (role !== "admin") {
    return <Card><Empty text="当前角色无权访问开放接口管理" /></Card>;
  }
  return <OpenAPIPanel />;
}

function OpenAPIPanel() {
  const [items, setItems] = useState<APIKey[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [created, setCreated] = useState<{ key: string; name: string } | null>(null);
  const [copied, setCopied] = useState(false);
  const dialog = useDialog();

  const load = useCallback(() => {
    api.get<{ items: APIKey[] }>("/keys").then((d) => setItems(d.items || [])).catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function revoke(k: APIKey) {
    const ok = await dialog.confirm(
      `确认吊销 Key「${k.name}」？\n吊销立即生效，使用该 Key 的外部系统将全部 401。`,
      { title: "吊销 API Key", danger: true, okText: "吊销" }
    );
    if (!ok) return;
    try {
      await api.post(`/keys/${k.id}/revoke`);
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "吊销失败", { tone: "error", title: "吊销 API Key" });
    }
  }

  async function copyKey() {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(created.key);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      await dialog.alert("复制失败，请手动选择文本复制。", { tone: "warning", title: "复制 Key" });
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">开放接口</h1>
        <p className="text-xs text-slate-400 mt-0.5">
          分类分级能力对外输出：外部系统（数据导出/共享交换/脱敏网关）凭 API Key 调用识别与标签查询
        </p>
      </div>
      <ErrorMsg error={error} />
      <Card
        title={`API Key（${items.length}）`}
        extra={<Button size="sm" onClick={() => { setCreated(null); setOpen(true); }}><Plus size={14} /> 新建 Key</Button>}
      >
        {items.length === 0 ? (
          <Empty text="暂无 API Key，新建后对外提供能力" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">名称</th>
                <th className="th">Key 前缀</th>
                <th className="th">创建人</th>
                <th className="th">创建时间</th>
                <th className="th">最近调用</th>
                <th className="th">调用次数</th>
                <th className="th">状态</th>
                <th className="th">操作</th>
              </tr>
            </thead>
            <tbody>
              {items.map((k) => (
                <tr key={k.id} className="border-b border-slate-50 hover:bg-slate-50/60">
                  <td className="td font-medium">{k.name}</td>
                  <td className="td font-mono text-xs">{k.key_prefix}</td>
                  <td className="td">{k.created_by}</td>
                  <td className="td text-xs text-slate-500">{new Date(k.created_at).toLocaleString("zh-CN")}</td>
                  <td className="td text-xs text-slate-500">{k.last_used_at ? new Date(k.last_used_at).toLocaleString("zh-CN") : "—"}</td>
                  <td className="td tabular-nums">{k.calls}</td>
                  <td className="td">{k.revoked_at ? <Badge tone="red">已吊销</Badge> : <Badge tone="green">有效</Badge>}</td>
                  <td className="td">
                    {!k.revoked_at && (
                      <Button size="sm" variant="ghost" onClick={() => revoke(k)}>
                        <Ban size={13} /> 吊销
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <div className="mt-4 text-xs text-slate-400 leading-5">
          Key 仅存 SHA-256 哈希，明文创建时一次性展示；每 Key 限流 60 次/分钟（突发 20）；
          吊销立即生效。identify 的样本值仅内存参与识别、不落盘，返回片段已脱敏。
        </div>
      </Card>

      <Card title={<span className="flex items-center gap-1.5"><BookOpen size={14} /> 接口文档（/open/v1）</span>}>
        <div className="space-y-4 text-xs leading-6 text-slate-600">
          <div>
            <div className="font-medium text-slate-800 mb-1">认证与限流</div>
            请求头 <code className="font-mono bg-slate-100 px-1 rounded">X-API-Key: dsc_…</code>（或
            <code className="font-mono bg-slate-100 px-1 rounded ml-1">Authorization: Bearer dsc_…</code>）。
            无效/吊销 401；超频 429（每 Key 60 次/分钟，突发 20）。所有识别调用写入审计（操作人记为 apikey:名称）。
          </div>
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">端点</th>
                <th className="th">用途</th>
                <th className="th">关键参数</th>
              </tr>
            </thead>
            <tbody>
              <tr className="border-b border-slate-50">
                <td className="td font-mono text-xs">POST /open/v1/identify</td>
                <td className="td">实时识别：字段元数据+可选样本 → 分类/分级/规则/置信度/证据/脱敏片段</td>
                <td className="td text-xs">columns[≤200]：name/type/comment/samples[≤200]；min_confidence 缺省 0.30</td>
              </tr>
              <tr className="border-b border-slate-50">
                <td className="td font-mono text-xs">GET /open/v1/lookup</td>
                <td className="td">单字段标签精确查询（导出贴标），取最近一次扫描结果</td>
                <td className="td text-xs">instance/db/table/column 四参必填；未识别返回 found=false</td>
              </tr>
              <tr className="border-b border-slate-50">
                <td className="td font-mono text-xs">GET /open/v1/classifications</td>
                <td className="td">已落盘分级结果批量查询（分页）</td>
                <td className="td text-xs">instance/db/table/column/gb_l1/level/review_status/limit(≤500)/offset</td>
              </tr>
              <tr className="border-b border-slate-50">
                <td className="td font-mono text-xs">GET /open/v1/rules</td>
                <td className="td">启用规则口径清单（类别/敏感个人信息标记），供外部对齐语义</td>
                <td className="td text-xs">无</td>
              </tr>
              <tr className="border-b border-slate-50">
                <td className="td font-mono text-xs">GET /open/v1/ping</td>
                <td className="td">连通性与 Key 有效性自检</td>
                <td className="td text-xs">无</td>
              </tr>
            </tbody>
          </table>
          <div>
            <div className="font-medium text-slate-800 mb-1">调用示例</div>
            <pre className="rounded-md bg-slate-900 text-slate-100 p-3 overflow-x-auto text-[11px] leading-5">{`curl -X POST http://<host>:8080/open/v1/identify \\
  -H "X-API-Key: dsc_…" -H "Content-Type: application/json" \\
  -d '{"instance":"prod-pg","db":"biz","table":"t_customer","columns":[
        {"name":"id_card","type":"varchar(18)","comment":"身份证号",
         "samples":["110101199003071233"]},
        {"name":"remark","type":"text"}]}'

curl "http://<host>:8080/open/v1/lookup?instance=prod-pg&db=biz&table=t_customer&column=id_card" \\
  -H "X-API-Key: dsc_…"`}</pre>
          </div>
          <p className="text-slate-400">
            分级口径：GB/T 43697-2024 附录 B 分类 + 附录 H 一般数据 1-4 级；重要/核心数据不做自动判定（附录 G 须人工专项）。
            identify 无命中字段返回 status=no_hit，便于导出系统区分「未识别」与「非敏感」。
          </p>
        </div>
      </Card>

      <Modal open={open} onClose={() => setOpen(false)} title={created ? "Key 已创建（仅此一次展示）" : "新建 API Key"}>
        {created ? (
          <div className="space-y-4">
            <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-xs text-amber-800 leading-5">
              明文 Key 仅本次展示，服务端只存哈希。请立即复制并妥善保存；丢失只能吊销重建。
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 font-mono text-xs bg-slate-100 rounded-md p-2.5 break-all">{created.key}</code>
              <Button size="sm" variant="secondary" onClick={copyKey}>
                {copied ? <><Check size={13} /> 已复制</> : <><Copy size={13} /> 复制</>}
              </Button>
            </div>
            <div className="flex justify-end">
              <Button onClick={() => setOpen(false)}>我已保存</Button>
            </div>
          </div>
        ) : (
          <CreateKeyForm onCreated={(key, name) => { setCreated({ key, name }); load(); }} />
        )}
      </Modal>
    </div>
  );
}

function CreateKeyForm({ onCreated }: { onCreated: (key: string, name: string) => void }) {
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit() {
    setSaving(true);
    setError(null);
    try {
      const d = await api.post<{ key: string; record: APIKey }>("/keys", { name: name.trim() });
      onCreated(d.key, d.record.name);
    } catch (e) {
      setError(e instanceof Error ? e.message : "创建失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="space-y-4">
      <ErrorMsg error={error} />
      <div>
        <label className="label">用途名称（如：数据导出平台 / 脱敏网关）</label>
        <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="数据导出平台" />
      </div>
      <p className="text-xs text-slate-400 flex items-start gap-1.5">
        <KeyRound size={13} className="mt-0.5 shrink-0" />
        Key 为只读能力凭据（识别+查询），不含任何写操作权限；创建与吊销均写入审计。
      </p>
      <div className="flex justify-end gap-2">
        <Button onClick={submit} disabled={saving || !name.trim()}>
          {saving ? "创建中…" : "创建"}
        </Button>
      </div>
    </div>
  );
}