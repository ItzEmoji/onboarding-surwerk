-- Pausing a token, replacing its value with a transition, and the notice before
-- it ends. old_hash is the value before the last replacement; it works until
-- old_hash_until. One ALTER TABLE per file, see 0004.

ALTER TABLE api_tokens
  ADD COLUMN description VARCHAR(200) NOT NULL DEFAULT '',
  ADD COLUMN paused BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN old_hash CHAR(64) NULL UNIQUE,
  ADD COLUMN old_hash_until DATETIME(6) NULL,
  ADD COLUMN last_used_from VARCHAR(45) NOT NULL DEFAULT '',
  ADD COLUMN warned_at DATETIME(6) NULL;
