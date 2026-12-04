-- +goose Up
-- +goose StatementBegin

-- Группа заявки правила больше не хранится отдельно: она всегда определяется
-- категорией (categories.group_id) — так же, как при обычном создании заявки.
ALTER TABLE public.equipment_operation_tasks
    DROP COLUMN IF EXISTS group_id;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Возвращаем колонку и заполняем её группой категории. NOT NULL не ставим:
-- категория может быть без группы (categories.group_id nullable), и жёсткое
-- ограничение сломало бы откат на таких данных.
ALTER TABLE public.equipment_operation_tasks
    ADD COLUMN IF NOT EXISTS group_id UUID REFERENCES groups(id) ON DELETE CASCADE;

UPDATE public.equipment_operation_tasks t
SET group_id = c.group_id
FROM public.categories c
WHERE c.id = t.category_id AND t.group_id IS NULL;

-- +goose StatementEnd
