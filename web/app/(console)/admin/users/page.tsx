"use client";

import { useCallback, useEffect, useState } from "react";
import { Plus, UserX, UserCheck } from "lucide-react";
import { api, ROLE_LABEL, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, Input, Modal, Select } from "@/components/ui";
import { useDialog } from "@/components/dialog";

interface UserRec {
  id: number;
  username: string;
  display_name: string;
  role: string;
  disabled: boolean;
  created_at: string;
}

const ROLE_TONE: Record<string, "red" | "blue" | "purple" | "slate"> = {
  admin: "red",
  operator: "blue",
  reviewer: "purple",
  auditor: "slate",
};

export default function AdminUsersPage() {
  const role = getUser()?.role || "";
  if (role !== "admin") {
    return <Card><Empty text="当前角色无权访问用户管理" /></Card>;
  }
  return <UsersPanel />;
}

function UsersPanel() {
  const [users, setUsers] = useState<UserRec[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const dialog = useDialog();
  const me = getUser();

  const load = useCallback(() => {
    api.get<{ items: UserRec[] }>("/users").then((d) => setUsers(d.items || [])).catch((e) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  async function toggleDisabled(u: UserRec) {
    if (u.id === me?.id) {
      await dialog.alert("不能停用当前登录账号。", { tone: "warning", title: "用户启停" });
      return;
    }
    const ok = await dialog.confirm(
      `确认${u.disabled ? "启用" : "停用"}用户「${u.username}」？${u.disabled ? "" : "\n停用立即生效，该用户的已登录会话也将无法继续访问。"}`,
      { title: "用户启停", danger: !u.disabled, okText: u.disabled ? "启用" : "停用" }
    );
    if (!ok) return;
    try {
      await api.put(`/users/${u.id}/disabled`, { disabled: !u.disabled });
      load();
    } catch (e) {
      await dialog.alert(e instanceof Error ? e.message : "操作失败", { tone: "error", title: "用户启停" });
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">用户管理</h1>
        <p className="text-xs text-slate-400 mt-0.5">用户与角色（RBAC 四角色）· 启停立即生效</p>
      </div>
      <ErrorMsg error={error} />
      <Card
        title={`用户列表（${users.length}）`}
        extra={<Button size="sm" onClick={() => setOpen(true)}><Plus size={14} /> 新建用户</Button>}
      >
        <table className="w-full">
          <thead>
            <tr className="border-b border-slate-100">
              <th className="th">用户名</th>
              <th className="th">显示名</th>
              <th className="th">角色</th>
              <th className="th">状态</th>
              <th className="th">创建时间</th>
              <th className="th">操作</th>
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} className="border-b border-slate-50 hover:bg-slate-50/60">
                <td className="td font-medium">{u.username}{u.id === me?.id && <span className="ml-1.5 text-xs text-slate-400">（当前）</span>}</td>
                <td className="td">{u.display_name || "—"}</td>
                <td className="td"><Badge tone={ROLE_TONE[u.role] || "slate"}>{ROLE_LABEL[u.role] || u.role}</Badge></td>
                <td className="td">{u.disabled ? <Badge tone="red">已停用</Badge> : <Badge tone="green">正常</Badge>}</td>
                <td className="td text-xs text-slate-500">{new Date(u.created_at).toLocaleString("zh-CN")}</td>
                <td className="td">
                  <Button size="sm" variant="ghost" onClick={() => toggleDisabled(u)} disabled={u.id === me?.id}>
                    {u.disabled ? <><UserCheck size={13} /> 启用</> : <><UserX size={13} /> 停用</>}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <div className="mt-4 text-xs text-slate-400 leading-5">
          角色权限：管理员=全部；扫描操作员=数据源测试/任务创建取消/报告；复核员=复核/报告；审计员=只读+审计日志。
        </div>
      </Card>
      <CreateUserModal open={open} onClose={() => setOpen(false)} onCreated={load} />
    </div>
  );
}

function CreateUserModal({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: () => void }) {
  const [form, setForm] = useState({ username: "", password: "", display_name: "", role: "operator" });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit() {
    setSaving(true);
    setError(null);
    try {
      await api.post("/users", form);
      onCreated();
      onClose();
      setForm({ username: "", password: "", display_name: "", role: "operator" });
    } catch (e) {
      setError(e instanceof Error ? e.message : "创建失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="新建用户">
      <div className="space-y-4">
        <ErrorMsg error={error} />
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="label">用户名</label>
            <Input value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} />
          </div>
          <div>
            <label className="label">显示名</label>
            <Input value={form.display_name} onChange={(e) => setForm({ ...form, display_name: e.target.value })} />
          </div>
        </div>
        <div>
          <label className="label">初始密码（至少 8 位）</label>
          <Input type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
        </div>
        <div>
          <label className="label">角色</label>
          <Select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
            {Object.entries(ROLE_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </Select>
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={submit} disabled={saving || !form.username || form.password.length < 8}>
            {saving ? "创建中…" : "创建"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}