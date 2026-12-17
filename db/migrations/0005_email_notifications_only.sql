-- Retire the removed notification transports without deleting their encrypted
-- configuration or delivery history. The application only lists, creates and
-- dispatches email channels after this migration.
UPDATE notification_channels
SET enabled = false
WHERE kind <> 'email';
