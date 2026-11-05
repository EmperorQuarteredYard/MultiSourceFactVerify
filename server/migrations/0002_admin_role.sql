-- 0002: admin role (ADR-039)。
--
-- 管理端与用户端同进程、复用同一套 JWT，所以只多一个 role 列；既有用户默认 user。
ALTER TABLE users
  ADD COLUMN role varchar(16) NOT NULL DEFAULT 'user';

CREATE INDEX idx_users_role ON users (role);
