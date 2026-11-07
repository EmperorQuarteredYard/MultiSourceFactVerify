-- 0005: 条目记住提交它的 key。
--
-- 02 §4 把 consume_records.api_key_id 定义为「按 key 的消费明细」，但 orchestrator 拿不到
-- key：条目由 WS claim.submit（key 认证）或 REST、xlsx 创建，记账发生在 worker 进程里，
-- 中间没有携带 key 的通道，于是该列恒为 NULL（缺口 42）。
--
-- 放在 items 而不是塞进 job payload：claim / retry / recheck / resume 四条入队路径都要
-- 带 key，而它们都从条目行出发。REST 用户站请求（Bearer）没有 key，保持 NULL。
--
-- 不建外键（0001 约定只写索引）；key 被物理删除后这列保留历史值，与 consume_records 一致。
-- IF NOT EXISTS 让文件可重跑：改名或补跑时不会因列已存在而中断。
ALTER TABLE items
  ADD COLUMN IF NOT EXISTS api_key_id bigint NULL;

CREATE INDEX IF NOT EXISTS idx_items_api_key ON items (api_key_id);
