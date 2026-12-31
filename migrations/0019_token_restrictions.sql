-- Where and when a token works. valid_from NULL is from its creation, expires_at
-- NULL is a token without an end, which administrators can allow. MySQL executes
-- an ALTER TABLE completely or not at all, so it stands alone in this file.

ALTER TABLE api_tokens
  ADD COLUMN restrictions JSON NULL,
  ADD COLUMN valid_from DATETIME(6) NULL,
  MODIFY COLUMN expires_at DATETIME(6) NULL;
