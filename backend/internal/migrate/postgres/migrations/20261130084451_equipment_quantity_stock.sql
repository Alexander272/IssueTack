-- +goose Up
-- +goose StatementBegin

-- Количественный учёт расходников и периферии. В карточке типа хранится флаг
-- учёта и единица измерения, в карточке позиции — только текущее количество;
-- приход и списание пишутся в журнал движений. Партий нет: одинаковые позиции
-- автоматически сливаются по merge_key.

CREATE TYPE equipment_unit AS ENUM ('piece', 'meter', 'kg', 'set');

ALTER TABLE public.equipment_types
    ADD COLUMN quantity_tracked BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN unit equipment_unit NOT NULL DEFAULT 'piece',
    ADD CONSTRAINT chk_equipment_types_quantity_kind
        CHECK (NOT quantity_tracked OR kind IN ('consumable', 'periphery'));

ALTER TABLE public.equipment
    ADD COLUMN quantity_tracked BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN quantity_milli BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT chk_equipment_quantity_nonnegative CHECK (quantity_milli >= 0),
    ADD CONSTRAINT chk_equipment_quantity_tracked
        CHECK (NOT quantity_tracked OR (type_id IS NOT NULL AND holder_user_id IS NULL AND holder_name IS NULL));

-- Ключ слития считается базой: сгенерированная колонка исключает расхождение
-- между выражением в индексе, запросом и кодом. Разделитель — CHR(31)
-- (unit separator): обычный '|' можно ввести в наименовании и получить
-- коллизию «a|b + c» против «a + b|c». Все строковые реквизиты нормализуются
-- (lower/btrim), NULL превращаются в пустую строку, NULL-идентификаторы места —
-- в нулевой uuid. Неразрывные пробелы и табуляции приводит сервис до записи.
ALTER TABLE public.equipment
    ADD COLUMN merge_key TEXT GENERATED ALWAYS AS (
        realm_id::text || CHR(31) ||
        type_id::text || CHR(31) ||
        lower(btrim(coalesce(name, ''))) || CHR(31) ||
        lower(btrim(coalesce(vendor, ''))) || CHR(31) ||
        lower(btrim(coalesce(model, ''))) || CHR(31) ||
        coalesce(site_id, '00000000-0000-0000-0000-000000000000'::uuid)::text || CHR(31) ||
        coalesce(location_id, '00000000-0000-0000-0000-000000000000'::uuid)::text
    ) STORED;

CREATE UNIQUE INDEX uq_equipment_quantity_merge
    ON public.equipment (merge_key)
    WHERE quantity_tracked;

-- adjustment — установка остатка импортом. Такой «расход» не должен попадать
-- в отчёты по обычным списаниям: у него своя причина по умолчанию.
CREATE TYPE equipment_stock_movement_type AS ENUM ('income', 'write_off', 'adjustment');

CREATE TABLE public.equipment_stock_movements (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    realm_id          UUID NOT NULL REFERENCES realms(id) ON DELETE CASCADE,
    equipment_id      UUID NOT NULL REFERENCES equipment(id) ON DELETE CASCADE,
    movement_type     equipment_stock_movement_type NOT NULL,
    quantity_milli    BIGINT NOT NULL CHECK (quantity_milli > 0),
    quantity_after_milli BIGINT NOT NULL CHECK (quantity_after_milli >= 0),
    reason            TEXT NOT NULL DEFAULT '',
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_equipment_movement_reason
        CHECK (movement_type = 'income' OR btrim(reason) <> '')
);

CREATE INDEX idx_equipment_stock_movements_equipment
    ON public.equipment_stock_movements (equipment_id, created_at DESC);

-- Новые события журнала: приход, расход и установка остатка импортом. Старое
-- written_off остаётся событием физического списания дефектной единицы.
ALTER TYPE equipment_event_type ADD VALUE IF NOT EXISTS 'stock_received';
ALTER TYPE equipment_event_type ADD VALUE IF NOT EXISTS 'stock_written_off';
ALTER TYPE equipment_event_type ADD VALUE IF NOT EXISTS 'stock_adjusted';

-- Нулевой остаток — «Закончился», а не «Списано»: позицию можно пополнить.
ALTER TYPE equipment_status ADD VALUE IF NOT EXISTS 'out_of_stock';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS public.equipment_stock_movements;
DROP TYPE IF EXISTS equipment_stock_movement_type;

DROP INDEX IF EXISTS public.uq_equipment_quantity_merge;
ALTER TABLE public.equipment DROP COLUMN IF EXISTS merge_key;
ALTER TABLE public.equipment DROP CONSTRAINT IF EXISTS chk_equipment_quantity_tracked;
ALTER TABLE public.equipment DROP CONSTRAINT IF EXISTS chk_equipment_quantity_nonnegative;
ALTER TABLE public.equipment DROP COLUMN IF EXISTS quantity_milli;
ALTER TABLE public.equipment DROP COLUMN IF EXISTS quantity_tracked;

ALTER TABLE public.equipment_types DROP CONSTRAINT IF EXISTS chk_equipment_types_quantity_kind;
ALTER TABLE public.equipment_types DROP COLUMN IF EXISTS unit;
ALTER TABLE public.equipment_types DROP COLUMN IF EXISTS quantity_tracked;
DROP TYPE IF EXISTS equipment_unit;

-- Удалить значение enum на месте нельзя — пересоздаём типы без новых значений.
-- События количественного учёта уводим в updated/written_off (import-корректировка
-- — в updated), позиции с нулевым остатком — в in_stock (количество при откате
-- уже удалено). Журнал движений при этом исчезает вместе с таблицей.
ALTER TYPE equipment_event_type RENAME TO equipment_event_type_old;
CREATE TYPE equipment_event_type AS ENUM (
    'created', 'updated', 'assigned', 'unassigned', 'moved', 'status_changed',
    'component_added', 'component_removed', 'component_replaced', 'repaired',
    'written_off', 'defective'
);
ALTER TABLE IF EXISTS public.equipment_events
    ALTER COLUMN event_type TYPE equipment_event_type
    USING (CASE
        WHEN event_type::text IN ('stock_received', 'stock_adjusted') THEN 'updated'
        WHEN event_type::text = 'stock_written_off' THEN 'written_off'
        ELSE event_type::text
    END)::equipment_event_type;
DROP TYPE IF EXISTS equipment_event_type_old;

ALTER TABLE IF EXISTS public.equipment ALTER COLUMN status DROP DEFAULT;
ALTER TYPE equipment_status RENAME TO equipment_status_old;
CREATE TYPE equipment_status AS ENUM (
    'in_stock', 'in_use', 'repair', 'reserved', 'written_off', 'defective', 'installed'
);
ALTER TABLE IF EXISTS public.equipment
    ALTER COLUMN status TYPE equipment_status
    USING (CASE WHEN status::text = 'out_of_stock' THEN 'in_stock' ELSE status::text END)::equipment_status;
ALTER TABLE IF EXISTS public.equipment ALTER COLUMN status SET DEFAULT 'in_stock';
DROP TYPE IF EXISTS equipment_status_old;

-- +goose StatementEnd
