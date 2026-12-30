-- The placeholders in the stored patterns and email templates become English.
-- The texts around them belong to the administrators and stay as they are.
-- Every statement can run again: it only changes the old placeholders.

UPDATE settings SET value = REPLACE(REPLACE(REPLACE(value, '{vorname}', '{firstname}'), '{nachname}', '{lastname}'), '{v}', '{initial}')
  WHERE name = 'ldap.login_pattern';

UPDATE settings SET value = REPLACE(REPLACE(REPLACE(value, '{eintritt}', '{start}'), '{vorgang}', '{case}'), '{vorgesetzte}', '{supervisor}')
  WHERE name IN ('mail.reminder', 'mail.status');
