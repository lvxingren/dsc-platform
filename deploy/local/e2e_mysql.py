#!/usr/bin/env python3
"""MySQL 直连通道端到端验证（本地 brew MySQL，只读账号）。"""
import sys
import time

from e2e_test import call, check, FAILS
import e2e_test


def main():
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    e2e_test.TOKEN = r["access"]
    check(r["user"]["role"] == "admin", "admin 登录")

    existing = call("GET", "/datasources")["items"] or []
    ds = next((x for x in existing if x["name"] == "本地MySQL目标库"), None)
    if ds is None:
        ds = call("POST", "/datasources", {
            "name": "本地MySQL目标库", "kind": "direct_mysql",
            "host": "127.0.0.1", "port": 3306,
            "username": "dsc_ro", "password": "dsc_ro_pw",
        })
    t = call("POST", f"/datasources/{ds['id']}/test")
    check(t.get("ok") is True, f"连通性: {t.get('message')}")

    task = call("POST", "/tasks", {
        "datasource_id": ds["id"], "name": "MySQL端到端",
        "enable_sampling": True, "sample_rows": 200, "min_confidence": 0.30,
    })
    tid = task["id"]
    deadline = time.time() + 120
    while time.time() < deadline:
        st = call("GET", f"/tasks/{tid}")
        if st["status"] in ("done", "failed", "cancelled"):
            break
        time.sleep(2)
    check(st["status"] == "done", f"任务: {st['status']} {st['done_jobs']}/{st['total_jobs']}")

    finds = call("GET", f"/findings?task_id={tid}&limit=500")["items"] or []
    by_col = {}
    for f in finds:
        by_col.setdefault(f["column_name"], []).append(f)
        print(f"    {f['db_name']}.{f['table_name']}.{f['column_name']:<14} {f['rule_id']} conf={f['confidence']:.2f} level={f['gb_general_level']}")
    for col in ("id_card_no", "mobile", "bank_card_no", "email", "cust_name"):
        check(col in by_col, f"{col} 命中")
    check("order_no" not in by_col, "订单号不误报")
    idf = by_col["id_card_no"][0]
    check(idf["gb_general_level"] >= 4 and idf["confidence"] >= 0.90, "身份证 ≥4 级且自动判定")
    import json
    blob = json.dumps(finds, ensure_ascii=False)
    check("110101199003071233" not in blob and "6222021234567894" not in blob, "无明文证号/卡号")
    gaps = call("GET", f"/tasks/{tid}/gaps")["items"] or []
    check(len(gaps) == 0, f"gaps=0（实际 {len(gaps)}）")

    print()
    if FAILS:
        print(f"{len(FAILS)} 项失败")
        sys.exit(1)
    print("MySQL 通道端到端通过 ✔")


if __name__ == "__main__":
    main()