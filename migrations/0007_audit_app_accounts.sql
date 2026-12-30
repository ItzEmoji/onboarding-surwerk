-- The audit record of an offboarding also says what happened to the accounts
-- of the person in this application.

ALTER TABLE audit_records
  ADD COLUMN app_accounts JSON NOT NULL DEFAULT (JSON_ARRAY()) AFTER simulated;
