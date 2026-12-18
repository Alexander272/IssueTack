-- +goose Up
-- +goose StatementBegin
-- Отдел держателя: снимок на момент выдачи. Для системного пользователя
-- сервис подставляет его отдел из users.department_id, для свободного ФИО
-- отдел выбирается в форме выдачи. У акта — снимок названия отдела получателя.
ALTER TABLE public.equipment_assignments
    ADD COLUMN department_id uuid REFERENCES public.departments(id) ON DELETE SET NULL;
ALTER TABLE public.license_assignments
    ADD COLUMN department_id uuid REFERENCES public.departments(id) ON DELETE SET NULL;
ALTER TABLE public.equipment_acts
    ADD COLUMN recipient_department_name text;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.equipment_acts
    DROP COLUMN IF EXISTS recipient_department_name;
ALTER TABLE public.license_assignments
    DROP COLUMN IF EXISTS department_id;
ALTER TABLE public.equipment_assignments
    DROP COLUMN IF EXISTS department_id;
-- +goose StatementEnd
