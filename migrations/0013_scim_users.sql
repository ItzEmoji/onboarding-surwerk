-- What SCIM knows about an SSO account, and the roles from its SCIM groups.

ALTER TABLE users
  ADD COLUMN group_roles JSON NOT NULL DEFAULT (JSON_ARRAY()) AFTER mapped_roles,
  ADD COLUMN scim JSON NOT NULL DEFAULT (JSON_OBJECT()) AFTER group_roles;
