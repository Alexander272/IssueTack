-- +goose Up
-- +goose StatementBegin
ALTER TABLE site_locations
    ADD COLUMN IF NOT EXISTS is_archived boolean NOT NULL DEFAULT false;

-- Активные расположения остаются уникальными в пределах площадки, но архивное
-- не должно блокировать создание нового активного с тем же именем.
ALTER TABLE site_locations DROP CONSTRAINT IF EXISTS site_locations_site_id_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS site_locations_site_id_name_active_uidx
    ON site_locations (site_id, name)
    WHERE NOT is_archived;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS site_locations_site_id_name_active_uidx;
ALTER TABLE site_locations
    ADD CONSTRAINT site_locations_site_id_name_key UNIQUE (site_id, name);
ALTER TABLE site_locations DROP COLUMN IF EXISTS is_archived;
-- +goose StatementEnd
