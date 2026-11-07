-- 0006: credit_ledger.type 收成四枚举（Q10 / gap 37）。
--
-- 02 §5.1 已经写明取值是 recharge / consume / grant / refund，但列本身一直是自由
-- VARCHAR(24)，写错一个字母也能落库，管理端按 type 聚合的金额就会漏掉那一行
-- （admin.go 的 billing 概览就是 `CASE WHEN type = 'grant'` 这类写法）。
--
-- 先用 DO 块清掉历史值再上约束：本机开发库与契约库都可能留着手写脚本塞进去的
-- 字符串，直接 ADD CONSTRAINT 会因为存量数据失败，而这属于数据修复而不是迁移失败。
DO $$
BEGIN
  -- 判据来自 ref_type：admin 通道的是赠送，其余正向入账按充值处理。
  UPDATE credit_ledger SET type = 'grant' WHERE type NOT IN ('recharge','consume','grant','refund') AND delta > 0 AND ref_type = 'admin';
  UPDATE credit_ledger SET type = 'recharge' WHERE type NOT IN ('recharge','consume','grant','refund') AND delta > 0;
  UPDATE credit_ledger SET type = 'consume' WHERE type NOT IN ('recharge','consume','grant','refund') AND delta < 0;
  UPDATE credit_ledger SET type = 'refund' WHERE type NOT IN ('recharge','consume','grant','refund') AND delta = 0;
END;
$$;

-- 先删后建：改名或补跑时约束已存在，直接 ADD 会中断整个迁移。
ALTER TABLE credit_ledger DROP CONSTRAINT IF EXISTS ck_credit_ledger_type;
ALTER TABLE credit_ledger
  ADD CONSTRAINT ck_credit_ledger_type
  CHECK (type IN ('recharge', 'consume', 'grant', 'refund'));
