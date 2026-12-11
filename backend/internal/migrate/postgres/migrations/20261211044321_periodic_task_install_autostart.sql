-- +goose Up
-- +goose StatementBegin

-- Автостарт периодических задач после установки (в дополнение к старту при выдаче).
ALTER TABLE public.equipment_type_periodic_tasks
    ADD COLUMN auto_start_on_install BOOLEAN NOT NULL DEFAULT false;

-- Происхождение цепочки экземпляра: что запустило первый старт пары
-- «шаблон — единица». Преемники наследуют origin родителя, поэтому отмена
-- при снятии установки бьёт только по install-цепочкам.
ALTER TABLE public.equipment_periodic_task_instances
    ADD COLUMN start_source TEXT NOT NULL DEFAULT 'manual'
        CHECK (start_source IN ('assign', 'install', 'manual'));

-- Причина отмены pending: снятие установки (removal), ручная отмена
-- пользователем (manual), дедуп этой миграции (dedup). NULL — только
-- исторические строки, отменённые до появления колонки.
ALTER TABLE public.equipment_periodic_task_instances
    ADD COLUMN cancel_reason TEXT
        CHECK (cancel_reason IS NULL OR cancel_reason IN ('removal', 'manual', 'dedup')),
    ADD COLUMN cancelled_at TIMESTAMP WITH TIME ZONE;

-- Исторические отмены (если есть) помечаем как manual: reconcile не должен
-- воскрешать цепочки, причина отмены которых неизвестна.
UPDATE public.equipment_periodic_task_instances
SET cancel_reason = 'manual', cancelled_at = NOW()
WHERE status = 'cancelled' AND cancel_reason IS NULL;

-- Backfill commissioned_at для уже размещённых единиц: колонка раньше не
-- писалась репозиторием (Create/Update её не включали), поэтому у живущих
-- размещений дата пуста, а предикат «установлена» теперь требует совпадения
-- даты строки размещения с commissioned_at. Статус-фильтр — тот же, что в
-- предикате (не in_stock и не written_off): размещённая единица в ремонте
-- или дефекте продолжает считаться установленной. Дата приводится к дню в
-- UTC ровно так, как сравнивает предикат ((assigned_at AT TIME ZONE 'UTC')::date),
-- иначе строки не на полночь после backfill всё равно не совпали бы.
-- Побочный эффект: у этих единиц в карточке появится «Ввод в эксплуатацию»,
-- а при следующем сохранении формы пересчитается service_life_until.
UPDATE public.equipment e
SET commissioned_at = (a.assigned_at AT TIME ZONE 'UTC')::date
FROM public.equipment_assignments a
WHERE a.equipment_id = e.id
  AND e.commissioned_at IS NULL
  AND e.status <> 'in_stock'
  AND e.status <> 'written_off'
  AND a.unassigned_at IS NULL
  AND a.user_id IS NULL
  AND (a.holder_name IS NULL OR a.holder_name = '');

-- Дедуп уже накопленных pending: на пару «шаблон — единица» оставляем самый
-- ранний по расписанию, лишние переводим в cancelled с явной причиной dedup
-- (не удаляем — история должна сохраниться). Обязано идти до индекса ниже.
UPDATE public.equipment_periodic_task_instances i
SET status = 'cancelled', cancel_reason = 'dedup', cancelled_at = NOW()
WHERE i.status = 'pending'
  AND i.id IN (
      SELECT id FROM (
          SELECT id,
                 ROW_NUMBER() OVER (
                     PARTITION BY template_id, equipment_id
                     ORDER BY scheduled_at, id
                 ) AS rn
          FROM public.equipment_periodic_task_instances
          WHERE status = 'pending'
      ) ranked
      WHERE ranked.rn > 1
  );

-- Старый UNIQUE (realm, template, equipment, scheduled_at) снимаем: с
-- отменой и повторной установкой от той же даты новая pending-строка с тем
-- же scheduled_at легитимна рядом с отменённой историей. Его функцию
-- дедупа продолжает частичный индекс ниже. В окне раскатки «миграция →
-- новый код» старый бинарь на вставке дубля получит 23505 от частичного
-- индекса вместо прежнего UNIQUE (ошибка операции, не паника) — окно
-- держим коротким.
ALTER TABLE public.equipment_periodic_task_instances
    DROP CONSTRAINT IF EXISTS equipment_periodic_task_insta_realm_id_template_id_equipmen_key;

-- Не более одного pending на пару «шаблон — единица» (гонки параллельных
-- хуков старта): вставки с ON CONFLICT DO NOTHING трактуют конфликт как
-- «уже запланировано».
CREATE UNIQUE INDEX idx_epti_pending_unique
    ON public.equipment_periodic_task_instances(template_id, equipment_id)
    WHERE status = 'pending';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS public.idx_epti_pending_unique;

-- Прежний UNIQUE (realm_id, template_id, equipment_id, scheduled_at)
-- намеренно не восстанавливаем: после работы новой схемы легитимны пары
-- «отменённая + живая pending» с одним scheduled_at, и ADD CONSTRAINT на
-- таких данных упадёт — откат должен быть применим.

ALTER TABLE public.equipment_periodic_task_instances
    DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS cancel_reason,
    DROP COLUMN IF EXISTS start_source;

ALTER TABLE public.equipment_type_periodic_tasks
    DROP COLUMN IF EXISTS auto_start_on_install;

-- +goose StatementEnd
