ALTER TABLE request_logs
    ADD COLUMN first_content_ms INT NOT NULL DEFAULT 0,
    ADD COLUMN cache_status TEXT NOT NULL DEFAULT '',
    ADD COLUMN cancel_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN attempt_trace JSONB NOT NULL DEFAULT '[]'::jsonb;
