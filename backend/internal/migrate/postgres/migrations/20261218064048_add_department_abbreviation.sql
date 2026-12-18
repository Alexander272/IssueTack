-- +goose Up
-- +goose StatementBegin
-- Сокращение отдела (напр. «ОП» для «Отдел продаж»): в импортах и поиске
-- отдел указывается то полным названием, то сокращением.
ALTER TABLE public.departments
    ADD COLUMN abbreviation text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.departments
    DROP COLUMN IF EXISTS abbreviation;
-- +goose StatementEnd
