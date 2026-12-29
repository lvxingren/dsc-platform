#!/usr/bin/env python3
"""Open API 端到端：Key 生命周期 / 实时识别 / 标签 lookup / 批量查询 / 规则口径 / 限流 / 吊销 / 审计。
识别精度与脱敏纪律同控制台口径：身份证样本强命中 R002 4 级，响应不含明文。
"""
import json
import urllib.error
import urllib.parse
import urllib.request

import e2e_test
from e2e_test import call, check

OPEN = "http://127.0.0.1:8080/open/v1"


def ocall(method, path, key=None, body=None, expect=None):
    req = urllib.request.Request(OPEN + path, method=method)
    req.add_header("Content-Type", "application/json")
    if key:
        req.add_header("X-API-Key", key)
    data = json.dumps(body).encode() if body is not None else None
    try:
        with urllib.request.urlopen(req, data=data, timeout=30) as res:
            code, payload = res.status, json.loads(res.read())
    except urllib.error.HTTPError as e:
        code, payload = e.code, json.loads(e.read() or b"{}")
    if expect is not None:
        check(code == expect, f"{method} {path} -> {code}（期望 {expect}）")
    return code, payload


def main():
    print("[1] 登录与 Key 创建")
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    e2e_test.TOKEN = r["access"]
    d = call("POST", "/keys", {"name": "e2e-导出平台"})
    key, kid = d["key"], d["record"]["id"]
    check(key.startswith("dsc_") and len(key) > 40, "Key 格式 dsc_ + 随机串")
    check(d["record"]["key_prefix"] == key[:12] + "…", "库中仅前缀展示")

    print("[2] 认证：ping / 无效 Key / 缺 Key")
    _, p = ocall("GET", "/ping", key, expect=200)
    check(p.get("ok") is True and p.get("key_name") == "e2e-导出平台", "ping 返回 Key 名称")
    ocall("GET", "/ping", "dsc_invalidinvalidinvalid", expect=401)
    ocall("GET", "/ping", None, expect=401)

    print("[3] 实时识别 identify（样本不落盘 + 脱敏）")
    body = {
        "instance": "e2e-open", "db": "biz", "table": "t_customer",
        "columns": [
            {"name": "id_card", "type": "varchar(18)", "comment": "身份证号",
             "samples": ["110101199003071233"] * 5},
            {"name": "phone", "type": "varchar(11)", "comment": "手机号",
             "samples": ["13800138000"] * 5},
            {"name": "remark", "type": "text"},
        ],
    }
    _, p = ocall("POST", "/identify", key, body, expect=200)
    res = {x["column"]: x for x in p["results"]}
    check(len(p["results"]) == 3, "三字段全返回（含无命中）")
    ic = res["id_card"]
    check(ic["rule_id"] == "R002" and ic["gb_general_level"] == 4 and ic["sensitive_pi"] is True,
          f"身份证 R002 4 级敏感（conf={ic['confidence']}）")
    check(ic["confidence"] >= 0.9, "强命中置信度 >= 0.9")
    check(res["phone"]["rule_id"] == "R001", "手机号 R001")
    check(res["remark"]["status"] == "no_hit", "无命中字段 status=no_hit")
    check("110101199003071233" not in json.dumps(p), "响应不含明文身份证")
    check("*" in (ic.get("fragments") or ""), "片段已脱敏")

    print("[4] lookup 与 classifications（已落盘标签）")
    f0 = call("GET", "/findings?limit=1")["items"][0]
    inst, db, tbl, col = f0["instance"], f0["db_name"], f0["table_name"], f0["column_name"]
    q = f"instance={urllib.parse.quote(inst)}&db={db}&table={tbl}&column={col}"
    _, p = ocall("GET", f"/lookup?{q}", key, expect=200)
    check(p.get("found") is True and p["finding"]["column_name"] == col, "lookup 命中最近扫描标签")
    _, p = ocall("GET", f"/lookup?instance={urllib.parse.quote(inst)}&db={db}&table={tbl}&column=zz_not_exist", key, expect=200)
    check(p.get("found") is False, "未识别字段 found=false")
    _, p = ocall("GET", f"/classifications?db={db}&limit=5", key, expect=200)
    check(p["total"] > 0 and len(p["items"]) <= 5, f"classifications 分页（total={p['total']}）")
    _, p = ocall("GET", f"/classifications?db={db}&level=4&limit=50", key, expect=200)
    check(all(x["gb_general_level"] == 4 for x in p["items"]), "level=4 过滤生效")
    ocall("GET", "/lookup?db=x", key, expect=400)

    print("[5] 规则口径")
    _, p = ocall("GET", "/rules", key, expect=200)
    check(p["total"] >= 22 and all("gb_l1" in x for x in p["items"]), f"规则清单 {p['total']} 条含类别")

    print("[6] 限流（每 Key 60/min 突发 20）")
    rk = call("POST", "/keys", {"name": "e2e-限流验证"})["key"]
    codes = [ocall("GET", "/ping", rk)[0] for _ in range(25)]
    check(429 in codes and codes[0] == 200, f"突发后出现 429（{codes.count(429)} 次）")
    call("POST", f"/keys/{call('GET', '/keys')['items'][0]['id']}/revoke")  # 吊销限流 Key（最新创建）

    print("[7] 审计留痕")
    audit = call("GET", "/audit?limit=100")["items"]
    check(any(a["action"] == "open.identify" and a["username"] == "apikey:e2e-导出平台" for a in audit),
          "open.identify 审计（操作人=apikey:名称）")
    check(any(a["action"] == "key.create" for a in audit), "key.create 审计")

    print("[8] 吊销立即生效")
    call("POST", f"/keys/{kid}/revoke")
    ocall("GET", "/ping", key, expect=401)
    rec = [k for k in call("GET", "/keys")["items"] if k["id"] == kid][0]
    check(rec["revoked_at"] is not None and rec["calls"] > 0, "吊销标记 + 调用计数留痕")

    print("[9] 参数校验（有效 Key）")
    vk = call("POST", "/keys", {"name": "e2e-参数校验"})["key"]
    vid = [k for k in call("GET", "/keys")["items"] if k["name"] == "e2e-参数校验"][0]["id"]
    ocall("POST", "/identify", vk, {"columns": []}, expect=400)
    ocall("POST", "/identify", vk, {"columns": [{"name": "x", "type": "text", "samples": ["a"] * 201}]}, expect=400)
    ocall("POST", "/identify", vk, {"columns": [{"name": "x", "type": "text"}], "min_confidence": 1.5}, expect=400)
    call("POST", f"/keys/{vid}/revoke")
    ocall("POST", "/identify", rk, {"columns": []}, expect=401)  # 已吊销 Key 先拒
    print(f"\n{'ALL PASS' if not e2e_test.FAILS else f'FAILS: {e2e_test.FAILS}'}")
    raise SystemExit(1 if e2e_test.FAILS else 0)


if __name__ == "__main__":
    main()