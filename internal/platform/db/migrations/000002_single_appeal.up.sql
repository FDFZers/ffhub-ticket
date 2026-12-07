BEGIN;

CREATE UNIQUE INDEX uq_tickets_single_appeal
    ON tickets (creator_user_id)
    WHERE type = 'appeal';

COMMIT;
