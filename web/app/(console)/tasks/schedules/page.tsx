"use client";

import SchedulesPanel from "@/components/schedules-panel";

export default function SchedulesPage() {
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900">定时计划</h1>
        <p className="text-xs text-slate-400 mt-0.5">
          按间隔或每天定点自动创建扫描任务，worker 调度器到点触发，支持手动立即执行
        </p>
      </div>
      <SchedulesPanel />
    </div>
  );
}