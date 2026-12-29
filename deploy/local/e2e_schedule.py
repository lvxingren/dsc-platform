#!/usr/bin/env python3
"""定时计划 + 资产目录按数据源 + 识别结果人工更新与审计 端到端验证。"""
import json
import sys
import time

import e2e_test
from e2e_test import call, check


def wait_task(tid, timeout=120):
    deadline = time.time() + timeout
    while time.time() < deadline:
        st = call("GET", f"/tasks/{tid}")
        if st["status"] in ("done", "failed", "cancelled"):
            return st
        time.sleep(2)
    return call("GET", f"/tasks/{tid}")


def main():
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    e2e_test.TOKEN = r["access"]
    ds = next(x for x in call("GET", "/datasources")["items"] if x["name"] == "本地PG目标库")

    print("[1] 资产目录按数据源展示")
    cat = call("GET", "/assets/catalog")["items"]
    item = next((c for c in cat if c["datasource"]["id"] == ds["id"]), None)
    check(item is not None, f"目录含数据源「{ds['name']}」（共 {len(cat)} 个数据源）")
    check(item["latest_task"] is not None and item["latest_task"]["status"] == "done", "附带最近完成扫描任务")
    check(len(item["instances"]) >= 1 and item["instances"][0]["tables"] >= 4, f"实例聚合: {item['instances']}")

    print("[2] 定时计划：创建 + 立即执行")
    existing = call("GET", "/schedules")["items"] or []
    sc = next((x for x in existing if x["name"] == "每日低峰扫描"), None)
    if sc is None:
        sc = call("POST", "/schedules", {
            "datasource_id": ds["id"], "name": "每日低峰扫描",
            "kind": "daily", "daily_time": "02:00",
            "enable_sampling": True, "sample_rows": 200, "min_confidence": 0.30,
        })
    check(sc["next_run_at"] is not None, f"每日计划下次执行: {sc['next_run_at']}")
    t = call("POST", f"/schedules/{sc['id']}/trigger")
    st = wait_task(t["id"])
    check(st["status"] == "done", f"手动触发任务 #{t['id']} 完成: {st['status']}")
    sc2 = next(x for x in call("GET", "/schedules")["items"] if x["id"] == sc["id"])
    check(sc2["last_task_id"] == t["id"], "计划记录最近任务")

    print("[3] 定时计划：到点自动触发（间隔 1 分钟，等调度器）")
    iv = next((x for x in (call("GET", "/schedules")["items"] or []) if x["name"] == "调度器自检"), None)
    if iv is None:
        iv = call("POST", "/schedules", {
            "datasource_id": ds["id"], "name": "调度器自检",
            "kind": "interval", "interval_minutes": 1,
            "enable_sampling": True, "sample_rows": 50, "min_confidence": 0.30,
        })
    print("    等待调度器（30s 轮询 + 1min 间隔，最长 100s）…")
    deadline = time.time() + 100
    fired = None
    while time.time() < deadline:
        cur = next(x for x in call("GET", "/schedules")["items"] if x["id"] == iv["id"])
        if cur["last_task_id"]:
            fired = cur
            break
        time.sleep(5)
    check(fired is not None, "调度器到点自动触发")
    if fired:
        ft = call("GET", f"/tasks/{fired['last_task_id']}")
        check(ft["name"].startswith("定时·"), f"自动任务名称: {ft['name']}")
        wait_task(ft["id"])
    # 清理自检计划
    call("DELETE", f"/schedules/{iv['id']}")
    check(all(x["id"] != iv["id"] for x in call("GET", "/schedules")["items"]), "自检计划已删除")

    print("[4] 识别结果人工更新 + 双审计")
    finds = call("GET", f"/findings?task_id={t['id']}&limit=500")["items"]
    target = next(f for f in finds if f["column_name"] == "emp_mobile")
    old_level = target["gb_general_level"]
    new_level = 3 if old_level != 3 else 2
    updated = call("PUT", f"/findings/{target['id']}", {
        "gb_l1": "个人身份信息", "gb_l2": "手机号码（人工核定）",
        "gb_general_level": new_level, "note": "端到端验证：与业务方确认后人工调整",
    })
    check(updated["updated_by"] == "admin", f"记录更新人: {updated['updated_by']}")
    check(updated["updated_at"] is not None, "记录更新时间")
    check(updated["gb_general_level"] == new_level and updated["review_status"] == "regraded",
          f"级别 {old_level}→{new_level}，状态 {updated['review_status']}")
    detail = call("GET", f"/findings/{target['id']}")
    edits = [x for x in detail["reviews"] if x["action"] == "edit"]
    check(len(edits) >= 1 and edits[-1]["reviewer_name"] == "admin", "复核历史含操作人用户名")
    changes = json.loads(edits[-1]["changes"])
    check(any(c["field"] == "gb_general_level" and c["old"] == old_level and c["new"] == new_level for c in changes),
          f"改前→改后留痕: {changes}")
    audit = call("GET", "/audit?limit=50")["items"]
    au = next((a for a in audit if a["action"] == "finding.update" and a["target"] == str(target["id"])), None)
    check(au is not None and au["username"] == "admin", "审计日志含 finding.update 与操作人")
    check("changes" in (au["detail"] if isinstance(au["detail"], dict) else json.loads(au["detail"] or "{}")),
          "审计详情含修改明细")

    print("[5] 人工更新校验")
    for body, msg in [
        ({"gb_l1": "个人身份信息", "gb_l2": "x", "gb_general_level": 2, "note": ""}, "空说明应 400"),
        ({"gb_l1": "不存在类别", "gb_l2": "x", "gb_general_level": 2, "note": "n"}, "非法类别应 400"),
        ({"gb_l1": "个人身份信息", "gb_l2": "x", "gb_general_level": 9, "note": "n"}, "越界级别应 400"),
    ]:
        try:
            call("PUT", f"/findings/{target['id']}", body)
            check(False, msg)
        except RuntimeError as e:
            check("400" in str(e), msg)

    print("[6] 计划启停")
    call("PUT", f"/schedules/{sc['id']}", dict(sc, enabled=False))
    off = next(x for x in call("GET", "/schedules")["items"] if x["id"] == sc["id"])
    check(off["enabled"] is False, "停用生效")
    call("PUT", f"/schedules/{sc['id']}", dict(sc, enabled=True))
    on = next(x for x in call("GET", "/schedules")["items"] if x["id"] == sc["id"])
    check(on["enabled"] is True, "重新启用（保留供控制台演示）")

    print()
    if e2e_test.FAILS:
        print(f"共 {len(e2e_test.FAILS)} 项失败")
        sys.exit(1)
    print("定时计划/资产目录/人工更新 端到端全部 PASS")


if __name__ == "__main__":
    main()