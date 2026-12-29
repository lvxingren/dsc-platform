// 控制台外壳：商业控制台形态——顶部横向一级导航 + 模块内左侧二级导航 + 右侧用户菜单。
"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { clsx } from "clsx";
import { ShieldCheck, LogOut, ChevronDown, Scale } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { api, getUser, isLoggedIn, logout, ROLE_LABEL, SessionUser, Stats } from "@/lib/api";

const NAV: { href: string; label: string; badge?: boolean; roles?: string[] }[] = [
  { href: "/", label: "安全总览" },
  { href: "/datasources", label: "数据源" },
  { href: "/assets", label: "资产目录" },
  { href: "/tasks", label: "扫描任务" },
  { href: "/review", label: "复核工作台", badge: true },
  { href: "/reports", label: "报告中心" },
  { href: "/admin", label: "系统管理" },
];

// 含子功能的模块：进入后左侧竖排二级导航（路由级），无子功能的模块内容全宽。
const SECONDARY: Record<string, { title: string; items: { href: string; label: string; roles?: string[] }[] }> = {
  "/assets": {
    title: "资产目录",
    items: [
      { href: "/assets", label: "资产目录" },
      { href: "/assets/findings", label: "分类分级清单" },
    ],
  },
  "/tasks": {
    title: "扫描任务",
    items: [
      { href: "/tasks", label: "扫描任务" },
      { href: "/tasks/schedules", label: "定时计划" },
    ],
  },
  "/admin": {
    title: "系统管理",
    items: [
      { href: "/admin/users", label: "用户管理", roles: ["admin"] },
      { href: "/admin/audit", label: "操作审计", roles: ["admin", "auditor"] },
      { href: "/admin/notify", label: "通知设置", roles: ["admin"] },
      { href: "/admin/openapi", label: "开放接口", roles: ["admin"] },
      { href: "/admin/rules", label: "规则库" },
    ],
  },
};

export default function ConsoleLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [user, setUser] = useState<SessionUser | null>(null);
  const [ready, setReady] = useState(false);
  const [pending, setPending] = useState(0);
  const [userOpen, setUserOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const userRef = useRef<HTMLDivElement>(null);
  const moreRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isLoggedIn()) {
      router.replace("/login");
      return;
    }
    setUser(getUser());
    setReady(true);
  }, [router]);

  // 待复核角标：顶栏常驻待办提示（商业控制台惯例）
  useEffect(() => {
    if (!ready) return;
    const pull = () => api.get<Stats>("/stats").then((s) => setPending(s.pending_review)).catch(() => {});
    pull();
    const timer = setInterval(pull, 30000);
    return () => clearInterval(timer);
  }, [ready]);

  // 点击外部关闭下拉
  useEffect(() => {
    function onDown(e: MouseEvent) {
      if (userRef.current && !userRef.current.contains(e.target as Node)) setUserOpen(false);
      if (moreRef.current && !moreRef.current.contains(e.target as Node)) setMoreOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  // 路由变化收起下拉
  useEffect(() => { setUserOpen(false); setMoreOpen(false); }, [pathname]);

  if (!ready) return null;

  const isActive = (href: string) => (href === "/" ? pathname === "/" : pathname.startsWith(href));
  const name = user?.display_name || user?.username || "";
  const nav = NAV.filter((n) => !n.roles || (user && n.roles.includes(user.role)));
  const secKey = Object.keys(SECONDARY).find((k) => pathname === k || pathname.startsWith(k + "/"));
  const sec = secKey ? SECONDARY[secKey] : null;
  const secItems = sec ? sec.items.filter((i) => !i.roles || (user && i.roles.includes(user.role))) : [];

  return (
    <div className="min-h-screen flex flex-col">
      <header className="sticky top-0 z-40 bg-white border-b border-slate-200 shadow-sm">
        <div className="flex items-center h-14 px-5 gap-5">
          <Link href="/" className="flex items-center gap-2.5 shrink-0">
            <ShieldCheck className="text-brand-600" size={24} />
            <span className="font-semibold text-sm text-slate-900 whitespace-nowrap">数据分类分级平台</span>
          </Link>

          <nav className="flex items-center h-14 overflow-x-auto min-w-0 flex-1">
            {nav.map((item) => {
              const active = isActive(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={clsx(
                    "relative shrink-0 px-3.5 h-14 flex items-center text-[13px] font-medium transition-colors whitespace-nowrap",
                    active ? "text-brand-600" : "text-slate-600 hover:text-slate-900"
                  )}
                >
                  {item.label}
                  {item.badge && pending > 0 && (
                    <span className="ml-1.5 min-w-[18px] h-[18px] px-1 rounded-full bg-amber-500 text-white text-[10px] font-semibold flex items-center justify-center tabular-nums">
                      {pending > 99 ? "99+" : pending}
                    </span>
                  )}
                  {active && <span className="absolute bottom-0 inset-x-2.5 h-0.5 rounded-full bg-brand-600" />}
                </Link>
              );
            })}

            <div ref={moreRef} className="relative shrink-0">
              <button
                onClick={() => setMoreOpen((v) => !v)}
                className={clsx(
                  "relative px-3.5 h-14 flex items-center gap-1 text-[13px] font-medium transition-colors whitespace-nowrap",
                  isActive("/comparison") ? "text-brand-600" : "text-slate-600 hover:text-slate-900"
                )}
              >
                更多 <ChevronDown size={13} className={clsx("transition-transform", moreOpen && "rotate-180")} />
                {isActive("/comparison") && <span className="absolute bottom-0 inset-x-2.5 h-0.5 rounded-full bg-brand-600" />}
              </button>
              {moreOpen && (
                <div className="absolute left-0 top-full mt-1 w-48 panel py-1.5 shadow-lg">
                  <Link
                    href="/comparison"
                    className="flex items-center gap-2.5 px-4 py-2 text-[13px] text-slate-700 hover:bg-slate-50"
                  >
                    <Scale size={14} className="text-slate-400" /> 市场能力对比
                  </Link>
                </div>
              )}
            </div>
          </nav>

          <div ref={userRef} className="relative shrink-0">
            <button
              onClick={() => setUserOpen((v) => !v)}
              className="flex items-center gap-2.5 rounded-md px-2 py-1.5 hover:bg-slate-100 transition-colors"
            >
              <span className="h-8 w-8 rounded-full bg-brand-600 text-white text-xs font-semibold flex items-center justify-center">
                {name.slice(0, 1).toUpperCase()}
              </span>
              <span className="hidden md:block text-left leading-tight">
                <span className="block text-[13px] font-medium text-slate-800">{name}</span>
                <span className="block text-[11px] text-slate-400">{user ? ROLE_LABEL[user.role] : ""}</span>
              </span>
              <ChevronDown size={14} className={clsx("text-slate-400 transition-transform", userOpen && "rotate-180")} />
            </button>
            {userOpen && (
              <div className="absolute right-0 top-full mt-1 w-60 panel py-1.5 shadow-lg">
                <div className="px-4 py-2.5 border-b border-slate-100">
                  <div className="text-[13px] font-medium text-slate-800">{name}</div>
                  <div className="text-[11px] text-slate-400 mt-0.5">
                    {user?.username} · {user ? ROLE_LABEL[user.role] : ""}
                  </div>
                </div>
                <button
                  onClick={logout}
                  className="w-full flex items-center gap-2.5 px-4 py-2.5 text-[13px] text-red-600 hover:bg-red-50"
                >
                  <LogOut size={14} /> 退出登录
                </button>
              </div>
            )}
          </div>
        </div>
      </header>
      <main className="flex-1 w-full flex min-w-0">
        {sec && secItems.length > 0 && (
          <aside className="w-44 shrink-0 bg-white border-r border-slate-200 sticky top-14 self-start h-[calc(100vh-3.5rem)] py-4 overflow-y-auto">
            <div className="px-4 pb-2 text-[11px] font-medium text-slate-400 tracking-wide">{sec.title}</div>
            {secItems.map((item) => {
              const active = pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={clsx(
                    "relative flex items-center px-4 py-2 text-[13px] transition-colors",
                    active
                      ? "bg-brand-50/70 text-brand-600 font-medium"
                      : "text-slate-600 hover:bg-slate-50 hover:text-slate-900"
                  )}
                >
                  {active && <span className="absolute left-0 inset-y-1 w-0.5 rounded-full bg-brand-600" />}
                  {item.label}
                </Link>
              );
            })}
          </aside>
        )}
        <div className="flex-1 min-w-0 max-w-[1600px] mx-auto p-6">{children}</div>
      </main>
    </div>
  );
}