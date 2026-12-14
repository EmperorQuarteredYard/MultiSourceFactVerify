-- 0002_users_deleted_at.sql — 账号注销（D34）
-- 只增不改：users 增加 deleted_at；status 置为 deleted，鉴权按非 active 拒绝。
ALTER TABLE users ADD COLUMN deleted_at timestamptz;
CREATE INDEX idx_users_deleted_at ON users (deleted_at) WHERE deleted_at IS NOT NULL;
