-- The author of a comment, for the profile picture. The name stays as text.

ALTER TABLE comments
  ADD COLUMN author_id BIGINT NOT NULL DEFAULT 0 AFTER author;
