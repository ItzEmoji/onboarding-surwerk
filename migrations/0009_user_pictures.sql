-- Where the profile picture comes from, and which version is the current one.

ALTER TABLE users
  ADD COLUMN picture_source VARCHAR(20) NOT NULL DEFAULT '' AFTER directory_disabled,
  ADD COLUMN picture VARCHAR(32) NOT NULL DEFAULT '' AFTER picture_source;
