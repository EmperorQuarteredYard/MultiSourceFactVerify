-- 0002: admin role (ADR-039).
--
-- The admin console runs in the same process and reuses the normal JWT, so the
-- only addition is a role column. Existing users default to `user`.
ALTER TABLE users
  ADD COLUMN role VARCHAR(16) NOT NULL DEFAULT 'user' AFTER status;

CREATE INDEX idx_users_role ON users (role);
