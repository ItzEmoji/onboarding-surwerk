-- Accounts with a password become local accounts. Everybody else logged in
-- through Active Directory. The objectGUID is not known here, so these accounts
-- wait for the next login under their name. IDs stay, and with them the owners
-- of tickets, comments and history. The statement can run again.

UPDATE users SET
  type = IF(password_hash <> '', 'local', 'domain'),
  account_key = IF(password_hash <> '', CONCAT('local:', id), CONCAT('domain:name=', LOWER(username)))
  WHERE account_key IS NULL;
