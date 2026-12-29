"use client";

import { useCallback, useEffect, useState } from "react";
import { Plus, PlugZap, Trash2 } from "lucide-react";
import { api, DataSource, KIND_LABEL, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, Modal, Select } from "@/components/ui";
import { useDialog } from "@/components/dialog";

export default function DataSourcesPage() {
  const [items, setItems] = useState<DataSource[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [testing, setTesting] = useState<number | null>(null);
  const dialog = useDialog();
  const isAdmin = getUser()?.role === "admin";
  const canOperate = isAdmin || getUser()?.role === "operator";

  const load = useCallback(() => {
    api.get<{ items: DataSource[] }>("/datasources")
      .then((d) => setItems(d.items || []))
      .catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function test(id: number) {
    setTesting(id);
    try {
      const res = await api.post<{ ok: boolean; message: string }>(`/datasources/${id}/test`);
      await dialog.alert(res.message, {
        title: "连通性测试",
        tone: res.ok ? "success" : "error",
      });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "测试失败", { title: "连通性测试", tone: "error" });
    } finally {
      setTesting(null);
    }
  }

  async function remove(id: number, name: string) {
    const ok = await dialog.confirm(`确认删除数据源「${name}」？此操作不可恢复。\n若已有关联扫描任务，删除会被拒绝。`, {
      title: "删除数据源",
      danger: true,
      okText: "删除",
    });
    if (!ok) return;
    try {
      await api.del(`/datasources/${id}`);
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "删除失败", { tone: "error" });
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">数据源管理</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            直连只读账号 或 Archery API 通道 · 凭据 AES-256-GCM 加密存储
          </p>
        </div>
        {isAdmin && (
          <Button onClick={() => setOpen(true)}>
            <Plus size={15} /> 新建数据源
          </Button>
        )}
      </div>
      <ErrorMsg error={error} />
      <Card>
        {items.length === 0 ? (
          <Empty text="暂无数据源。新建时请提供只读账号（SELECT + 元数据可见性即可）" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">名称</th>
                <th className="th">类型</th>
                <th className="th">地址</th>
                <th className="th">账号</th>
                <th className="th">连通性</th>
                <th className="th">操作</th>
              </tr>
            </thead>
            <tbody>
              {items.map((d) => (
                <tr key={d.id} className="border-b border-slate-50 hover:bg-slate-50/60">
                  <td className="td font-medium">{d.name}</td>
                  <td className="td">
                    <Badge tone={d.kind === "archery" ? "purple" : "blue"}>{KIND_LABEL[d.kind]}</Badge>
                  </td>
                  <td className="td font-mono text-xs">
                    {d.kind === "archery" ? d.base_url : `${d.host}:${d.port}`}
                  </td>
                  <td className="td">{d.username}</td>
                  <td className="td">
                    {d.last_test_ok == null ? (
                      <Badge tone="slate">未测试</Badge>
                    ) : d.last_test_ok ? (
                      <Badge tone="green">正常</Badge>
                    ) : (
                      <Badge tone="red">失败</Badge>
                    )}
                    {d.last_test_msg && (
                      <div className="text-xs text-slate-400 mt-1 max-w-64 truncate" title={d.last_test_msg}>
                        {d.last_test_msg}
                      </div>
                    )}
                  </td>
                  <td className="td">
                    <div className="flex gap-2">
                      {canOperate && (
                        <Button size="sm" variant="secondary" disabled={testing === d.id} onClick={() => test(d.id)}>
                          <PlugZap size={13} /> {testing === d.id ? "测试中…" : "测试"}
                        </Button>
                      )}
                      {isAdmin && (
                        <Button size="sm" variant="ghost" onClick={() => remove(d.id, d.name)}>
                          <Trash2 size={13} />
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
      <CreateModal open={open} onClose={() => setOpen(false)} onCreated={load} />
    </div>
  );
}

function CreateModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: () => void;
}) {
  const [kind, setKind] = useState("direct_mysql");
  const [form, setForm] = useState({
    name: "", host: "", port: "3306", username: "", password: "", base_url: "", instances: "",
  });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  function set(k: string, v: string) {
    setForm((f) => ({ ...f, [k]: v }));
  }

  async function submit() {
    setSaving(true);
    setError(null);
    try {
      const extra =
        kind === "archery" && form.instances.trim()
          ? { instances: form.instances.split(",").map((s) => s.trim()).filter(Boolean) }
          : {};
      await api.post("/datasources", {
        name: form.name,
        kind,
        host: form.host,
        port: parseInt(form.port || "0", 10),
        username: form.username,
        password: form.password,
        base_url: form.base_url,
        extra,
      });
      onCreated();
      onClose();
      setForm({ name: "", host: "", port: "3306", username: "", password: "", base_url: "", instances: "" });
    } catch (e) {
      setError(e instanceof Error ? e.message : "创建失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="新建数据源">
      <div className="space-y-4">
        <ErrorMsg error={error} />
        <div>
          <label className="label">接入通道</label>
          <Select
            value={kind}
            onChange={(e) => {
              setKind(e.target.value);
              set("port", e.target.value === "direct_pg" ? "5432" : "3306");
            }}
          >
            <option value="direct_mysql">MySQL / MariaDB 直连（只读账号）</option>
            <option value="direct_pg">PostgreSQL 直连（只读账号）</option>
            <option value="archery">Archery API 通道（复用其认证/权限/限速）</option>
          </Select>
        </div>
        <div>
          <label className="label">数据源名称</label>
          <Input value={form.name} onChange={(e) => set("name", e.target.value)} placeholder="如：生产-业务库-只读" />
        </div>
        {kind === "archery" ? (
          <>
            <div>
              <label className="label">Archery 地址</label>
              <Input value={form.base_url} onChange={(e) => set("base_url", e.target.value)} placeholder="https://archery.example.internal" />
            </div>
            <div>
              <label className="label">实例过滤（可选，逗号分隔；留空=账号资源组内全部）</label>
              <Input value={form.instances} onChange={(e) => set("instances", e.target.value)} />
            </div>
          </>
        ) : (
          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-2">
              <label className="label">主机</label>
              <Input value={form.host} onChange={(e) => set("host", e.target.value)} />
            </div>
            <div>
              <label className="label">端口</label>
              <Input value={form.port} onChange={(e) => set("port", e.target.value)} />
            </div>
          </div>
        )}
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="label">{kind === "archery" ? "Archery 用户名" : "只读账号"}</label>
            <Input value={form.username} onChange={(e) => set("username", e.target.value)} />
          </div>
          <div>
            <label className="label">密码（加密存储）</label>
            <Input type="password" value={form.password} onChange={(e) => set("password", e.target.value)} />
          </div>
        </div>
        <p className="text-xs text-slate-400">
          权限要求：SELECT + 元数据可见性。平台只发只读查询，不写目标库任何表。
          {kind === "archery" && "采样需 Archery 账号具备 sql.query_submit 权限。"}
        </p>
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={submit} disabled={saving}>{saving ? "保存中…" : "创建"}</Button>
        </div>
      </div>
    </Modal>
  );
}