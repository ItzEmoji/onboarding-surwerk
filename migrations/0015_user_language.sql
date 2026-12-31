-- The language that a person has chosen in the profile. Empty: the language of
-- the browser, then the one of the installation.

ALTER TABLE users
  ADD COLUMN language VARCHAR(35) NOT NULL DEFAULT '' AFTER department;
