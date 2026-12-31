-- Answers of the API, kept for a day, so that a repeated request with the same
-- Idempotency-Key creates nothing twice. The answer is encrypted.

CREATE TABLE IF NOT EXISTS idempotency_keys (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  name CHAR(64) NOT NULL UNIQUE,
  request CHAR(64) NOT NULL,
  status INT NOT NULL,
  answer MEDIUMTEXT NOT NULL,
  created_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_as_cs;
