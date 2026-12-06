BEGIN;

-- =============================================
-- 工单系统枚举
-- =============================================
CREATE TYPE ticket_type AS ENUM (
    'oauth_app_creation', 'feedback', 'feature_request',
    'report_user', 'report_file', 'report_content', 'report_comment',
    'appeal', 'other'
);
CREATE TYPE ticket_status AS ENUM ('open', 'closed');
CREATE TYPE ticket_author_type AS ENUM ('user', 'admin', 'system');
CREATE TYPE ticket_event_type AS ENUM ('opened', 'closed', 'reopened', 'locked', 'unlocked');

-- =============================================
-- 工单 tickets
-- 用户主数据在 student-id；这里只存 ID。
-- 具体表单信息由前端生成到首条消息的 Markdown 中。
-- =============================================
CREATE TABLE tickets
(
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    type              ticket_type   NOT NULL,
    status            ticket_status NOT NULL DEFAULT 'open',
    locked            BOOLEAN       NOT NULL DEFAULT FALSE,

    creator_user_id   BIGINT        NOT NULL,

    title             VARCHAR(200)  NOT NULL,

    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    last_activity_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),

    closed_at         TIMESTAMPTZ,
    closed_by_user_id BIGINT,

    locked_at         TIMESTAMPTZ,
    locked_by_user_id BIGINT,

    CONSTRAINT chk_tickets_title CHECK (length(btrim(title)) > 0),
    CONSTRAINT chk_tickets_closed CHECK (
        (status = 'open' AND closed_at IS NULL AND closed_by_user_id IS NULL)
        OR (status = 'closed' AND closed_at IS NOT NULL)
    ),
    CONSTRAINT chk_tickets_locked CHECK (
        (locked AND locked_at IS NOT NULL)
        OR (NOT locked AND locked_at IS NULL AND locked_by_user_id IS NULL)
    )
);

CREATE INDEX idx_tickets_creator_activity
    ON tickets (creator_user_id, last_activity_at DESC, id DESC);
CREATE INDEX idx_tickets_status_activity
    ON tickets (status, last_activity_at DESC, id DESC);
CREATE INDEX idx_tickets_type_activity
    ON tickets (type, last_activity_at DESC, id DESC);
CREATE INDEX idx_tickets_activity
    ON tickets (last_activity_at DESC, id DESC);

-- =============================================
-- 工单消息 ticket_messages
-- =============================================
CREATE TABLE ticket_messages
(
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticket_id      BIGINT             NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    author_user_id BIGINT             NOT NULL,
    author_type    ticket_author_type NOT NULL,
    body           TEXT               NOT NULL,
    created_at     TIMESTAMPTZ        NOT NULL DEFAULT now(),

    CONSTRAINT chk_ticket_messages_body CHECK (length(btrim(body)) > 0)
);

CREATE INDEX idx_ticket_messages_ticket
    ON ticket_messages (ticket_id, id);

-- =============================================
-- 工单事件 ticket_events
-- =============================================
CREATE TABLE ticket_events
(
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticket_id     BIGINT            NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    event_type    ticket_event_type NOT NULL,
    actor_user_id BIGINT            NOT NULL,
    created_at    TIMESTAMPTZ       NOT NULL DEFAULT now()
);

CREATE INDEX idx_ticket_events_ticket
    ON ticket_events (ticket_id, id);

COMMIT;
