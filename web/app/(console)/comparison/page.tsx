"use client";

import { Scale, Info } from "lucide-react";
import { Badge, Card } from "@/components/ui";

// 对比矩阵：对方信息只取安华金和官网（dbsec.cn）与公开资料可查证的产品定位/功能描述；
// 无法独立核实的能力口径一律标注「厂商宣称」，不做贬低或夸大。
type Cell = { text: string; claim?: boolean };

interface Row {
  dim: string;
  theirs: Cell;
  ours: Cell;
  verdict: "theirs" | "ours" | "even" | "diff";
  verdictText: string;
}

const ROWS: Row[] = [
  {
    dim: "产品定位",
    theirs: { text: "DICS 数据分类分级系统 + DBCarding 数据库资产梳理系统，两条商业产品线，配套其脱敏/防火墙/审计产品形成套件（官网产品线可查证）" },
    ours: { text: "单一平台覆盖资产底账 + 分类分级 + 报告，只读旁路；不做脱敏/审计/阻断，边界清晰" },
    verdict: "diff",
    verdictText: "定位不同：对方套件化，我方聚焦一期范围",
  },
  {
    dim: "资产发现",
    theirs: { text: "自动发现数据库资产、梳理分布与账号权限（官网产品页描述；权限梳理深度未公开验证）", claim: true },
    ours: { text: "实例→库→表→字段四级底账快照，含表/字段注释（直连通道补齐 Archery 通道被裁剪的元数据），gaps 如实记录未覆盖项" },
    verdict: "even",
    verdictText: "核心能力对等；对方权限梳理更广（未独立验证）",
  },
  {
    dim: "分级口径",
    theirs: { text: "支持国标与行业模板（金融 JR/T 0197 等）；公开资料未见对 GB/T 43697-2024 附录 H 一般数据四级 + H.4 下限的逐条实现说明", claim: true },
    ours: { text: "GB/T 43697-2024：附录 B 16 类分类 + 附录 H 一般数据 1-4 级，H.4 下限取全部适用条款最大值并逐条记录条款原文；JR/T 0197 仅给建议值映射；重要/核心数据留空待人工（附录 G）" },
    verdict: "ours",
    verdictText: "我方按 2024 新国标逐条款落地，口径可溯源",
  },
  {
    dim: "识别技术",
    theirs: { text: "机器学习 / NLP 智能识别、内置行业识别模板（官网宣传口径）", claim: true },
    ours: { text: "22 条可解释规则：名称/注释 + 类型容量下限 + 内容正则/校验位（Luhn、ISO 7064 MOD 11-2、泰国证号 mod 11）三信号评分；无 ML/NLP" },
    verdict: "theirs",
    verdictText: "对方技术广度领先（宣称口径）；我方每条判定可复现",
  },
  {
    dim: "证据可复现性",
    theirs: { text: "公开资料未披露判定证据的记录粒度", claim: true },
    ours: { text: "每条结果落盘：命中率、校验位通过率、置信度、备选规则、条款原文依据、≤2 条脱敏片段（口令/生物识别零片段）；采样原始值不出 worker 内存" },
    verdict: "ours",
    verdictText: "我方证据链完整、数据最小化纪律明确",
  },
  {
    dim: "人工复核",
    theirs: { text: "支持人工复核与结果修正（官网功能描述）", claim: true },
    ours: { text: "待复核队列 + 确认/驳回/改级（限一般数据 1-4 级），复核记录与审计日志双留痕；纯内容强命中自动降档待复核" },
    verdict: "even",
    verdictText: "能力对等",
  },
  {
    dim: "数据源覆盖",
    theirs: { text: "覆盖主流商业库与国产库（达梦、人大金仓、GaussDB 等），信创环境适配与相关资质（官网宣传口径）", claim: true },
    ours: { text: "MySQL/MariaDB + PostgreSQL 直连 + Archery API 三通道；国产库直连为二期路线图" },
    verdict: "theirs",
    verdictText: "对方数据库广度与信创资质领先，如实承认",
  },
  {
    dim: "非结构化数据",
    theirs: { text: "宣传覆盖文件/非结构化数据识别（厂商宣称）", claim: true },
    ours: { text: "一期仅结构化数据库；非结构化明确不在范围内" },
    verdict: "theirs",
    verdictText: "对方范围更广（宣称口径）",
  },
  {
    dim: "部署架构",
    theirs: { text: "商业 appliance/软件交付，具体扩展模型未公开", claim: true },
    ours: { text: "API 无状态 + PostgreSQL SKIP LOCKED 任务队列，worker 加副本即水平扩展，lease 超时自动重派；docker-compose 一键起" },
    verdict: "ours",
    verdictText: "我方架构开放、扩展方式透明可验证",
  },
  {
    dim: "接入权限模型",
    theirs: { text: "只读账号接入即可扫描（同类产品通行做法，未见其权限需求文档）", claim: true },
    ours: { text: "只读账号（SELECT + 元数据可见性）即可；凭据 AES-256-GCM 加密落库；平台对目标库零写入；Archery 通道复用其认证/权限/限速" },
    verdict: "even",
    verdictText: "均为旁路只读，我方凭据处理公开可审计",
  },
  {
    dim: "报告与交付",
    theirs: { text: "分类分级报告、行业合规模板（官网功能描述）", claim: true },
    ours: { text: "xlsx 四 sheet：汇总（16 类覆盖统计 + 口径声明）、字段明细 25 列、规则库、未覆盖与错误；生成/下载均写审计" },
    verdict: "even",
    verdictText: "能力对等；我方报告含未覆盖项如实披露",
  },
  {
    dim: "开放性与成本",
    theirs: { text: "闭源商业授权，按实例/节点计费（商业产品通行模式，具体报价不公开）" },
    ours: { text: "自有代码、规则/评分/分级逻辑全部可审查可修改；无授权费用，运维成本自担" },
    verdict: "ours",
    verdictText: "我方可控性与总拥有成本占优；对方有商业支持与成熟度",
  },
];

const VERDICT_TONE: Record<Row["verdict"], "green" | "blue" | "slate" | "amber"> = {
  ours: "green",
  theirs: "amber",
  even: "blue",
  diff: "slate",
};

export default function ComparisonPage() {
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-slate-900 flex items-center gap-2">
          <Scale size={18} className="text-brand-600" /> 市场能力对比
        </h1>
        <p className="text-xs text-slate-400 mt-0.5">
          本平台 vs 安华金和 DICS（数据分类分级）/ DBCarding（数据库资产梳理）· 只用公开可查证事实
        </p>
      </div>

      <Card>
        <div className="flex gap-2 text-xs text-slate-500 leading-5">
          <Info size={14} className="mt-0.5 shrink-0 text-brand-500" />
          <div>
            对比纪律：对方信息取自安华金和官网（dbsec.cn）产品页与公开资料；无法独立核实的能力口径标注
            <Badge tone="amber" className="mx-1">厂商宣称</Badge>
            ，不作为事实断言。我方能力均以本仓库代码与测试可验证。结论不夸大、不贬低。
          </div>
        </div>
      </Card>

      <Card>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[960px]">
            <thead>
              <tr className="border-b border-slate-100">
                <th className="th w-28">维度</th>
                <th className="th">安华金和 DICS / DBCarding</th>
                <th className="th">本平台</th>
                <th className="th w-56">如实结论</th>
              </tr>
            </thead>
            <tbody>
              {ROWS.map((r) => (
                <tr key={r.dim} className="border-b border-slate-50 align-top">
                  <td className="td font-medium text-slate-700">{r.dim}</td>
                  <td className="td text-xs leading-5 text-slate-600">
                    {r.theirs.text}
                    {r.theirs.claim && <Badge tone="amber" className="ml-1.5">厂商宣称</Badge>}
                  </td>
                  <td className="td text-xs leading-5 text-slate-600">{r.ours.text}</td>
                  <td className="td">
                    <Badge tone={VERDICT_TONE[r.verdict]}>{r.verdictText}</Badge>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <div className="grid md:grid-cols-2 gap-4">
        <Card title="我方明确差距（如实标注）">
          <ul className="text-xs text-slate-600 space-y-2 leading-5">
            <li>· 无 ML/NLP 智能识别，依赖规则覆盖度；语义隐蔽字段（无命名特征、无注释、内容无固定格式）可能漏判</li>
            <li>· 不支持非结构化数据（文件/对象存储/大数据组件）</li>
            <li>· 国产数据库（达梦/金仓/GaussDB 等）直连未实现，信创资质无</li>
            <li>· 无商业支持体系、无行业实施案例积累，成熟度需生产验证</li>
            <li>· 一期不含脱敏、审计对接、漂移告警、自定义规则编辑器</li>
          </ul>
        </Card>
        <Card title="我方差异化价值（代码可验证）">
          <ul className="text-xs text-slate-600 space-y-2 leading-5">
            <li>· GB/T 43697-2024 新国标逐条款落地：H.4 下限取最大值、条款原文随每条结果落盘</li>
            <li>· 判定全链路可复现：三信号证据 + 校验位通过率 + 备选规则，复核有据可依</li>
            <li>· 数据最小化纪律：采样值不出 worker 内存，口令/生物识别零片段</li>
            <li>· 开放架构：SKIP LOCKED 分布式 worker、无 Redis/Kafka 依赖、加副本即扩容</li>
            <li>· 未覆盖项如实披露（gaps + 报告第四 sheet），不做「全覆盖」虚假承诺</li>
            <li>· 零授权成本，规则与口径完全自主可控</li>
          </ul>
        </Card>
      </div>

      <Card title="选型建议（基于事实）">
        <p className="text-xs text-slate-600 leading-6">
          若需求是信创环境、国产库全覆盖、非结构化数据与商业兜底，安华金和等成熟商业产品更合适（其宣称能力需 POC 验证）。
          若需求是 MySQL/PostgreSQL 为主的结构化资产、按 2024 新国标出具可溯源的分类分级报告、且团队具备 Go/Next 运维能力，
          本平台以零授权成本提供可审查、可复现的等价核心能力；两者也可并存——用本平台做日常自查，商业产品做合规兜底。
        </p>
      </Card>
    </div>
  );
}