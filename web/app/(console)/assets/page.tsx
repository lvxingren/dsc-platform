"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { ChevronRight, Database, FolderTree, Table2, Pencil, Server } from "lucide-react";
import { api, CatalogItem, Finding, ScanTask, getUser } from "@/lib/api";
import { Badge, Button, Card, Empty, ErrorMsg, LevelBadge, Select } from "@/components/ui";
import FindingEditModal from "@/components/finding-edit-modal";

interface AssetColumn {
  id: number;
  name: string;
  col_type: string;
  base_type: string;
  length: number | null;
  nullable: boolean;
  key: string;
  comment: string;
}

interface AssetTable {
  id: number;
  table_name: string;
  comment: string;
  column_count: number;
  ddl_error: string;
}

export default function AssetsPage() {
  return (
    <Suspense fallback={<Empty text="加载中…" />}>
      <AssetsInner />
    </Suspense>
  );
}

function AssetsInner() {
  const params = useSearchParams();
  const [catalog, setCatalog] = useState<CatalogItem[]>([]);
  const [picked, setPicked] = useState<CatalogItem | null>(null); // 选中的数据源
  const [tasks, setTasks] = useState<ScanTask[]>([]); // 该数据源的历史任务
  const [taskId, setTaskId] = useState("");
  const [instances, setInstances] = useState<{ instance: string; databases: number; tables: number; columns: number }[]>([]);
  const [instance, setInstance] = useState("");
  const [dbs, setDbs] = useState<{ db_name: string; tables: number; columns: number }[]>([]);
  const [db, setDb] = useState("");
  const [tables, setTables] = useState<AssetTable[]>([]);
  const [table, setTable] = useState<AssetTable | null>(null);
  const [columns, setColumns] = useState<AssetColumn[]>([]);
  const [findings, setFindings] = useState<Finding[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [categories, setCategories] = useState<string[]>([]);
  const [editFinding, setEditFinding] = useState<Finding | null>(null);
  const canEdit = ["admin", "reviewer"].includes(getUser()?.role || "");

  // 目录 + 类别选项；支持 ?task_id= 深链（定位到对应数据源与任务）
  useEffect(() => {
    api.get<{ items: CatalogItem[] }>("/assets/catalog").then((d) => {
      const items = d.items || [];
      setCatalog(items);
      const deepTask = params.get("task_id");
      if (deepTask) {
        api.get<{ items: ScanTask[] }>("/tasks").then((td) => {
          const t = (td.items || []).find((x) => String(x.id) === deepTask);
          const item = items.find((c) => c.datasource.id === t?.datasource_id);
          if (item) {
            setPicked(item);
            setTaskId(deepTask);
            setTasks((td.items || []).filter((x) => x.datasource_id === item.datasource.id && x.status === "done"));
          }
        }).catch(() => {});
      }
    }).catch((e) => setError(e.message));
    api.get<{ appendix_b_l1: string[] }>("/rules").then((d) => setCategories(d.appendix_b_l1 || [])).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function pickSource(item: CatalogItem) {
    setPicked(item);
    setInstance(""); setDb(""); setTable(null);
    const tid = item.latest_task ? String(item.latest_task.id) : "";
    setTaskId(tid);
    api.get<{ items: ScanTask[] }>("/tasks").then((d) => {
      setTasks((d.items || []).filter((t) => t.datasource_id === item.datasource.id && t.status === "done"));
    }).catch(() => {});
  }

  const loadInstances = useCallback(() => {
    if (!taskId) { setInstances([]); return; }
    setInstance(""); setDb(""); setTable(null);
    api.get<{ items: typeof instances }>(`/assets/instances?task_id=${taskId}`)
      .then((d) => setInstances(d.items || [])).catch((e) => setError(e.message));
  }, [taskId]);
  useEffect(loadInstances, [loadInstances]);

  function pickInstance(inst: string) {
    setInstance(inst); setDb(""); setTable(null);
    api.get<{ items: typeof dbs }>(`/assets/databases?task_id=${taskId}&instance=${encodeURIComponent(inst)}`)
      .then((d) => setDbs(d.items || [])).catch((e) => setError(e.message));
  }

  function pickDB(name: string) {
    setDb(name); setTable(null);
    api.get<{ items: AssetTable[] }>(
      `/assets/tables?task_id=${taskId}&instance=${encodeURIComponent(instance)}&db=${encodeURIComponent(name)}`
    ).then((d) => setTables(d.items || [])).catch((e) => setError(e.message));
  }

  const loadTable = useCallback((t: AssetTable, dbName: string) => {
    api.get<{ columns: AssetColumn[]; findings: Finding[] }>(
      `/assets/columns?task_id=${taskId}&table_id=${t.id}`
    ).then((d) => {
      setColumns(d.columns || []);
      setFindings((d.findings || []).filter((f) => f.table_name === t.table_name && f.db_name === dbName));
    }).catch((e) => setError(e.message));
  }, [taskId]);

  function pickTable(t: AssetTable) {
    setTable(t);
    loadTable(t, db);
  }

  const findingOf = (col: string) => findings.find((f) => f.column_name === col);

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-slate-900">资产目录</h1>
          <p className="text-xs text-slate-400 mt-0.5">
            按录入的数据源展示最近扫描快照 · 库 → 表 → 字段逐级钻取 · 识别结果支持人工更新（留痕审计）
          </p>
        </div>
        {picked && tasks.length > 0 && (
          <div className="w-72">
            <Select value={taskId} onChange={(e) => setTaskId(e.target.value)}>
              {tasks.map((t) => (
                <option key={t.id} value={t.id}>
                  #{t.id} {t.name || ""}（{new Date(t.created_at).toLocaleString("zh-CN", { hour12: false })}）
                </option>
              ))}
            </Select>
          </div>
        )}
      </div>
      <ErrorMsg error={error} />

      {/* 面包屑 */}
      <div className="flex items-center gap-1.5 text-sm text-slate-500 flex-wrap">
        <button className="hover:text-brand-600" onClick={() => { setPicked(null); setInstance(""); setDb(""); setTable(null); }}>
          全部数据源
        </button>
        {picked && (<><ChevronRight size={14} /><button className="hover:text-brand-600" onClick={() => { setInstance(""); setDb(""); setTable(null); }}>{picked.datasource.name}</button></>)}
        {instance && (<><ChevronRight size={14} /><button className="hover:text-brand-600" onClick={() => { setDb(""); setTable(null); }}>{instance}</button></>)}
        {db && (<><ChevronRight size={14} /><button className="hover:text-brand-600" onClick={() => setTable(null)}>{db}</button></>)}
        {table && (<><ChevronRight size={14} /><span className="text-slate-800 font-medium">{table.table_name}</span></>)}
      </div>

      {!picked ? (
        <div className="grid md:grid-cols-3 gap-4">
          {catalog.length === 0 && <div className="col-span-3"><Card><Empty text="暂无数据源，请先到数据源管理录入" /></Card></div>}
          {catalog.map((item) => {
            const sums = item.instances.reduce(
              (a, i) => ({ databases: a.databases + i.databases, tables: a.tables + i.tables, columns: a.columns + i.columns }),
              { databases: 0, tables: 0, columns: 0 }
            );
            return (
              <button key={item.datasource.id} onClick={() => pickSource(item)} className="panel p-5 text-left hover:border-brand-500 transition-colors">
                <div className="flex items-center gap-2 font-medium text-slate-800">
                  <Server size={16} className="text-brand-500" />{item.datasource.name}
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  {item.datasource.kind === "archery" ? "Archery 通道" : `${item.datasource.host}:${item.datasource.port}`}
                </div>
                {item.latest_task ? (
                  <>
                    <div className="mt-2 text-xs text-slate-500 tabular-nums">{sums.databases} 库 · {sums.tables} 表 · {sums.columns} 字段</div>
                    <div className="mt-1 text-xs text-slate-400">
                      最近扫描 #{item.latest_task.id} · {new Date(item.latest_task.created_at).toLocaleString("zh-CN", { hour12: false })}
                    </div>
                  </>
                ) : (
                  <div className="mt-2"><Badge tone="amber">尚未扫描</Badge></div>
                )}
              </button>
            );
          })}
        </div>
      ) : !taskId ? (
        <Card><Empty text="该数据源尚无完成的扫描任务，请先到扫描任务页发起扫描" /></Card>
      ) : !instance ? (
        <div className="grid md:grid-cols-3 gap-4">
          {instances.length === 0 && <div className="col-span-3"><Card><Empty text="该任务暂无资产快照" /></Card></div>}
          {instances.map((i) => (
            <button key={i.instance} onClick={() => pickInstance(i.instance)} className="panel p-5 text-left hover:border-brand-500 transition-colors">
              <div className="flex items-center gap-2 font-medium text-slate-800"><Database size={16} className="text-brand-500" />{i.instance}</div>
              <div className="mt-2 text-xs text-slate-400 tabular-nums">{i.databases} 库 · {i.tables} 表 · {i.columns} 字段</div>
            </button>
          ))}
        </div>
      ) : !db ? (
        <div className="grid md:grid-cols-3 gap-4">
          {dbs.map((d) => (
            <button key={d.db_name} onClick={() => pickDB(d.db_name)} className="panel p-5 text-left hover:border-brand-500 transition-colors">
              <div className="flex items-center gap-2 font-medium text-slate-800"><FolderTree size={16} className="text-brand-500" />{d.db_name}</div>
              <div className="mt-2 text-xs text-slate-400 tabular-nums">{d.tables} 表 · {d.columns} 字段</div>
            </button>
          ))}
        </div>
      ) : !table ? (
        <Card>
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">表名</th><th className="th">注释</th><th className="th">字段数</th><th className="th">状态</th>
              </tr>
            </thead>
            <tbody>
              {tables.map((t) => (
                <tr key={t.id} className="border-b border-slate-50 hover:bg-slate-50/60 cursor-pointer" onClick={() => pickTable(t)}>
                  <td className="td font-mono text-xs"><Table2 size={13} className="inline mr-1.5 text-slate-400" />{t.table_name}</td>
                  <td className="td">{t.comment || <span className="text-slate-300">—</span>}</td>
                  <td className="td tabular-nums">{t.column_count}</td>
                  <td className="td">{t.ddl_error ? <Badge tone="red">结构获取失败</Badge> : <Badge tone="green">正常</Badge>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      ) : (
        <Card title={`${table.table_name}${table.comment ? ` · ${table.comment}` : ""}`}>
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th">字段</th><th className="th">类型</th><th className="th">可空</th><th className="th">键</th>
                <th className="th">注释</th><th className="th">识别结果</th><th className="th">级别</th>
                {canEdit && <th className="th">操作</th>}
              </tr>
            </thead>
            <tbody>
              {columns.map((c) => {
                const f = findingOf(c.name);
                return (
                  <tr key={c.id} className="border-b border-slate-50">
                    <td className="td font-mono text-xs font-medium">{c.name}</td>
                    <td className="td font-mono text-xs">{c.col_type}</td>
                    <td className="td text-xs">{c.nullable ? "是" : "否"}</td>
                    <td className="td">{c.key && <Badge tone="slate">{c.key}</Badge>}</td>
                    <td className="td text-xs">{c.comment || <span className="text-slate-300">—</span>}</td>
                    <td className="td">
                      {f ? (
                        <div>
                          <Badge tone={f.sensitive_pi ? "red" : "blue"}>{f.rule_name}</Badge>
                          <span className="ml-1.5 text-xs text-slate-400">{f.rule_id} · {(f.confidence * 100).toFixed(0)}%</span>
                          {f.updated_by && (
                            <div className="text-xs text-amber-600 mt-0.5">人工更新：{f.updated_by}</div>
                          )}
                        </div>
                      ) : (
                        <span className="text-xs text-slate-300">未命中</span>
                      )}
                    </td>
                    <td className="td">{f ? <LevelBadge level={f.gb_general_level} /> : null}</td>
                    {canEdit && (
                      <td className="td">
                        {f && (
                          <Button size="sm" variant="ghost" onClick={() => setEditFinding(f)}>
                            <Pencil size={13} /> 人工更新
                          </Button>
                        )}
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </Card>
      )}

      <FindingEditModal
        finding={editFinding}
        open={editFinding !== null}
        onClose={() => setEditFinding(null)}
        onSaved={() => { if (table) loadTable(table, db); }}
        categories={categories}
      />
    </div>
  );
}