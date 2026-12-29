# 生成《DSC 数据分类分级平台部署与自动化方案》Word 文档。
# 运行: PYTHONPATH=/tmp/pylibs python3 deploy/auto/make_deploy_doc.py
import pathlib
from docx import Document
from docx.shared import Pt, RGBColor
from docx.enum.text import WD_ALIGN_PARAGRAPH

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT / "deploy" / "DSC平台部署与自动化方案.docx"

doc = Document()
style = doc.styles["Normal"]
style.font.name = "Calibri"
style.font.size = Pt(10.5)


def h1(t):
    doc.add_heading(t, level=1)


def h2(t):
    doc.add_heading(t, level=2)


def p(t):
    doc.add_paragraph(t)


def code(t):
    par = doc.add_paragraph()
    run = par.add_run(t)
    run.font.name = "Consolas"
    run.font.size = Pt(9)
    par.paragraph_format.left_indent = Pt(12)


def table(headers, rows):
    tb = doc.add_table(rows=1, cols=len(headers))
    tb.style = "Table Grid"
    for i, h in enumerate(headers):
        tb.rows[0].cells[i].text = h
    for r in rows:
        cells = tb.add_row().cells
        for i, v in enumerate(r):
            cells[i].text = str(v)
    return tb


title = doc.add_heading("DSC 数据分类分级平台\n部署与自动化方案", level=0)
sub = doc.add_paragraph("一体化单二进制形态 · 版本 aio2 · 配套自动化套件 deploy/auto")
sub.alignment = WD_ALIGN_PARAGRAPH.CENTER

h1("上篇　部署方案")

h2("1　概述与部署形态")
p("平台采用 EASM 式一体化单包形态：前端控制台静态产物 embed 进 Go 二进制，扫描 worker 并入同进程，"
  "单端口同时提供控制台 UI、/api（JWT）、/open/v1（API Key 对外能力）、/healthz（探活）。"
  "部署即「一个可执行文件 + 一个配置文件」，解压填配置后直接执行；无 Node、无 nginx、无多服务编排依赖，"
  "唯一外部依赖为 PostgreSQL 平台库。")
table(["形态", "适用场景", "组件"],
      [["一体化单二进制（推荐）", "生产单机/虚拟机/信创 Linux", "dsc 单进程 + PostgreSQL"],
       ["docker-compose", "已有容器基础设施", "postgres + api + worker×2 + web"],
       ["开发模式", "本地研发", "run_local.sh（PG + api + worker + next dev/start）"]])

h2("2　环境要求矩阵")
table(["项", "最低", "推荐", "说明"],
      [["操作系统", "Linux x86_64 / ARM64", "同左", "静态 ELF，无 glibc 依赖，任意发行版"],
       ["CPU / 内存", "2C / 2G", "4C / 4G", "worker 并发与扫描规模相关"],
       ["磁盘", "20G", "50G+", "报告落盘 + 备份保留"],
       ["PostgreSQL", "14", "16", "平台库独立实例或托管；迁移启动时自动幂等执行"],
       ["Node.js", "不需要", "不需要", "前端已 embed；仅构建机需要 Node 20"],
       ["nginx", "不需要", "可选", "仅做 443 TLS 终结"],
       ["端口", "8080（内网）", "443（对外）", "单端口全能力；防火墙仅放行入口端口"]])

h2("3　部署拓扑")
code("用户/外部系统 ──443── nginx(可选TLS) ──→ dsc 单进程 :8080\n"
     "                                    ├─ /            控制台 UI（embed 静态）\n"
     "                                    ├─ /api/        控制台 API（JWT）\n"
     "                                    ├─ /open/v1/    对外能力（API Key + 限流 + 审计）\n"
     "                                    ├─ /healthz     探活\n"
     "                                    └─ worker×N     进程内扫描（SKIP LOCKED 抢占）\n"
     "dsc ──5432──→ PostgreSQL 平台库（独立账号）\n"
     "dsc ──只读──→ 目标业务库（MySQL/PG/Archery 通道）")
p("水平扩展：多机部署时各实例共用同一平台库，worker 队列天然竞争互斥；入口层负载均衡挂多实例即可。"
  "进程内 worker 并发由 DSC_WORKERS 控制（1-16，默认 2）。")

h2("4　部署步骤")
p("步骤一　构建（构建机，macOS/Linux 均可交叉编译）：")
code("bash deploy/binary/build.sh v1.0.0 amd64        # 产物 dist/dsc-v1.0.0-linux-amd64.tar.gz（约6.7MB）")
p("步骤二　传输与解压（目标机）：")
code("scp dist/dsc-v1.0.0-linux-amd64.tar.gz target:/tmp/\n"
     "tar -xzf /tmp/dsc-v1.0.0-linux-amd64.tar.gz && cd dsc-v1.0.0-linux-amd64")
p("步骤三　配置（密钥用 openssl rand -hex 32 生成）：")
code("cp dsc.env.example dsc.env && vi dsc.env\n"
     "# 必填: DSC_DATABASE_URL / DSC_JWT_SECRET / DSC_MASTER_KEY / DSC_ADMIN_PASSWORD")
p("步骤四　直接执行与验证：")
code("./dsc                                          # 自动加载同目录 dsc.env\n"
     "curl -sf http://127.0.0.1:8080/healthz         # {\"ok\":true,\"service\":\"dsc-api\"}\n"
     "# 浏览器访问 http://<host>:8080 登录控制台")
p("可选守护化（开机自启/崩溃自愈）：sudo bash install.sh 安装 systemd 单元 dsc.service；"
  "可选 TLS：nginx-dsc.conf 装入 /etc/nginx/conf.d 并 certbot 签证书。")

h2("5　配置矩阵（dsc.env）")
table(["变量", "必填", "默认", "说明"],
      [["DSC_DATABASE_URL", "是", "—", "平台库 DSN；独立账号、非 superuser"],
       ["DSC_JWT_SECRET", "是", "—", "≥32 字符；openssl rand -hex 32"],
       ["DSC_MASTER_KEY", "是", "—", "64 位 hex；数据源凭据加密主密钥，离线备份"],
       ["DSC_ADMIN_PASSWORD", "首装", "—", "仅用户表为空时种子；首登即改"],
       ["DSC_API_ADDR", "否", ":8080", "单端口全能力监听地址"],
       ["DSC_WORKERS", "否", "2", "进程内扫描并发 1-16"],
       ["DSC_REPORT_DIR", "否", "./reports", "报告落盘目录"],
       ["DSC_ALLOWED_ORIGINS", "否", "localhost:3000", "CORS 白名单；同源部署留空即可"],
       ["WORKER_ID", "否", "主机名-aioN-pid", "worker 标识（审计/日志）"]])
p("加载顺序：进程环境变量 > 可执行文件同目录 dsc.env > 工作目录 dsc.env（release 符号链接布局）。")

h2("6　安全加固")
for t in ["密钥文件 0640 root:dsc，不入版本库；DSC_MASTER_KEY 离线备份（丢失=已存数据源凭据不可解密）。",
          "平台库独立非 superuser 账号；目标业务库一律只读账号（只读旁路纪律）。",
          "systemd 沙箱：NoNewPrivileges + ProtectSystem=strict + PrivateTmp，仅放行报告目录写。",
          "对外仅暴露 80/443；TLS 由 nginx 终结；/open/v1 具备 Key 认证、60/min 令牌桶限流、全量审计。",
          "Open API Key 仅存 SHA-256 哈希，明文创建时一次性展示；吊销即时生效。",
          "识别样本仅内存处理不落盘，结果片段脱敏；审计留痕含 apikey:<名称> 主体。"]:
    p("• " + t)

h2("7　备份与恢复")
p("备份内容：平台库 pg_dump（-Fc 自定义格式）+ reports 目录 + dsc.env；由 backup.sh 执行，"
  "dsc-backup.timer 每日 02:30 触发，默认保留 14 天（BACKUP_KEEP_DAYS）。")
p("恢复步骤：")
code("# 1 恢复文件与配置\ntar -xzf dsc-files-<stamp>.tar.gz -C /opt/dsc\n"
     "# 2 恢复数据库（先建空库）\ncreatedb dsc && pg_restore -d dsc --no-owner dsc-db-<stamp>.dump\n"
     "# 3 启动并验收\nsystemctl restart dsc && curl -sf http://127.0.0.1:8080/healthz")
p("注意：DSC_MASTER_KEY 必须与备份时一致，否则数据源凭据不可解密；主密钥离线单独保管。")

h2("8　升级与回滚")
p("升级：deploy.sh 一键完成「传包 → 解压 releases/<版本> → current 符号链接切换 → 重启 → 探活」；"
  "迁移只增不改、启动自动幂等执行，前向兼容。")
p("回滚：探活 15s 失败自动切回上一 release 并重启（deploy.sh 内置）；手动回滚="
  "ln -sfn 旧 release 到 current 后重启。已执行的新增迁移对旧二进制兼容（只增表/列）。")

h2("9　验收清单")
table(["#", "检查项", "命令/操作", "预期"],
      [["1", "探活", "curl /healthz", "200 {ok:true}"],
       ["2", "控制台登录", "浏览器 /login", "登录成功进总览"],
       ["3", "深链刷新", "直接访问 /assets/findings", "200 渲染不 404"],
       ["4", "扫描链路", "建任务→轮询", "done，findings 入库"],
       ["5", "对外能力", "POST /open/v1/identify", "身份证 R002 4 级、零明文"],
       ["6", "限流", "25 连发 identify", "出现 429"],
       ["7", "报告", "生成并下载 xlsx", "四 sheet 齐备"],
       ["8", "审计", "审计页检索", "open.identify/key.create 留痕"],
       ["9", "备份", "bash backup.sh", "dump + tar 产出"],
       ["10", "回滚演练", "坏包 deploy.sh", "自动回滚且服务恢复"]])

h2("10　常见问题")
table(["现象", "原因", "处置"],
      [["bind: address already in use", "端口被占", "改 DSC_API_ADDR 或释放端口"],
       ["扫描 failed 0/0", "DSC_MASTER_KEY 与凭据加密时不一致", "对齐主密钥后重启"],
       ["缺少 DSC_DATABASE_URL", "env 未放置/未填写", "二进制同目录或工作目录放 dsc.env"],
       ["open API 401", "Key 已吊销或头错误", "X-API-Key 或 Bearer；重建 Key"],
       ["identify 429", "触发 60/min 限流", "调用方退避重试"]])

h1("下篇　自动化方案")

h2("1　自动化总览")
code("git tag v* ─→ CI（双架构 build.sh）─→ Release 制品\n"
     "                                  │\n"
     "        deploy.sh <host> <pkg> ←──┘  一键部署\n"
     "            │ 传包/解压/current切换/重启\n"
     "            ├─ /healthz 15s 探活 ─ 失败 → 自动回滚上一 release\n"
     "            └─ 成功 → 投产\n"
     "dsc-backup.timer  每日02:30  backup.sh（pg_dump+reports+env，保留14天）\n"
     "dsc-health.timer  每5分钟   healthcheck.sh（healthz+卡滞+磁盘）─ 异常 → webhook 告警")

h2("2　构建自动化")
p("build.sh [版本] [amd64|arm64] [linux|darwin]：Next 静态导出（NEXT_OUTPUT=export）→ 填充 embed 目录 → "
  "CGO_ENABLED=0 交叉编译单二进制 → 打包 tar（含 dsc.env.example / dsc.service / nginx conf）。")
p("CI 落地：deploy/auto/ci-github-actions.yml 复制为 .github/workflows/release.yml；"
  "打 tag 触发矩阵构建（amd64/arm64）并上传 Release。GitLab CI 按相同四步翻译（checkout/setup-go/setup-node/build.sh/upload）。")

h2("3　一键部署与自动回滚（deploy.sh）")
code("bash deploy/auto/deploy.sh <user@host> <dsc-*.tar.gz> [port]   # 远程\n"
     "bash deploy/auto/deploy.sh local <dsc-*.tar.gz> [port]         # 本机\n"
     "DSC_ROOT=/opt/dsc 覆盖安装根")
p("机制：scp/ssh（或 local 直执行）→ 解压 releases/<版本> → 记录旧 current → 切换符号链接 → "
  "重启（systemd 优先，否则 pidfile nohup）→ /healthz 探活 15 次×1s → 失败自动 ln 回旧 release 并重启、退出码 1。"
  "首装自动生成 dsc.env 模板并提示填写后重跑，避免密钥未填导致崩溃循环。")

h2("4　备份自动化（backup.sh + timer）")
p("pg_dump -Fc 平台库 + tar reports/dsc.env → BACKUP_DIR（默认 /var/backups/dsc），"
  "find -mtime +N 清理过期；dsc-backup.timer 每日 02:30（Persistent=true 补跑漏跑）。"
  "配置集中于 /opt/dsc/backup.env（DSC_ROOT/BACKUP_DIR/KEEP_DAYS/DSC_PORT/ALERT_WEBHOOK）。")

h2("5　健康检查与告警（healthcheck.sh + timer）")
p("三项检查：/healthz 可达性；scan_jobs running 且 30 分钟无心跳的卡滞计数（psql 存在时）；"
  "安装根分区磁盘水位 >90%。异常退出码 1 + stderr 告警文本；配置 ALERT_WEBHOOK 时 POST JSON 推送机器人。"
  "dsc-health.timer 每 5 分钟；journald 留痕（journalctl -u dsc-health）。")

h2("6　回滚与演练（drill.sh 实测）")
table(["步骤", "内容", "实测结果"],
      [["1", "本机部署 darwin 包", "部署成功，healthz 15s 内通过"],
       ["2", "健康检查", "通过"],
       ["3", "备份", "db dump + files tar 产出"],
       ["4", "坏包（exit 1 二进制）部署", "探活失败→自动回滚→current 恢复旧版→健康检查通过"],
       ["5", "清理演练进程", "完成"]])
p("建议每季度执行一次恢复演练：备份文件恢复到隔离实例并跑验收清单 1-5 项。")

h2("7　自动化套件落地清单")
table(["#", "动作", "命令"],
      [["1", "CI 落地", "cp deploy/auto/ci-github-actions.yml .github/workflows/release.yml"],
       ["2", "目标机装自动化套件", "sudo bash deploy/auto/install-auto.sh"],
       ["3", "填备份/告警配置", "vi /opt/dsc/backup.env（ALERT_WEBHOOK 等）"],
       ["4", "验证定时器", "systemctl list-timers | grep dsc"],
       ["5", "首次部署", "bash deploy/auto/deploy.sh <host> <pkg>"],
       ["6", "回滚演练", "bash deploy/local/drill.sh（本机）"]])

h2("附录　交付物清单")
table(["路径", "职责"],
      [["deploy/binary/build.sh", "一体化单包构建（双架构/双 OS）"],
       ["deploy/binary/dsc.env.example", "配置模板"],
       ["deploy/binary/systemd/dsc.service", "可选守护化单元"],
       ["deploy/binary/nginx-dsc.conf", "可选 TLS 反代"],
       ["deploy/binary/install.sh", "可选守护化安装"],
       ["deploy/auto/deploy.sh", "一键远程部署 + 探活 + 自动回滚"],
       ["deploy/auto/backup.sh", "备份（db+files+env）"],
       ["deploy/auto/healthcheck.sh", "健康检查 + webhook 告警"],
       ["deploy/auto/install-auto.sh", "自动化套件安装"],
       ["deploy/auto/systemd/*.timer/*.service", "备份/健康定时器"],
       ["deploy/auto/ci-github-actions.yml", "CI 流水线示例"],
       ["deploy/auto/backup.env.example", "自动化配置模板"],
       ["deploy/local/drill.sh", "部署/备份/健康/回滚演练"],
       ["server/cmd/dsc", "一体化入口（env 自动加载 + 进程内 worker + embed UI）"]])

doc.save(OUT)
print("saved:", OUT)