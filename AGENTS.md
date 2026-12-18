# IssueTrack

Система учёта заявок (тикетов). Frontend + Backend в одном репозитории.

## Стек

- **Backend** (`backend/`): Go 1.25, Gin, Casbin (RBAC + realms), PostgreSQL (pgx), Redis, WebSocket, goose-миграции.
- **Frontend** (`frontend/`): React 19 + Vite, MUI v9, Redux Toolkit + RTK Query, react-router v7, react-hook-form, `lucide-mui`, PWA.
- **MM-плагин** (`mmPlugin/`): webapp + сервер-прокси к API IssueTrack.

## Запуск

- **Backend**: `cd backend && go run ./cmd/app`. Конфиг — `backend/configs/config.yaml`. Секреты — `backend/.env` (не коммитится). Миграции применяются автоматически при старте (`goose.Up`, включая Go-миграции). HTTP на порту 9000.
- **Frontend**: зависимости ставить **`yarn`** (`frontend/yarn.lock`, не npm — `npm install` конфликтует и ломает lock). Запуск: `cd frontend && yarn start`. Vite-proxy на `http://localhost:9000`. Билд: `yarn build`. Линт: `yarn lint`.
- **Миграции**: применяются приложением при старте. Ручной CLI `goose ... up/down` годится **только для SQL-миграций** (Go-миграции CLI не регистрирует). Мемо — `backend/notes.md`.

## Архитектура

- `backend/internal/repository/postgres/` — SQL-слой, DTO в `backend/internal/models/`.
- `backend/internal/services/` — бизнес-логика (интерфейсы в `services.go` и файлах сервисов).
- `backend/internal/transport/http/handlers/` — HTTP-обработчики; роуты через `access.Reg.R(Resource).Read()/Write()/Delete()` + Casbin-мидлвар.
- `backend/internal/transport/middleware/` — права, actor/user из контекста.
- `frontend/src/features/` — фичи (`tasks`, `groups`, `categories`, `access`, `auth`, `realms`, `sites`, `user`, `equipment`). Внутри: `components/`, `types/`, API-слайс `<feature>ApiSlice.ts`; часть страниц — в `frontend/src/pages/`.
- API-эндпоинты фронта — `frontend/src/app/api.ts`.
- Планы — `.opencode/plans/*.md`, живые задачи — `TODO.md`.

## Подробные регламенты (читать перед задачей по теме)

- `docs/access.md` — доступ к тикетам, статусы, подзадачи, роли заказчик/исполнитель/supervisor, поведение UI для безгруппового.
- `docs/equipment.md` — оборудование: место/держатель, статусы, инвентарный номер, акты, импорт, периодические задачи.
- `docs/mattermost.md` — бот, webapp-плагин, deep-link/модалка, рассылка, синк пользователей, ограничения MM.
- `docs/notifications.md` — каналы/жизненный цикл уведомлений, рабочее время, приоритетные/просроченные напоминания, дедуп.
- `docs/licenses.md` — лицензии ПО: места и выдачи держателей, маскировка ключа, авто-задача на продление и дедуп цикла (вариант A).
- `docs/statistics.md` — страница статистики: вкладки tickets/equipment/licenses, эндпоинты, «сегодня» в поясе организации (`dateutil.Today`), права (IsRealmSupervisor) и drill-down (`dim`/`id`).
- `docs/departments.md` — отделы организаций-заказчиков (справочник с привязкой к площадкам, отдел у пользователя); не путать с группами-зонами ответственности ИТ.

## Ключевые конвенции

### Git

- **Никаких откатов/сбросов git** — никогда, даже по просьбе.
- **Никакой самостоятельной работы с git** — только по прямой команде.
- **Коммиты только после явной просьбы.**

### Код

- **Иконки (frontend)**: только `lucide-mui` (MUI SvgIcon), не `@/components/Icons/*` (исключение — brand-иконки, которых нет в lucide). Цвет — `sx={{ color }}`, размер — `sx={{ fontSize }}`.
- **Стили**: MUI `sx`, не Tailwind.
- **Go**: следуй существующим паттернам сервисов/репозиториев. Ошибки доступа — `models.ErrPermissionDenied` (AU002).
- **Go: не длинные позиционные аргументы.** > ~3–4 параметров (особенно `scope/filter/from/to/limit`) — передавай DTO из `models`. Не дублируй поля (`From/To` уже в `StatisticsFilter`). Внутрипакетный хелпер с сырым SQL может иметь локальный DTO; `tx` в DTO не класть.
- **Go: транзакция в сервисах — `repository.Tx`** (алиас `postgres.Tx`, `internal/repository/repo.go`), чтобы сервисы не тянули драйвер. Новое оборудование уже использует; старые места с `postgres.Tx` совместимы.
- **Go: uuid в query-фильтрах** требует `form:"field,parser=encoding.TextUnmarshaler"` (UUID — `[16]byte`; без parser Gin даёт 400). Регресс-зацепка — `TestTicketFilter_BindUUIDParams`.
- **Файлы/FS не участвуют в транзакциях.** Удалять файлы вложений только после коммита (`AttachmentService.DeleteByEntity` трогает только БД, `RemoveEntityDir` — после). Ошибка пост-коммит очистки — `Warn`, не ошибка ответа. При переданном `tx` момент коммита неизвестен — файлы не трогать.
- **Журнал активности обязан писать `realm_id`.** `ActivityLogService.executeCreate` резолвит его по сущности в той же транзакции; записи с NULL реалмом невидимы в API.
- **Снапшот журнала — человекочитаемый** (ФИО/имена, не сырые uuid); резолв best-effort, исходный id не роняет операцию. Уведомления/MM используют id/`FieldChange`, их не ломать. Значения времени в журнале — RFC3339 UTC; отсутствие — `none`.

### Миграции

- **Номер — только реальный таймштамп от `goose create` (`YYYYMMDDHHMMSS`)**, не подбирать вручную и не датировать будущее. Номер уникален на весь репозиторий (Goose сверяет по номеру); при коллизии перенумеровывай не влитую миграцию через `goose create`, не удаляй строку из `goose_db_version`.
- SQL + Go-миграции (`func init() { goose.AddMigrationContext(...) }`) поддерживаются приложением. Go-миграции держи самодостаточными (без рантайм-логики сервиса), используй для бэкфиллов, где Go удобнее SQL.
- `goose.WithAllowMissing()` в `migrate.go` — страховка для номеров ниже уже применённых в общей БД.

### API/фронтенд инварианты

- **Списки в API: `data` всегда массив.** Для `SendData` инициализируй `data := []*models.X{}` (не `var`), иначе JSON будет `null`. То же для вложенных списковых полей (`AllowedStatuses`, `Role.Children`, `RoleWithPerms.Perms`).
- **Во фронте `x?.data` не спасает от `data: null`** — нужен `x?.data?.map(...)` или `(x?.data ?? [])`. Глобальную нормализацию в `fetchBaseQuery` не делать (`data` бывает одиночным объектом).
- **`FileDropZone` (`modules/attachments/`)** при монтировании ловит drag/drop/paste на `window` (зона drop — вся страница), overlay через portal в `body`. Текстовый paste не перехватывает; файлы берёт из `clipboardData` (на LAN без TLS `navigator.clipboard` недоступен). Две текущие точки использования не пересекаются по страницам; третья рядом потребует общего менеджера.

## Размер файлов

- Цель — до 300 строк, мягкий предел 500. Выше 500 новый файл не создавать и код в такой файл не добавлять.
- Делить по смыслу (одна ответственность), не по размеру. Имена по предмету, не `utils/helpers/common/*2`.
- Бэкенд: новый функционал в доменном `internal/services/<домен>/`. Фронтенд: компонент до ~250 строк, логику в хуки, запросы в api-слой, типы отдельно.
- Если нужен правка файла > лимита — сначала предложи разбиение отдельным шагом (`git mv`, без изменения поведения). Перед завершением проверь размеры затронутых файлов.

## Раздача статики

Фронтенд вшит в бинарь (`backend/web/embed.go`) и отдаётся Go (`staticHandler`, `NoRoute`).

- Сжатие **на сборке** (`.gz`/`.br` рядом), не на лету; выбор по `Accept-Encoding` (`pkg/accept_encoding`). На любой статике `Vary: Accept-Encoding`.
- SPA: путь без расширения → `index.html` (`Cache-Control: no-cache`), неизвестный путь с расширением → 404, `assets/*` (хеш) — `public, max-age=31536000, immutable`.
- `Last-Modified` для embed — `appStartTime` (стабильно между запросами, меняется после перезапуска).

## Запомненный пароль (frontend)

`features/auth/storage/rememberedCredentials.ts`, `localStorage` `@issueTrack/rememberedCredentials`. Это **обфускация, не шифрование** (LAN без TLS; `crypto.subtle` недоступен в insecure context). Защищает только от беглого просмотра/поиска по диску, не от XSS/вредоноса/разбора бандла.

Инварианты: запись только после успешного входа (`unwrap()`), opt-in (`remember: false` чистит сразу), TTL 30 дней, проверка целостности `c` обязательна (битая запись удаляется), только предзаполнение (без автоотправки), пароль не хранить в RTK Query state (`reset()` в `finally`). Стирание — только по явному выходу (`signOut`), **не** на `resetUser`/протухание refresh-куки. При доступе вне LAN — вернуться к TLS и серверному запечатыванию.

## Ошибки и error_bot

`backend/pkg/error_bot` — явный канал уведомления разработчика. `logger.Error` сам по себе не отправляет.

- Фоновые/после-коммита/джобы — `error_bot.BestEffort(action, err, attrs)`.
- Вручную `Error` + `Send` — когда нужен разный текст/дедуп (лавина DM, перезагрузка Casbin, переподключение WS).
- Не слать в бот массовые/штатные ошибки одного получателя (нет `mattermost_id`, деактивирован, недоставлен DM) — это `Warn`/отчёт.

## Текущий статус

Детали тикета (`/tasks/:id`) реализованы в `frontend/src/features/tasks/components/Detail/*` (Header, InfoBar, Description, Subtasks, Attachments, Comments, Participants, Meta, Notifications); часть — заглушки, см. `TODO.md`.
