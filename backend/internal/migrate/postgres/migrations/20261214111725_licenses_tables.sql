-- +goose Up
-- +goose StatementBegin

-- Лицензии: программные продукты/подписки с местами и датой окончания.
-- Статус не хранится: выводится из expires_at (активна/истекает/истекла/бессрочная).
CREATE TABLE IF NOT EXISTS public.licenses (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id              UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    name                  TEXT NOT NULL,
    vendor                TEXT NOT NULL DEFAULT '',
    license_key           TEXT NOT NULL DEFAULT '',
    total_seats           INT NOT NULL DEFAULT 0 CHECK (total_seats >= 0),
    purchase_date         DATE,
    expires_at            DATE,
    auto_renew            BOOLEAN NOT NULL DEFAULT false,
    supplier              TEXT NOT NULL DEFAULT '',
    purchase_price        NUMERIC(14, 2),
    site_id               UUID REFERENCES public.sites(id) ON DELETE SET NULL,
    renewal_task_enabled  BOOLEAN NOT NULL DEFAULT true,
    notes                 TEXT NOT NULL DEFAULT '',
    created_by            UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (purchase_date IS NULL OR expires_at IS NULL OR expires_at >= purchase_date)
);

CREATE INDEX IF NOT EXISTS idx_licenses_realm_expires
    ON public.licenses(realm_id, expires_at) WHERE expires_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_licenses_realm_site
    ON public.licenses(realm_id, site_id) WHERE site_id IS NOT NULL;

CREATE TRIGGER trg_licenses_updated_at
    BEFORE UPDATE ON public.licenses
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

-- Выдачи мест лицензии держателям. Открытая выдача — returned_at IS NULL;
-- сумма seats открытых выдач не должна превышать licenses.total_seats
-- (проверяет сервис в транзакции с блокировкой строки лицензии).
CREATE TABLE IF NOT EXISTS public.license_assignments (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id        UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    license_id      UUID NOT NULL REFERENCES public.licenses(id) ON DELETE CASCADE,
    holder_user_id  UUID REFERENCES public.users(id) ON DELETE SET NULL,
    holder_name     TEXT NOT NULL DEFAULT '',
    equipment_id    UUID REFERENCES public.equipment(id) ON DELETE SET NULL,
    site_id         UUID REFERENCES public.sites(id) ON DELETE SET NULL,
    seats           INT NOT NULL DEFAULT 1 CHECK (seats > 0),
    assigned_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    returned_at     TIMESTAMPTZ,
    assigned_by     UUID REFERENCES public.users(id) ON DELETE SET NULL,
    comment         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_license_assignments_license
    ON public.license_assignments(license_id, returned_at);
CREATE INDEX IF NOT EXISTS idx_license_assignments_holder
    ON public.license_assignments(holder_user_id) WHERE holder_user_id IS NOT NULL;

-- Настройки автоматической задачи на продление — на реалм (UI: вкладка
-- «Напоминания» страницы уведомлений). created_by — автор правила: от его
-- прав создаётся заявка, как у шаблонов периодических задач оборудования.
CREATE TABLE IF NOT EXISTS public.license_task_settings (
    realm_id    UUID PRIMARY KEY REFERENCES public.realms(id) ON DELETE CASCADE,
    enabled     BOOLEAN NOT NULL DEFAULT false,
    days_before INT NOT NULL DEFAULT 30 CHECK (days_before >= 0 AND days_before <= 3650),
    category_id UUID REFERENCES public.categories(id) ON DELETE SET NULL,
    priority    TEXT NOT NULL DEFAULT '',
    title       TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    created_by  UUID REFERENCES public.users(id) ON DELETE SET NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_license_task_settings_updated_at
    BEFORE UPDATE ON public.license_task_settings
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

-- Задачи на продление: по одной строке на созданную заявку. expires_at —
-- снимок даты окончания на момент создания (ключ цикла): продление лицензии
-- сдвигает expires_at и открывает новый цикл. Авто-задача одна на цикл —
-- частичный уникальный индекс по source='auto'; ручной запуск после закрытия
-- авто-задачи того же цикла разрешён (вариант «закрыл без продления»).
CREATE TABLE IF NOT EXISTS public.license_renewal_tasks (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id    UUID NOT NULL REFERENCES public.realms(id) ON DELETE CASCADE,
    license_id  UUID NOT NULL REFERENCES public.licenses(id) ON DELETE CASCADE,
    expires_at  DATE NOT NULL,
    ticket_id   UUID REFERENCES public.tickets(id) ON DELETE SET NULL,
    source      TEXT NOT NULL CHECK (source IN ('auto', 'manual')),
    created_by  UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_license_renewal_tasks_license
    ON public.license_renewal_tasks(license_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_license_renewal_tasks_ticket
    ON public.license_renewal_tasks(ticket_id) WHERE ticket_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_license_renewal_auto_cycle
    ON public.license_renewal_tasks(license_id, expires_at) WHERE source = 'auto';

-- Связь заявки с лицензией: по аналогии с tickets.equipment_id.
ALTER TABLE public.tickets
    ADD COLUMN IF NOT EXISTS license_id UUID REFERENCES public.licenses(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_tickets_license_id ON public.tickets(license_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS public.idx_tickets_license_id;
ALTER TABLE public.tickets DROP COLUMN IF EXISTS license_id;

DROP INDEX IF EXISTS public.uq_license_renewal_auto_cycle;
DROP INDEX IF EXISTS public.idx_license_renewal_tasks_ticket;
DROP INDEX IF EXISTS public.idx_license_renewal_tasks_license;
DROP TABLE IF EXISTS public.license_renewal_tasks;

DROP TRIGGER IF EXISTS trg_license_task_settings_updated_at ON public.license_task_settings;
DROP TABLE IF EXISTS public.license_task_settings;

DROP INDEX IF EXISTS public.idx_license_assignments_holder;
DROP INDEX IF EXISTS public.idx_license_assignments_license;
DROP TABLE IF EXISTS public.license_assignments;

DROP TRIGGER IF EXISTS trg_licenses_updated_at ON public.licenses;
DROP INDEX IF EXISTS public.idx_licenses_realm_site;
DROP INDEX IF EXISTS public.idx_licenses_realm_expires;
DROP TABLE IF EXISTS public.licenses;

-- +goose StatementEnd
