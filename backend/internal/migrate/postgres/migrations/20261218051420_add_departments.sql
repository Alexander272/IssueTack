-- +goose Up
-- +goose StatementBegin
-- Отделы (оргструктура заказчиков; не путать с группами-зонами ответственности
-- внутри ИТ). Привязаны к площадке: отдел существует внутри площадки, без
-- площадки — общий. У пользователя — один отдел (department_id).
CREATE TABLE IF NOT EXISTS public.departments
(
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id uuid REFERENCES public.sites(id) ON DELETE SET NULL,
    name text COLLATE pg_catalog."default" NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
)
TABLESPACE pg_default;

ALTER TABLE public.departments OWNER to postgres;

ALTER TABLE public.users
    ADD COLUMN IF NOT EXISTS department_id uuid REFERENCES public.departments(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.users
    DROP COLUMN IF EXISTS department_id;
DROP TABLE IF EXISTS public.departments;
-- +goose StatementEnd
