-- Entries of the audit log about a token are also the history of that token.

ALTER TABLE audit_log
  ADD COLUMN token_id BIGINT NULL,
  ADD FOREIGN KEY (token_id) REFERENCES api_tokens (id);
