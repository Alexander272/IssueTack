-- +goose Up
-- +goose StatementBegin
-- Категории лицензий — назначение продукта (антивирус, офисные, CAD…),
-- ортогонально вендору. Справочник на реалм (как типы оборудования);
-- у лицензии необязательная ссылка, удаление категории обнуляет её.
CREATE TABLE IF NOT EXISTS public.license_categories (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id   UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_license_categories_realm_name
    ON public.license_categories(realm_id, (lower(name)));

CREATE TRIGGER trg_license_categories_updated_at
    BEFORE UPDATE ON public.license_categories
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

ALTER TABLE public.licenses
    ADD COLUMN IF NOT EXISTS category_id UUID REFERENCES public.license_categories(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_licenses_realm_category
    ON public.licenses(realm_id, category_id) WHERE category_id IS NOT NULL;

-- Базовый набор категорий по назначениям — в каждый существующий реалм.
INSERT INTO public.license_categories (realm_id, name)
SELECT r.id, v.name
FROM public.realms r
CROSS JOIN (VALUES ('Антивирус'), ('Офисные'), ('CAD/САПР'), ('Разработка'), ('Серверные'), ('Прочее')) AS v(name)
ON CONFLICT (realm_id, lower(name)) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS public.idx_licenses_realm_category;
ALTER TABLE public.licenses DROP COLUMN IF EXISTS category_id;
DROP TRIGGER IF EXISTS trg_license_categories_updated_at ON public.license_categories;
DROP INDEX IF EXISTS public.idx_license_categories_realm_name;
DROP TABLE IF EXISTS public.license_categories;
-- +goose StatementEnd
