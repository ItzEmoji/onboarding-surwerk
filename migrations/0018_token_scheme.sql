-- Says which names the permissions of a token have. 0 are those of version 0.5 and
-- earlier; the program converts them at its next start (accounts.ConvertTokens).

ALTER TABLE api_tokens ADD COLUMN scheme INT NOT NULL DEFAULT 0;
