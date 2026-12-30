-- The domain account of the person who uses this SSO account, 0 if not linked.

ALTER TABLE users
  ADD COLUMN linked_to BIGINT NOT NULL DEFAULT 0 AFTER account_key;
