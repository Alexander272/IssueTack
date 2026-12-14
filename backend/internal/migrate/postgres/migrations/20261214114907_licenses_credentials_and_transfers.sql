-- +goose Up
-- +goose StatementBegin

-- Поля из прежнего Excel-реестра: идентификатор лицензии у поставщика,
-- версия продукта и редакция/вид (Home & Business у Office, OEM/Retail у
-- Windows), а также учётные данные аккаунта активации (логин/пароль).
-- Пароль хранится как есть (LAN без TLS, как и ключ) и отдаётся API только
-- при license:write — маскировка на уровне сервиса, не БД.
ALTER TABLE public.licenses
    ADD COLUMN IF NOT EXISTS external_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS version     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS edition     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS login       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS password    TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_licenses_external_id
    ON public.licenses(external_id) WHERE external_id <> '';

-- История смены ключа: при продлении поставщик может выдать новый ключ —
-- прежние значения фиксируются отдельной таблицей (журнал активности ключ
-- намеренно никогда не содержит).
CREATE TABLE IF NOT EXISTS public.license_key_history (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id    UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    license_id  UUID NOT NULL REFERENCES public.licenses(id) ON DELETE CASCADE,
    old_key     TEXT NOT NULL DEFAULT '',
    new_key     TEXT NOT NULL DEFAULT '',
    changed_by  UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_license_key_history_license
    ON public.license_key_history(license_id, created_at DESC);

-- Перенос лицензии другому держателю: новая выдача ссылается на прежнюю
-- строку, цепочка переносов читается без журнала.
ALTER TABLE public.license_assignments
    ADD COLUMN IF NOT EXISTS transferred_from_id UUID REFERENCES public.license_assignments(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_license_assignments_transferred_from
    ON public.license_assignments(transferred_from_id) WHERE transferred_from_id IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS public.idx_license_assignments_transferred_from;
ALTER TABLE public.license_assignments DROP COLUMN IF EXISTS transferred_from_id;

DROP INDEX IF EXISTS public.idx_license_key_history_license;
DROP TABLE IF EXISTS public.license_key_history;

DROP INDEX IF EXISTS public.idx_licenses_external_id;
ALTER TABLE public.licenses
    DROP COLUMN IF EXISTS password,
    DROP COLUMN IF EXISTS login,
    DROP COLUMN IF EXISTS edition,
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS external_id;

-- +goose StatementEnd
