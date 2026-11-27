-- +goose Up
CREATE TABLE IF NOT EXISTS equipment_reminder_last_sent (
  equipment_id UUID NOT NULL,
  event        TEXT NOT NULL,
  sent_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (equipment_id, event)
);

CREATE INDEX IF NOT EXISTS idx_equipment_reminder_last_sent_sent_at ON equipment_reminder_last_sent (sent_at);

-- +goose Down
DROP INDEX IF EXISTS idx_equipment_reminder_last_sent_sent_at;
DROP TABLE IF EXISTS equipment_reminder_last_sent;
