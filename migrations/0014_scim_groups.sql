-- Groups that an identity system manages through SCIM.

CREATE TABLE IF NOT EXISTS scim_groups (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(200) NOT NULL UNIQUE,
  external_id VARCHAR(200) NOT NULL,
  members JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  changed_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_as_cs;
