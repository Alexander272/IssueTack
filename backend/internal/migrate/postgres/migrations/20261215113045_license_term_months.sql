-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.licenses
    ADD COLUMN term_months INTEGER,
    ADD CONSTRAINT chk_licenses_term_months CHECK (term_months IS NULL OR term_months > 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.licenses
    DROP COLUMN IF EXISTS term_months;
-- +goose StatementEnd
