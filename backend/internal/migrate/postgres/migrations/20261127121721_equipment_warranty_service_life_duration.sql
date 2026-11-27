-- +goose Up
-- +goose StatementBegin
ALTER TABLE equipment
    ADD COLUMN IF NOT EXISTS warranty_duration_value INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS warranty_duration_unit TEXT NOT NULL DEFAULT 'years' CHECK (warranty_duration_unit IN ('years', 'months')),
    ADD COLUMN IF NOT EXISTS service_life_duration_value INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS service_life_duration_unit TEXT NOT NULL DEFAULT 'years' CHECK (service_life_duration_unit IN ('years', 'months'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE equipment
    DROP COLUMN IF EXISTS warranty_duration_value,
    DROP COLUMN IF EXISTS warranty_duration_unit,
    DROP COLUMN IF EXISTS service_life_duration_value,
    DROP COLUMN IF EXISTS service_life_duration_unit;
-- +goose StatementEnd
