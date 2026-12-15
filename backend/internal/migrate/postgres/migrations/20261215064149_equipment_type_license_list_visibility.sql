-- +goose Up
-- +goose StatementBegin
-- Дефолт false: лицензия ставится на единицы лишь немногих типов (компьютеры,
-- серверы), поэтому в лицензионные списки тип попадает только когда его явно
-- включат в настройках оборудования, а не наоборот.
ALTER TABLE public.equipment_types
    ADD COLUMN show_in_license_list BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.equipment_types
    DROP COLUMN IF EXISTS show_in_license_list;
-- +goose StatementEnd
