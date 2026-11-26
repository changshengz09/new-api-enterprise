---
name: enterprise-bills-rounding-writeoff
overview: 修复企业账单「不足一分尾差永久滞留」问题：确定「账单金额（基准币分）为应收唯一权威、尾差抹零」口径，出账/回款/作废统一按账单金额折算的额度核销，使 billed_unpaid 在账单付清后精确归零，并在账单详情与导出中显式展示尾差。不改表结构、不做历史数据修复。
todos:
  - id: issue-void-writeoff
    content: 改造 model/billing_statement.go 出账与作废：按 billableQuota 记应收、预收上限、零元置 paid、作废按应收冲减
    status: completed
  - id: payment-settlement
    content: 重写 RegisterOfflinePayment 核销：剩余应收额度封顶、结清时吸收换算尾差，新增 SUM(quota_amount) 查询
    status: completed
    dependencies:
      - issue-void-writeoff
  - id: draft-allocation
    content: 草稿明细金额最大余数法对齐总额，并新增 billable_quota/rounding_quota 派生字段与回填 helper
    status: completed
  - id: api-frontend-display
    content: 列表/详情/自助回填派生字段；详情页与 xlsx 增加尾差抹零行；补 types、lib 格式化与七语言 key
    status: completed
    dependencies:
      - draft-allocation
  - id: rounding-tests
    content: 用 [subagent:code-explorer] 核对全部调用点后新增 model/billing_statement_rounding_test.go 的 SQLite 与 MySQL 矩阵用例
    status: completed
    dependencies:
      - payment-settlement
      - draft-allocation
  - id: docs-update
    content: 更新 docs/enterprise-postpaid-billing.md 的金额口径、回款公式与实施记录
    status: completed
    dependencies:
      - issue-void-writeoff
      - payment-settlement
  - id: verify-review
    content: 用 [skill:code-reviewer] 审查资金链路，再用 [skill:fix] 跑 gofmt、构建、oxlint/oxfmt 与类型检查
    status: completed
    dependencies:
      - api-frontend-display
      - rounding-tests
---

## 用户需求

`/enterprise-bills` 生成账单草稿时，若企业某账期用量为 ¥0.3335，账单金额被取整为 ¥0.33，剩余 ¥0.0035 永久滞留、无法处理。

## 问题本质

账单金额以「基准币分」记账，而授信账面以 quota 记账。出账时 `billed_unpaid += total_quota`（原始用量额度），回款时却按「分→quota」换算核销，两个精度不一致，导致账单付清后仍残留一小笔应收额度：可用额度永久少算、使用率偏高、企业关闭后主账号删除与计费模式切换被 `billed_unpaid != 0` 阻塞。且该尾差不参与任何核对恒等式，属于「无声」差额。

## 处理口径（已确认）

- 尾差按「抹零」处理：账单金额仍为两位小数，是应收的唯一权威；出账、回款、作废全部以「账单金额折算的额度」核销，账单付清后应收额度精确归零。
- 账单详情与 xlsx 导出显式展示尾差（正数为让利、负数为进位），可解释、可核对。
- 不修改表结构、不加迁移、不做历史数据修复；历史残留由使用者手工清理或重建库。

## 核心功能

- 草稿：账单金额与应收额度一一对应，按模型明细金额合计恒等于账单金额。
- 出账：桶按原始用量搬迁（核对恒等式保持不变），应收额度按账单金额折算。
- 回款：以该账单剩余应收额度封顶核销，最后一笔结清时吸收分与 quota 的换算尾差。
- 作废：完整逆转出账，恢复正常额度，应收额度归零。
- 零元账单：用量不足半分被抹平后直接视为已结清，不产生永远收不到的应收单。

## 技术栈

沿用现有 Go 1.26 + Gin + GORM v2 + `shopspring/decimal` 后端与 React 19 + TypeScript + Tailwind 前端，不引入新依赖。

## 实现策略

把「账单金额（基准币分）」确立为应收唯一权威，把原始用量额度（`total_quota`）降级为「桶搬迁与核对口径」，两者通过确定性换算函数桥接。核心只有一个派生量与一条核销规则，所有入口复用同一套换算，避免在多处重复取整。

## 关键规则

以 `billableQuota`（应收额度）为唯一中间量：

```
billableQuota = QuotaPerUnit > 0 ? EnterpriseCentsToQuota(TotalAmountCents, QuotaPerUnit) : TotalQuota
roundingQuota = TotalQuota - billableQuota   // >0 抹零让利；<0 进位多收
```

- **出账**：0 号桶仍 `credit_used -= TotalQuota`；`billed_unpaid += billableQuota`；预收抵扣上限由 `TotalQuota` 改为 `billableQuota`，保留 `prepaidCents > TotalAmountCents` 的 clamp；`TotalAmountCents <= 0` 时直接置 `paid`。
- **回款**：`alreadyApplied = SUM(offline_payments.quota_amount WHERE statement_id = ?)`（预收抵扣行已含其中，不得再叠加 `prepaid_applied_quota`）；`remainingQuota = max(billableQuota - alreadyApplied, 0)`；普通回款 `appliedQuota = min(EnterpriseCentsToQuota(appliedCents), remainingQuota)`；本次回款后账单结清时，`appliedQuota = remainingQuota`，由最后一笔吸收换算尾差；超额部分仍按分换算后转入 `prepaid_credit`。
- **作废**：桶 `credit_used += TotalQuota`（不变）；`billed_unpaid` 冲减 `billableQuota - PrepaidAppliedQuota`。
- **恒等式不变**：`CheckEnterpriseCreditIdentity`、`SumIssuedStatementQuota`、`SumVoidedStatementQuota` 继续按 `total_quota` 计算；`billed_unpaid` 语义收敛为「应收额度合计」，需在文档中说明它不再等于 Σ`total_quota`。
- **明细合计对齐**：草稿生成时按精确 decimal 算出每模型金额，用最大余数法（余数降序、同余数按 quota 降序、再按模型名升序，保证确定性）分配尾差到明细行，使 `Σ items.amount_cents == total_amount_cents`；`base_amount_cents` 保持逐行取整的参考值不变。
- **尾差可观测**：`BillingStatement` 增加 `gorm:"-"` 派生字段 `billable_quota`、`rounding_quota`，在列表、详情、自助三条出口统一回填（沿用 `AttachBillingStatementEnterprises` 的批处理范式），不落库、不改迁移；导出概览与详情页各增加一行。

## 正确性与边界

- 所有金额换算继续走 `model.EnterpriseQuotaToCents` / `EnterpriseCentsToQuota`（decimal，不中途转 float）；账单已快照 `quota_per_unit`，事后复算结果稳定。
- `quota_per_unit <= 0` 或非法时 fail-closed 回退 `TotalQuota`，避免异常配置把应收静默清零。
- `quota_per_unit` 不能被 100 整除（如 3）时，「分→quota」逐笔换算必然有尾差，靠最后一笔结清兜底，不依赖逐笔精确可逆。
- 作废仍只允许未收现金回款的账单（现有约束），零元账单出账即 `paid`，与「预收全额抵扣即 paid」的既有行为一致。
- 桶级恒等式、日汇总、告警、可用额度公式（`credit_limit + prepaid_credit - used - billed_unpaid`）均不改动。

## 性能

新增的每笔回款一次 `SUM(quota_amount)` 受 `statement_id` 索引支持，复杂度为单账单回款笔数（个位数），事务内一次轻量聚合；列表接口仅在内存中做一次 decimal 换算，无额外查询与 N+1。

## 目录结构

```
model/billing_statement.go                          [MODIFY] 新增 billableQuota 派生与回填 helper；改 IssueBillingStatement（应收额度入账、预收上限、零元置 paid）、RegisterOfflinePayment（剩余应收额度封顶 + 结清兜底）、VoidBillingStatement（按 billableQuota 冲减）；新增 SUM(quota_amount) 查询
service/enterprise_statement.go                     [MODIFY] 草稿按最大余数法分配明细金额，使明细合计等于账单金额；详情出口回填派生字段
service/enterprise_export.go                        [MODIFY] 概览增加「尾差抹零」行，新增四位小数格式化（仅用于尾差行）
controller/enterprise_bill.go                       [MODIFY] 列表与自助列表出口回填派生字段，复用既有 Attach 调用点
web/src/features/enterprise-bills/types.ts          [MODIFY] BillingStatement 增加可选的 billable_quota / rounding_quota
web/src/features/enterprise-bills/lib.ts            [MODIFY] 新增尾差金额格式化（四位小数，正负号区分让利/进位）
web/src/features/enterprise-bills/components/bill-detail-view.tsx [MODIFY] 指标区增加「尾差抹零」一项，仅非零时展示；管理端与自助端共用
web/src/i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json [MODIFY] 新增英文原文 key 及六种译文
model/billing_statement_rounding_test.go            [NEW] SQLite + MySQL 矩阵用例：抹零闭环、分批回款、预收抵扣、作废逆转、非整除 quota_per_unit、零元账单、核对恒等式
docs/enterprise-postpaid-billing.md                 [MODIFY] §3.6/§6.2/§7 更新金额口径与回款公式，§12 记录本次口径变更与验证结果
```

### SubAgent

- **code-explorer**
- Purpose: 在实现前核对账单金额链路的全部调用点（列表/详情/自助/导出/测试范式），确认无遗漏的 `billed_unpaid` 读写位置
- Expected outcome: 输出精确的文件与行号清单，确保改动只覆盖账单核销闭环，不误伤日汇总与恒等式

### Skill

- **code-reviewer**
- Purpose: 审查资金链路改动（precision/rounding、事务内锁序、幂等与回滚一致性）
- Expected outcome: 给出可执行的问题清单，重点验证「账单付清后 billed_unpaid 必为 0」与「作废完整逆转」
- **fix**
- Purpose: 统一 `gofmt`、前端 `oxlint`/`oxfmt` 与类型检查的收尾修正
- Expected outcome: 后端与前端校验全部通过，无格式与 lint 遗留