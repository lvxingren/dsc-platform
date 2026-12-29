"use client";

// 全局居中弹窗：替代原生 alert/confirm，全平台统一交互。
// 用法：const dialog = useDialog();
//   await dialog.alert("报告已生成", { tone: "success" });
//   if (await dialog.confirm("确认删除？", { danger: true, okText: "删除" })) { ... }

import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { CheckCircle2, Info, AlertTriangle, XCircle } from "lucide-react";
import { Button } from "./ui";

export type DialogTone = "info" | "success" | "error" | "warning";

export interface DialogOptions {
  title?: string;
  tone?: DialogTone;
  okText?: string;
  cancelText?: string;
  danger?: boolean; // 确认按钮用红色（删除/停用等破坏性操作）
}

interface DialogState extends DialogOptions {
  message: string;
  confirmMode: boolean;
  resolve: (ok: boolean) => void;
}

interface DialogApi {
  alert: (message: string, opts?: DialogOptions) => Promise<void>;
  confirm: (message: string, opts?: DialogOptions) => Promise<boolean>;
}

const DialogContext = createContext<DialogApi | null>(null);

export function useDialog(): DialogApi {
  const ctx = useContext(DialogContext);
  if (!ctx) throw new Error("useDialog 必须在 DialogProvider 内使用");
  return ctx;
}

const TONE_ICON: Record<DialogTone, React.ReactNode> = {
  info: <Info size={22} className="text-brand-500" />,
  success: <CheckCircle2 size={22} className="text-emerald-500" />,
  error: <XCircle size={22} className="text-red-500" />,
  warning: <AlertTriangle size={22} className="text-amber-500" />,
};

const TONE_TITLE: Record<DialogTone, string> = {
  info: "提示",
  success: "操作成功",
  error: "操作失败",
  warning: "请确认",
};

export function DialogProvider({ children }: { children: React.ReactNode }) {
  const [state, setState] = useState<DialogState | null>(null);

  const open = useCallback(
    (message: string, opts: DialogOptions | undefined, confirmMode: boolean) =>
      new Promise<boolean>((resolve) => {
        setState({ tone: confirmMode ? "warning" : "info", ...opts, message, confirmMode, resolve });
      }),
    []
  );

  const alert = useCallback(
    async (message: string, opts?: DialogOptions) => { await open(message, opts, false); },
    [open]
  );
  const confirm = useCallback(
    (message: string, opts?: DialogOptions) => open(message, opts, true),
    [open]
  );

  const close = useCallback(
    (ok: boolean) => {
      setState((s) => {
        s?.resolve(ok);
        return null;
      });
    },
    []
  );

  // ESC：提示=关闭，确认=取消
  useEffect(() => {
    if (!state) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close(!state.confirmMode);
      if (e.key === "Enter" && !state.confirmMode) close(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [state, close]);

  const tone = state?.tone || "info";

  return (
    <DialogContext.Provider value={{ alert, confirm }}>
      {children}
      {state && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center p-4">
          <div
            className="absolute inset-0 bg-navy-950/50 backdrop-blur-[1px]"
            onClick={() => close(!state.confirmMode)}
          />
          <div
            role="dialog"
            aria-modal="true"
            className="relative w-full max-w-md rounded-lg bg-white shadow-2xl border border-slate-100 animate-[dialog-in_.15s_ease-out]"
          >
            <div className="p-6">
              <div className="flex items-start gap-3.5">
                <div className="mt-0.5 shrink-0">{TONE_ICON[tone]}</div>
                <div className="min-w-0">
                  <h3 className="text-sm font-semibold text-slate-900">
                    {state.title || TONE_TITLE[tone]}
                  </h3>
                  <p className="mt-2 text-sm leading-6 text-slate-600 whitespace-pre-wrap break-all">
                    {state.message}
                  </p>
                </div>
              </div>
            </div>
            <div className="flex justify-end gap-2 px-6 py-4 border-t border-slate-100 bg-slate-50/60 rounded-b-lg">
              {state.confirmMode && (
                <Button variant="secondary" onClick={() => close(false)}>
                  {state.cancelText || "取消"}
                </Button>
              )}
              <Button
                variant={state.danger ? "danger" : "primary"}
                onClick={() => close(true)}
                autoFocus
              >
                {state.okText || (state.confirmMode ? "确认" : "确定")}
              </Button>
            </div>
          </div>
        </div>
      )}
    </DialogContext.Provider>
  );
}