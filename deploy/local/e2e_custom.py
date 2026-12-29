#!/usr/bin/env python3
"""自定义规则端到端：匹配验证接口 → 创建规则 → 真实扫描命中 → 启停。
依赖 e2e_test.py 的 call/check；目标库 t_employee.emp_no 已由准备步骤加入。
"""
import sys
import time

import e2e_test
from e2e_test import call, check

DEF = {
    "name": "内部员工工号",
    "category": "个人教育工作信息",
    "sensitive_pi": False,
    "level": 2,
    "name_regex": r"^(emp_no|staff_id)$",
    "comment_keywords": ["工号", "员工编号"],
    "value_regex": r"EMP\d{6}",
}


def main():
    r = call("POST", "/auth/login", {"username": "admin", "password": "Admin@12345"})
    e2e_test.TOKEN = r["access"]

    print("[1] 匹配验证接口（真实引擎试跑）")
    res = call("POST", "/rules/test", {
        "rule": DEF, "field_name": "emp_no", "comment": "员工工号",
        "samples": ["EMP000001", "EMP000002", "EMP000003", "EMP000004"],
    })
    check(res["matched"] and res["name_hit"] and res["comment_hit"], "三信号命中（名称+注释+内容）")
    check(res["content_hits"] == 4 and res["content_rate"] == 1.0, "内容 4/4 全命中")
    check(res["confidence"] >= 0.9, f"置信度 {res['confidence']}")
    check(res["general_level"] == 2, f"建议级别 2 生效: {res['general_level']}")

    neg = call("POST", "/rules/test", {
        "rule": DEF, "field_name": "remark", "comment": "备注", "samples": ["hello", "world"],
    })
    check(not neg["matched"], "无关字段不误报")

    # 敏感个人信息：建议 3 级不可低于 H.4 下限 4
    sens = dict(DEF, sensitive_pi=True, level=3)
    sr = call("POST", "/rules/test", {"rule": sens, "field_name": "emp_no", "samples": ["EMP000001"]})
    check(sr["general_level"] == 4, f"H.4 下限兜底: 建议3级 → 实际{sr['general_level']}级")

    print("[2] 非法定义被拒绝")
    try:
        call("POST", "/rules/test", {"rule": dict(DEF, name_regex="(["), "field_name": "x"})
        check(False, "非法正则应 400")
    except RuntimeError as e:
        check("400" in str(e), "非法正则返回 400")
    try:
        call("POST", "/rules/custom", dict(DEF, name_regex="", comment_keywords=[], value_regex=""))
        check(False, "无信号应 400")
    except RuntimeError as e:
        check("400" in str(e), "无任何信号返回 400")

    print("[3] 创建自定义规则")
    existing = call("GET", "/rules")["custom_rules"] or []
    cr = next((x for x in existing if x["name"] == DEF["name"]), None)
    if cr is None:
        cr = call("POST", "/rules/custom", DEF)
    check(cr["rule_id"].startswith("CR-"), f"规则已创建: {cr['rule_id']}")
    rules = call("GET", "/rules")
    check(any(x["rule_id"] == cr["rule_id"] for x in rules["custom_rules"]), "GET /rules 返回自定义规则")

    print("[4] 真实扫描命中自定义规则")
    ds = next(x for x in call("GET", "/datasources")["items"] if x["name"] == "本地PG目标库")
    task = call("POST", "/tasks", {
        "datasource_id": ds["id"], "name": "自定义规则验证",
        "enable_sampling": True, "sample_rows": 200, "min_confidence": 0.30,
    })
    tid = task["id"]
    deadline = time.time() + 120
    while time.time() < deadline:
        st = call("GET", f"/tasks/{tid}")
        if st["status"] in ("done", "failed", "cancelled"):
            break
        time.sleep(2)
    check(st["status"] == "done", f"扫描完成: {st['status']}")
    finds = call("GET", f"/findings?task_id={tid}&limit=500")["items"]
    emp = [f for f in finds if f["column_name"] == "emp_no"]
    check(any(f["rule_id"] == cr["rule_id"] for f in emp),
          f"emp_no 被自定义规则 {cr['rule_id']} 命中（共 {len(emp)} 条候选）")
    top = next((f for f in emp if f["rule_id"] == cr["rule_id"]), None)
    if top:
        check(top["gb_general_level"] == 2, f"命中分级 2 级: {top['gb_general_level']}")
        check(top["confidence"] >= 0.9, f"命中置信度 {top['confidence']}")
        check("EMP" not in "".join(top.get("fragments") or []) or "*" in "".join(top.get("fragments") or []),
              "片段已脱敏")

    print("[5] 启停")
    call("PUT", f"/rules/custom/{cr['id']}", dict(DEF, enabled=False))
    off = next(x for x in call("GET", "/rules")["custom_rules"] if x["id"] == cr["id"])
    check(off["enabled"] is False, "停用生效")
    call("PUT", f"/rules/custom/{cr['id']}", dict(DEF, enabled=True))
    on = next(x for x in call("GET", "/rules")["custom_rules"] if x["id"] == cr["id"])
    check(on["enabled"] is True, "重新启用（保留供控制台演示）")

    print()
    if e2e_test.FAILS:
        print(f"共 {len(e2e_test.FAILS)} 项失败")
        sys.exit(1)
    print("自定义规则端到端全部 PASS")


if __name__ == "__main__":
    main()