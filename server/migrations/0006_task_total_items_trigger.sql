-- 0005: total_items 改为由触发器维护。
--
-- 缺口 44：/tasks/{id}/stats 读 tasks.total_items、/tasks/{id} 用 COUNT(items) 聚合，
-- 两个口径。前者只在 submitOne 里加一，重新核查（新增一条当前版本）、删除（回退一条
-- 历史版本）都不动它，于是任务刚建、重核查、删除之后两处数字就对不上。
--
-- 选「弃用列、只留聚合」的代价是两条查询各多一次 COUNT；而 total_items 还有一个
-- 独立用途（导出/列表页的分母，见 02 §1.6），保留它并让它跟着 items 走更省事。
-- 触发器把这一列变成派生值：任何插入、删除、以及 attempt / deleted_at 的改动都会
-- 重算，所以重核查与删除回退自动正确，不需要在六七处业务代码里各加一行。
--
-- 口径与 store.currentItem 一致：attempt = 0 且 deleted_at IS NULL 才是「当前版本」。

CREATE OR REPLACE FUNCTION sync_task_total_items() RETURNS trigger AS $$
DECLARE
  affected bigint;
BEGIN
  -- 重新核查会把旧行推出当前版本段、删除回退会复制出一行，两边都要重算。
  IF TG_OP = 'DELETE' THEN
    affected := OLD.task_id;
  ELSE
    affected := NEW.task_id;
  END IF;

  UPDATE tasks t SET total_items = (
    SELECT COUNT(1) FROM items i
     WHERE i.task_id = affected AND i.attempt = 0 AND i.deleted_at IS NULL
  ) WHERE t.id = affected;

  IF TG_OP = 'UPDATE' AND OLD.task_id <> NEW.task_id THEN
    UPDATE tasks t SET total_items = (
      SELECT COUNT(1) FROM items i
       WHERE i.task_id = OLD.task_id AND i.attempt = 0 AND i.deleted_at IS NULL
    ) WHERE t.id = OLD.task_id;
  END IF;
  RETURN NULL;
END;
$$ LANGUAGE plpgsql;

-- 先删后建：改名或补跑时同名触发器已存在，直接 CREATE 会中断整个迁移。
DROP TRIGGER IF EXISTS trg_items_total_items ON items;
CREATE TRIGGER trg_items_total_items
  AFTER INSERT OR UPDATE OF attempt, deleted_at, task_id OR DELETE ON items
  FOR EACH ROW EXECUTE FUNCTION sync_task_total_items();

-- 回填既有数据，使上线瞬间两个口径就一致。
UPDATE tasks t SET total_items = (
  SELECT COUNT(1) FROM items i
   WHERE i.task_id = t.id AND i.attempt = 0 AND i.deleted_at IS NULL
);
