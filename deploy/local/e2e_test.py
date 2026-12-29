#!/usr/bin/env python3
"""端到端验证：本地 PG 目标库 → 数据源 → 扫描 → findings/gaps → 复核 → 报告。
全部走真实 HTTP API 与真实 worker 扫描，断言口径与原型 selftest 对齐。
"""
import json
import sys
import time
import urllib.request
import urllib.error

BASE = "http://127.0.0.1:8080/api"
TOKEN = None
FAILS = []


def call(method, path, body=None, raw=False):
    req = urllib.request.Request(BASE + path, method=method)
    req.add_header("Content-Type", "application/json")
    if TOKEN:
        req.add_header("Authorization", "Bearer " + TOKEN)
    data = json.dumps(body).encode() if body is not None else None
    try:
        with urllib.request.urlopen(req, data=data, timeout=30) as res:
            payload = res.read()
            return payload if raw else json.loads(payload)
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{method} {path} -> {e.code}: {e.read().decode()[:300]}")


def check(ok, msg):
    print(("  PASS " if ok else "  FAIL ") + msg)
    if not ok:
        FAILS.append(msg)


def main():
    global TOKEN
    print("[1] 登录与 RBAC")
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    TOKEN = r["access"]
    check(r["user"]["role"] == "admin", "admin 登录成功")

    print("[2] 数据源：本地 PG 只读账号")
    existing = call("GET", "/datasources")["items"] or []
    ds = next((x for x in existing if x["name"] == "本地PG目标库"), None)
    if ds is None:
        ds = call("POST", "/datasources", {
            "name": "本地PG目标库", "kind": "direct_pg",
            "host": "127.0.0.1", "port": 5433,
            "username": "dsc_ro", "password": "dsc_ro_pw",
        })
    ds_id = ds["id"]
    t = call("POST", f"/datasources/{ds_id}/test")
    check(t.get("ok") is True, f"连通性测试: {t.get('message')}")

    print("[3] 创建扫描任务并等待完成")
    task = call("POST", "/tasks", {
        "datasource_id": ds_id, "name": "端到端验证",
        "enable_sampling": True, "sample_rows": 200, "min_confidence": 0.30,
    })
    tid = task["id"]
    deadline = time.time() + 120
    while time.time() < deadline:
        st = call("GET", f"/tasks/{tid}")
        if st["status"] in ("done", "failed", "cancelled"):
            break
        time.sleep(2)
    check(st["status"] == "done", f"任务完成: {st['status']} {st['done_jobs']}/{st['total_jobs']}（失败 {st['failed_jobs']}）")

    print("[4] 资产底账")
    insts = call("GET", f"/assets/instances?task_id={tid}")["items"]
    check(len(insts) >= 1 and insts[0]["tables"] >= 4, f"实例资产: {insts}")

    print("[5] 识别结果口径")
    finds = call("GET", f"/findings?task_id={tid}&limit=500")["items"]
    by_col = {}
    for f in finds:
        by_col.setdefault(f["column_name"], []).append(f)
        print(f"    {f['db_name']}.{f['table_name']}.{f['column_name']:<14} {f['rule_id']} {f['rule_name']:<10} "
              f"conf={f['confidence']:.2f} level={f['gb_general_level']} review={f['review_status']}")

    def hit(col, rule=None):
        rows = by_col.get(col, [])
        return any((rule is None or x["rule_id"] == rule) for x in rows)

    check(hit("id_card_no"), "身份证号命中")
    check(hit("mobile"), "手机号命中")
    check(hit("bank_card_no"), "银行卡号命中（Luhn）")
    check(hit("email"), "邮箱命中")
    check(hit("password_hash"), "口令哈希命中")
    check(hit("national_id"), "泰国身份证号命中")
    check(hit("cust_name"), "中文姓名命中")
    check(not hit("order_no"), "订单号不误报")

    idf = by_col["id_card_no"][0]
    check(idf["gb_general_level"] is not None and idf["gb_general_level"] >= 4,
          f"身份证 H.4 下限 ≥4 级: {idf['gb_general_level']}")
    check("H.4" in idf["floor_basis"] or "敏感个人信息" in idf["floor_basis"], "下限条款原文留痕")
    check(idf["confidence"] >= 0.90, f"四信号全中自动判定 conf={idf['confidence']}")

    pw = by_col["password_hash"][0]
    check(pw["fragments"] == "", "口令类零片段纪律")
    blob = json.dumps(finds, ensure_ascii=False)
    check("110101199003071233" not in blob, "结果不含明文身份证号")
    check("6222021234567894" not in blob, "结果不含明文银行卡号")
    check("13800000000" not in blob, "结果不含明文手机号")
    check("***" in idf["fragments"], "身份证片段已脱敏")

    print("[6] gaps 与复核")
    gaps = call("GET", f"/tasks/{tid}/gaps")["items"] or []
    print(f"    gaps={len(gaps)}")
    pending = [f for f in finds if f["review_status"] == "pending"]
    if pending:
        f0 = pending[0]
        call("POST", f"/findings/{f0['id']}/review", {"action": "confirm", "note": "端到端验证确认"})
        d = call("GET", f"/findings/{f0['id']}")
        check(d["finding"]["review_status"] == "confirmed", f"复核确认留痕（{f0['column_name']}）")
        check(len(d["reviews"]) >= 1, "复核记录可查")
    else:
        print("    （本批无待复核项，跳过复核操作）")

    print("[7] 报告导出")
    call("POST", f"/tasks/{tid}/report")
    reps = call("GET", "/reports")["items"]
    rep = [x for x in reps if x["task_id"] == tid][0]
    xlsx = call("GET", f"/reports/{rep['id']}/download", raw=True)
    check(xlsx[:2] == b"PK" and len(xlsx) > 5000, f"xlsx 下载 {len(xlsx)} 字节")
    import io
    from openpyxl import load_workbook
    wb = load_workbook(io.BytesIO(xlsx))
    check(len(wb.sheetnames) == 4, f"四 sheet: {wb.sheetnames}")
    summary = "\n".join(str(c.value) for row in wb[wb.sheetnames[0]].iter_rows() for c in row if c.value)
    check("口径" in summary or "GB/T 43697" in summary, "汇总含口径声明")
    check("Sheet1" not in wb.sheetnames, "无残留默认 sheet")

    print("[8] 统计与审计")
    stats = call("GET", "/stats")
    check(stats["findings"] >= 8, f"stats.findings={stats['findings']}")
    audit = call("GET", "/audit?limit=100")["items"]
    actions = {a["action"] for a in audit}
    check({"auth.login", "task.create", "report.download"} <= actions, f"审计留痕: {sorted(actions)}")

    print()
    if FAILS:
        print(f"共 {len(FAILS)} 项失败:")
        for m in FAILS:
            print(" -", m)
        sys.exit(1)
    print("端到端验证全部通过 ✔")


if __name__ == "__main__":
    main()