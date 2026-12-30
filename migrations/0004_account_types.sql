-- Accounts get a type and a key. The user name is no longer unique, because a
-- local account and a domain account may have the same one. MySQL executes one
-- ALTER TABLE completely or not at all, so it stands alone in this file.

ALTER TABLE users
  ADD COLUMN type VARCHAR(20) NOT NULL DEFAULT '' AFTER id,
  ADD COLUMN account_key VARCHAR(700) NULL AFTER type,
  ADD COLUMN department VARCHAR(200) NOT NULL DEFAULT '' AFTER email,
  ADD COLUMN mapped_roles JSON NOT NULL DEFAULT (JSON_ARRAY()) AFTER roles,
  ADD COLUMN auto_created BOOLEAN NOT NULL DEFAULT FALSE AFTER mapped_roles,
  ADD COLUMN last_login_at DATETIME(6) NULL AFTER auto_created,
  ADD UNIQUE KEY account_key (account_key),
  DROP INDEX username,
  ADD INDEX username (username);
