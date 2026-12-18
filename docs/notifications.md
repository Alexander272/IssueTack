# Уведомления

Реализованы в `backend/internal/services/notifications.go` (`NotificationService`).

## Жизненный цикл события

Для каждого `Notify*`-метода:

1. Собрать получателей + нейтральный `CreateNotificationDTO` (персональный тумблер `enabled` применяется только при авто-подписке в `autoSubscribeOnCreate`).
2. **Deliver** — разослать по каналам (`channels []Notifier`, best-effort, ошибки логируются); канал возвращает признак реальной доставки.
3. **Persist** — сохранить строку в БД (`repo.Create`) **только тем, кому доставлено хотя бы одним каналом**. Строка = фиксация доставки и дедупликация повторных прогонов; необслуженные не персистятся и будут повторены.

## Каналы

Интерфейс `Notifier` (`services/channels.go`): `Name()` + `Notify(ctx, userID, dto, ticket) (delivered bool, err error)`.

- Сейчас один: `mattermostNotifier` (`services/mattermost_notifier.go`) — DM от бота реалма.
- Канал сам гейтит себя: тикет без `RealmID` / неактивная интеграция / нет `mattermost_id` у пользователя — `delivered=false` без ошибки, причина в `Info`; успех — `delivered=true` + Info-лог.
- Формат DM — `format()`: тип события + `№N` (если есть) + заголовок; для `ticket.updated` — сводка изменений из `Data.changes`, для `ticket.commented` — блок комментария (`Data.comment`: `{text, author}`). Ссылка «Открыть в браузере» при непустом `baseURL`.
- Блок комментария дублируется владельцу отдельным DM в `CommentService.notifyOwnerViaMattermost` (для внутренних context-комментариев создателю); внешние покрываются `TicketCommented` через канал. Все создания комментариев идут через `CommentService.Create`.
- `data.changes` в `CreateNotificationDTO` хранится как **строка** (JSON-массив `FieldChange`), не `[]byte`.
- Новый канал (push/email) — отдельный `Notifier` в списке `channels` в `services.go`.

## Правила получателей

- Актор не уведомляется о собственных действиях: `TicketCreated` (`actorID`), `TicketUpdated` (исполнитель при смене статуса уведомляется только если не актор), `TicketCommented`/`AttachmentAdded`.
- При создании тикета все участники его группы получают уведомление «Новая задача» (даже без исполнителя and без включённой подписки на событие), в дополнение к менеджеру/ответственному по категории/исполнителю.
- WebSocket не канал уведомлений: `NotificationService` хаб не держит. `/api/ws` — транспортная заготовка (непрочитанные при коннекте + `MarkAllRead`), push в реальном времени не реализован.

## Рабочее время и периодические напоминания

- Периодические рассылки гейтятся `services/working_hours.go` (`workingHours`), конфиг `tickets.working_hours` (`start`/`end`/`timezone`/`days`, дефолт пн–пт 08:00–18:00). Гейтят `notifyPriorityReminderJob`, `notifyOverdueReminderJob`, `notifyDeadlineSoonJob`. Событийные уведомления и технические джобы (`autoCloseJob`, `favoriteCleanupJob`) не гейтятся.
- Проверка рабочего времени стоит **до** `CanSendReminder` (иначе ночной прогон займёт дедуп-слот и съест напоминание).
- Пустые `start`/`end` = гейт выключен; дефолты окна — в `config.yaml` (не в `env-default`, иначе cleanenv перетрёт явное пустое значение). Ночное окно/битый конфиг деградирует в «рассылаем как раньше» с `Error`-логом и `error_bot.BestEffort` (не молчаливая остановка).
- Смена окна — через конфиг/перезапуск. Частота напоминаний по приоритету — на реалм из UI.

### Напоминания по приоритету (до срока)

- Отдельные события `reminder_high` / `reminder_urgent` (не `ticket.overdue`).
- Настройки на реалм в `priority_reminder_settings` (`realm_id, priority`): интервал, окно `before_minutes` (0 = без ограничения), заголовок DM. Нет строки — дефолты конфига.
- Джоб на пару (реалм, приоритет), регистрируется при `Start`; сохранение из UI перепланирует на лету (`ReschedulePriorityReminder`). Создание/удаление реалма — хуки `RealmService.SetLifecycleHooks`.
- Эндпоинты `GET/PUT /realms/:id/notifications/priority-reminders` — вне Casbin-группы областей; право проверяет сервис (`IsRealmSupervisor`). Ошибка перепланирования → `error_bot.BestEffort` + 500, повторный PUT идемпотентен.
- Выборка: активные заявки приоритета в реалме, не просроченные; окно `before` ограничивает только заявки с `due_date`, заявки без срока попадают всегда.
- Получатели: исполнитель и только явные opt-in по категории/группе (`reminderHigh`/`reminderUrgent`). Менеджер по роли не добавляется. Автоподписка `autoSubscribeOnCreate` согласием на напоминания не считается.

### Напоминания о просрочке

- Таблица `overdue_reminder_settings` (все 4 приоритета): `enabled`/`interval_minutes`/`title` (+ эскалация). Дефолты — лестница в коде (`DefaultOverdueReminderDefaults`).
- Дедуп — `reminder_last_sent` (`ticket_id,event,sent_at`), атомарный `CanSendReminder` до доставки. FK на `tickets` нет намеренно. Отдельный ключ дедупа эскалации — `overdue_escalation`.
- Получатели по фазам: первая отправка цикла — подписчики `overdue`, повторные — подписчики `overdueRepeat` (фаза определяется журналом уведомлений не раньше текущего `due_date`; перенос срока начинает цикл заново). Исполнитель — всегда, остальные — явные opt-in; менеджер по роли не добавляется.
- Эскалация менеджеру — аддитивно, после `escalation_after_days`, каждые `escalation_days`; по умолчанию выключена (`escalation_days=0`). Требует opt-in менеджера на `overdue` и что он не исполнитель.
- Джоб `notifyOverdueReminderJob` на (реалм, приоритет); выборка `GetOverdueTicketIDsByPriority` (только `open`/`in_progress`).
- Период тиков обоих видов — `min(interval, 5мин)` (`reminderTickPeriod`); фактическую частоту держит дедуп.
- Дайджест: > `reminderDigestThreshold` (3) готовых тикетов на получателя в тике → одно DM списком (`data.digest`), журнал пишется по каждому тикету.

### Эндпоинты/фронт

- Комбинированное сохранение `PUT /realms/:id/notifications/reminder-settings` (обе группы одной транзакцией БД + перепланирование). Отдельные эндпоинты групп оставлены для совместимости.
- Фронт: вкладка с секциями «До срока» и «Просроченные заявки» (карточки по приоритетам, редактирование заголовка в предпросмотре, комбинированное сохранение).
