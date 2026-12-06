BEGIN;

DROP TABLE IF EXISTS ticket_events;
DROP TABLE IF EXISTS ticket_messages;
DROP TABLE IF EXISTS tickets;

DROP TYPE IF EXISTS ticket_event_type;
DROP TYPE IF EXISTS ticket_author_type;
DROP TYPE IF EXISTS ticket_status;
DROP TYPE IF EXISTS ticket_type;

COMMIT;
