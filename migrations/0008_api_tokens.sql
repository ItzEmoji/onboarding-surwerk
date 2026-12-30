-- Tokens for the REST API. Only the SHA-256 hash is stored, never the token.

CREATE TABLE IF NOT EXISTS api_tokens (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  kind VARCHAR(20) NOT NULL,
  name VARCHAR(60) NOT NULL,
  owner_id BIGINT NOT NULL,
  hash CHAR(64) NOT NULL UNIQUE,
  permissions JSON NOT NULL,
  allowed_from JSON NOT NULL,
  hr_confirmation BOOLEAN NOT NULL,
  created_at DATETIME(6) NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  last_used_at DATETIME(6) NULL,
  revoked BOOLEAN NOT NULL,
  FOREIGN KEY (owner_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_as_cs;
