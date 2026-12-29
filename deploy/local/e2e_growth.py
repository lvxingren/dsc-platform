#!/usr/bin/env python3
"""增长能力端到端：结果对比 / 批量复核 / Webhook 通知 / 登录锁定 / 审计导出 / stats 增强。
增量对比用真实 DDL 变化验证：给目标表加敏感列 → 重扫 → diff 应报新增。
"""
import http.server
import json
import subprocess
import sys
import threading
import time

import e2e_test
from e2e_test import call, check

RECEIVED = []


class Hook(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        RECEIVED.append(json.loads(body))
        self.send_response(200)
        self.end_headers()

    def log_message(self, *a):
        pass


def psql(sql):
    subprocess.run(["psql", "-p", "5433", "-U", "dsc", "-d", "dsc_target", "-c", sql],
                   check=True, capture_output=True)


def scan(ds_id, name):
    t = call("POST", "/tasks", {
        "datasource_id": ds_id, "name": name,
        "enable_sampling": True, "sample_rows": 50, "min_confidence": 0.30,
    })
    deadline = time.time() + 120
    while time.time() < deadline:
        st = call("GET", f"/tasks/{t['id']}")
        if st["status"] in ("done", "failed", "cancelled"):
            break
        time.sleep(2)
    assert st["status"] == "done", f"任务未完成: {st}"
    return st


def main():
    print("[1] 登录与 stats 增强")
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    e2e_test.TOKEN = r["access"]
    st = call("GET", "/stats")
    check("high_risk_pending" in st and isinstance(st["high_risk_pending"], int),
          f"stats.high_risk_pending={st['high_risk_pending']}")
    check(isinstance(st.get("by_review"), list) and len(st["by_review"]) > 0, "stats.by_review 复核进度分布")

    print("[2] Webhook 配置与测试推送")
    srv = http.server.HTTPServer(("127.0.0.1", 9099), Hook)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    call("PUT", "/settings/webhook", {
        "enabled": True, "url": "http://127.0.0.1:9099/hook", "on_done": True, "on_failed": True,
    })
    call("POST", "/settings/webhook/test")
    time.sleep(0.5)
    check(any(x.get("event") == "test" for x in RECEIVED), "测试推送已到达接收端")

    print("[3] 增量对比：真实 DDL 变化")
    ds = next(x for x in call("GET", "/datasources")["items"] if x["name"] == "本地PG目标库")
    base = scan(ds["id"], "增量基准")
    psql("ALTER TABLE t_customer ADD COLUMN IF NOT EXISTS tmp_id_card VARCHAR(32)")
    psql("UPDATE t_customer SET tmp_id_card='110101199003071233'")
    try:
        target = scan(ds["id"], "增量验证")
        d = call("GET", f"/tasks/{target['id']}/diff")
        diff = d["diff"]
        check(diff["base_task_id"] == base["id"], f"自动选择上次完成任务 #{diff['base_task_id']} 为基准")
        added_cols = [x["column_name"] for x in diff["added"]]
        check("tmp_id_card" in added_cols, f"新增识别含 tmp_id_card: {added_cols}")
        check(diff["added_count"] >= 1, f"新增计数 {diff['added_count']}")
        # 恢复原状后再扫一次，应报消失
        psql("ALTER TABLE t_customer DROP COLUMN tmp_id_card")
        third = scan(ds["id"], "增量恢复")
        d2 = call("GET", f"/tasks/{third['id']}/diff?against={target['id']}")["diff"]
        check(any(x["column_name"] == "tmp_id_card" for x in d2["removed"]), "恢复后 diff 报消失字段")
    finally:
        psql("ALTER TABLE t_customer DROP COLUMN IF EXISTS tmp_id_card")
    # 同态对比：恢复后与基准完全一致
    d3 = call("GET", f"/tasks/{third['id']}/diff?against={base['id']}")["diff"]
    check(d3["added_count"] == 0 and d3["removed_count"] == 0 and d3["changed_count"] == 0,
          "恢复后与基准对比无变化")

    print("[4] Webhook 扫描终态推送")
    time.sleep(1)
    done_events = [x for x in RECEIVED if x.get("event") == "scan.done"]
    check(len(done_events) >= 2, f"收到 {len(done_events)} 条 scan.done 推送")
    if done_events:
        p = done_events[-1]
        check(p["task"]["datasource"] == "本地PG目标库" and "findings" in p["stats"],
              f"载荷含数据源与统计: findings={p['stats']['findings']} high_risk={p['stats']['high_risk']}")
    # 关闭通知，避免后续测试打扰
    call("PUT", "/settings/webhook", {"enabled": False, "url": "http://127.0.0.1:9099/hook",
                                      "on_done": True, "on_failed": True})
    srv.shutdown()

    print("[5] 批量复核")
    pend = call("GET", "/findings?review_status=pending&limit=3")["items"]
    if len(pend) >= 2:
        ids = [x["id"] for x in pend[:2]]
        r = call("POST", "/findings/batch-review", {"ids": ids, "action": "confirm", "note": "e2e 批量确认验证"})
        check(r["updated"] == 2, f"批量确认 {r['updated']} 条")
        detail = call("GET", f"/findings/{ids[0]}")
        check(detail["finding"]["review_status"] == "confirmed", "状态已确认")
        check(any(x["action"] == "confirm" and x["reviewer_name"] == "admin" for x in detail["reviews"]),
              "逐条复核留痕含操作人")
        audit = call("GET", "/audit?limit=20")["items"]
        check(any(a["action"] == "finding.batch_review" for a in audit), "审计含 finding.batch_review")
    else:
        check(False, f"待复核不足 2 条（{len(pend)}），无法验证批量")
    for body, msg in [
        ({"ids": [1], "action": "confirm", "note": ""}, "空说明应 400"),
        ({"ids": [1], "action": "regrade", "note": "n"}, "非 confirm/reject 应 400"),
        ({"ids": [], "action": "confirm", "note": "n"}, "空选择应 400"),
    ]:
        try:
            call("POST", "/findings/batch-review", body)
            check(False, msg)
        except RuntimeError as e:
            check("400" in str(e), msg)

    print("[6] 登录失败锁定（专用账号，不影响 admin）")
    uname = "locktest_e2e"
    try:
        call("POST", "/users", {"username": uname, "password": "Lock@12345", "role": "auditor"})
    except RuntimeError:
        pass  # 已存在
    for i in range(5):
        try:
            call("POST", "/auth/login", {"username": uname, "password": "wrong-pass"})
        except RuntimeError as e:
            check("401" in str(e), f"第 {i+1} 次错误密码 401")
    try:
        call("POST", "/auth/login", {"username": uname, "password": "Lock@12345"})
        check(False, "锁定后正确密码也应拒绝")
    except RuntimeError as e:
        check("423" in str(e), "第 6 次正确密码被 423 锁定")
    audit = call("GET", "/audit?limit=20")["items"]
    check(any(a["action"] == "auth.locked" and a["username"] == uname for a in audit), "审计含 auth.locked")

    print("[7] 审计导出 CSV")
    raw = call("GET", "/audit/export", raw=True)
    check(raw.startswith(b"\xef\xbb\xbf"), "带 BOM（Excel 直开不乱码）")
    text = raw.decode("utf-8-sig")
    check(text.splitlines()[0].startswith("ID,时间,用户,动作"), "CSV 表头正确")
    check(len(text.splitlines()) > 10, f"导出 {len(text.splitlines())-1} 行")

    print()
    if e2e_test.FAILS:
        print(f"共 {len(e2e_test.FAILS)} 项失败")
        sys.exit(1)
    print("增长能力端到端全部 PASS")


if __name__ == "__main__":
    main()