-- +goose Up
-- +goose StatementBegin
-- Доступ по категориям лицензий: гранты субъектам (группа или пользователь
-- реалма) на чтение/запись конкретной категории. Категория без грантов
-- доступна всем с license:read/write в реалме (обратная совместимость);
-- начальник реалма (supervisor) обходит гранты всегда. Ведёт настройки
-- только начальник реалма (гейт в сервисе).
CREATE TABLE IF NOT EXISTS public.license_category_access (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id     UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    category_id  UUID NOT NULL REFERENCES public.license_categories(id) ON DELETE CASCADE,
    subject_type TEXT NOT NULL CHECK (subject_type IN ('group', 'user')),
    subject_id   UUID NOT NULL,
    can_read     BOOLEAN NOT NULL DEFAULT false,
    can_write    BOOLEAN NOT NULL DEFAULT false,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_license_category_access_subject
        UNIQUE (realm_id, category_id, subject_type, subject_id)
);

CREATE INDEX IF NOT EXISTS idx_license_category_access_category
    ON public.license_category_access(category_id);

CREATE TRIGGER trg_license_category_access_updated_at
    BEFORE UPDATE ON public.license_category_access
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS trg_license_category_access_updated_at ON public.license_category_access;
DROP INDEX IF EXISTS public.idx_license_category_access_category;
DROP TABLE IF EXISTS public.license_category_access;
-- +goose StatementEnd
