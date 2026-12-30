-- Statuses, roles and kinds become codes that do not depend on a language.
-- The audit log, the audit records and comments stay exactly as they were written.
-- Every statement can run again: it only changes values it knows.

UPDATE users SET roles = CAST(
  REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(CAST(roles AS CHAR),
    '"HR"', '"hr"'), '"Fachabteilung"', '"department"'), '"IT"', '"it"'), '"Hausdienst"', '"facility"'),
    '"Finanzen"', '"finance"'), '"Entwicklung"', '"development"'), '"Administrator"', '"administrator"') AS JSON);

UPDATE tickets SET
  role = CASE role
    WHEN 'HR' THEN 'hr' WHEN 'Fachabteilung' THEN 'department' WHEN 'IT' THEN 'it' WHEN 'Hausdienst' THEN 'facility'
    WHEN 'Finanzen' THEN 'finance' WHEN 'Entwicklung' THEN 'development' WHEN 'Einführungsperson' THEN 'onboarding_buddy'
    ELSE role END,
  status = CASE status
    WHEN 'Offen' THEN 'open' WHEN 'In Bearbeitung' THEN 'in_progress' WHEN 'Erledigt' THEN 'done'
    WHEN 'Fehlgeschlagen' THEN 'failed' WHEN 'Abgebrochen' THEN 'cancelled' ELSE status END,
  title = CASE element
    WHEN 'T_Stamm' THEN 'Enter master data once'
    WHEN 'T_Rolle' THEN 'Choose role profile (rights, software, access)'
    WHEN 'T_Einf' THEN 'Choose onboarding buddy'
    WHEN 'T_NDA' THEN 'Have the non-disclosure agreement signed'
    WHEN 'T_HV' THEN 'Carry out and confirm high-voltage safety training'
    WHEN 'T_AD' THEN 'Create AD account and mailbox'
    WHEN 'T_Rechte' THEN 'Grant rights according to role profile'
    WHEN 'T_Badge' THEN 'Program badge (location, floors, workshop, charging station)'
    WHEN 'T_Kaffee' THEN 'Activate coffee credit and assign workplace'
    WHEN 'T_Budget' THEN 'Approve budget digitally'
    WHEN 'I_Lieferung' THEN 'Delivery arrived'
    WHEN 'T_Aufsetzen' THEN 'Set up laptop and mobile phone'
    WHEN 'T_KST' THEN 'Assign cost centre'
    WHEN 'I_IBAN' THEN 'IBAN received'
    WHEN 'T_Konten' THEN 'Open salary and expense account in the ERP'
    WHEN 'T_Personal' THEN 'Personalise devices and prepare them for handover'
    WHEN 'T_Begr' THEN 'Welcome and introduction by the onboarding buddy'
    WHEN 'T2_Datum' THEN 'Enter exit date and last working day'
    WHEN 'T2_Fin' THEN 'Prepare final settlement, close expense account'
    WHEN 'T2_Ablauf' THEN 'Set badge expiry date to the last working day'
    WHEN 'T2_Einzug' THEN 'Collect badge, release coffee credit and workplace'
    WHEN 'T2_Sperren' THEN 'Lock account and mailbox, remove all rights'
    WHEN 'T2_Geraete' THEN 'Take back laptop and mobile phone'
    ELSE title END;

UPDATE devices SET
  kind = CASE kind WHEN 'Laptop' THEN 'laptop' WHEN 'Mobiltelefon' THEN 'phone' ELSE kind END,
  status = CASE status
    WHEN 'An Lager' THEN 'in_stock' WHEN 'Reserviert' THEN 'reserved' WHEN 'Ausgegeben' THEN 'issued'
    WHEN 'Ausgemustert' THEN 'retired' ELSE status END;

UPDATE outbox_messages SET status = CASE status
  WHEN 'Gespeichert' THEN 'stored' WHEN 'Wartet' THEN 'queued' WHEN 'Gesendet' THEN 'sent'
  WHEN 'Fehlgeschlagen' THEN 'failed' ELSE status END;

UPDATE settings SET value =
  REGEXP_REPLACE(REGEXP_REPLACE(REGEXP_REPLACE(REGEXP_REPLACE(REGEXP_REPLACE(REGEXP_REPLACE(REGEXP_REPLACE(value,
    '=[ \t]*HR[ \t]*$', '=hr', 1, 0, 'cm'), '=[ \t]*Fachabteilung[ \t]*$', '=department', 1, 0, 'cm'),
    '=[ \t]*IT[ \t]*$', '=it', 1, 0, 'cm'), '=[ \t]*Hausdienst[ \t]*$', '=facility', 1, 0, 'cm'),
    '=[ \t]*Finanzen[ \t]*$', '=finance', 1, 0, 'cm'), '=[ \t]*Entwicklung[ \t]*$', '=development', 1, 0, 'cm'),
    '=[ \t]*Administrator[ \t]*$', '=administrator', 1, 0, 'cm')
  WHERE name = 'auth.group_roles';
