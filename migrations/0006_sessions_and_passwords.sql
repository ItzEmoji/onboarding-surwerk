-- One-time passwords, the end of sessions, and domain accounts that were
-- disabled in Active Directory. One ALTER TABLE per file, see 0004.

ALTER TABLE users
  ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT FALSE AFTER password_hash,
  ADD COLUMN session_epoch BIGINT NOT NULL DEFAULT 0 AFTER must_change_password,
  ADD COLUMN directory_disabled BOOLEAN NOT NULL DEFAULT FALSE AFTER active;
