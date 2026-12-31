-- Comments can also belong to a whole case, and people can change their own ones.

ALTER TABLE comments
  MODIFY ticket_id BIGINT NULL,
  ADD COLUMN case_id BIGINT NULL AFTER ticket_id,
  ADD COLUMN edited_at DATETIME(6) NULL AFTER created_at,
  ADD CONSTRAINT comments_case FOREIGN KEY (case_id) REFERENCES cases (id);
