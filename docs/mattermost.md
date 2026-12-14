# Mattermost (бот + webapp-плагин)

Мобильные клиенты MM не грузят webapp-плагин, поэтому бот общается через нативные кнопки/диалоги/ссылки. Сервис: `backend/internal/services/mattermost.go` + `mattermost_dialog.go` (`MattermostService`), плагин: `mmPlugin/` (сервер — прозрачный прокси, `mmPlugin/server/plugin.go`).

## Бот (DM)

- Меню «Создать заявку»/«Мои заявки» вешается на ответы бота (справка, команда «заявка»), не на открытие диалога.
- «Мои заявки»: активные + `resolved`, пользователь — автор или владелец (`Mode: created_or_owned`), чанки по 5 (`myTicketsChunkSize`), max 200. Ответ — отдельным постом. Карточка: заголовок, краткое описание, статус/дата/площадка, действия.
- Поиск по номеру (`№N...`) идёт в режиме `readable` (`TicketFilter.ReadableBy`: creator/owner/assignee/участник группы) — иначе заявитель не видел сгруппированную свою заявку по номеру. Доступ дополнительно досматривается `GetByID`.
- Действия владельца — per-card кнопки, контекст `{action,ticket_id,status,from}`. Трио `CanCancel/CanConfirm/CanReopen` — единый контракт (`ownerDecisions` в `tickets_permissions.go`) для веба (`AccessFlags`), плагина (`PluginTicketDetail`) и бота. Владелец = owner, а если не задан — автор.
- Все три действия — через диалог подтверждения (статус не меняется в кнопке): cancel/confirm без полей, reopen — с причиной. Целевой статус берётся из действия, не из client context.
- Редактирование списка после действия: cancel/confirm убирают карточку из среза (соседи остаются, лишняя не подтягивается; единственная карточка — `Post.Delete`), reopen — перерисовывает срез. Заголовок считается по состоянию до действия. Битое смещение не должно удалять пост.
- `HandleInteractiveAction` отвечает только `ephemeral_text`. Сабмит диалога: действие → `applyListEdit` → подтверждение в `ChannelId`; reopen перед подтверждением пишет внешний комментарий (на `resolved` внешние запрещены). Пустая причина reopen → `models.ErrReasonRequired`. Ошибка домена в сабмите — `200 {"error":...}` (диалог остаётся открытым). `State` диалога несёт `from/post_id` для patch/delete поста.

## Защита входящих/лавины

- Общий фильтр — `mattermost.AcceptPost(post, botUserID)` (`pkg/mattermost/ws_client.go`): игнор своих постов, пустого автора, системных постов (`post.Type != ""`), чужих ботов (`props.from_bot`), постов без текста и файлов.
- Id бота резолвится по токену (`GetMe`) в `resolveBotUserID`; расхождение с `realm_mattermost.bot_user_id` залечивается upsert'ом. Устаревший id = риск петли «бот сам себе».
- `SaveSettings` делает `StopWSForRealm` перед `StartWSForRealm` (иначе смена токена не применится до перезапуска).
- `inboundGuard` (`mattermost_ws.go`): входящие DM-события, лимит 20/мин, мьют 5 мин, ключ `realm:channel`. При срабатывании — один `Error`-лог + `error_bot.Send`. Ограничиваются входящие DM, не исходящие и не каналы `O/P`.
- Пустое DM-сообщение без файлов и без `TriggerID` — игнор (`HandleDM`); пустой slash-command с `trigger_id` показывает справку. HTTP `/mattermost/event` отбрасывает системные посты до сервиса.

## Приветствие (один раз)

`services/mattermost_greeting.go`, текст `greetingMessage`, скриншот `backend/assets/Header.png` (embed). Триггеры (оба идемпотентны): WS `direct_added` (только если диалог создал пользователь, не бот) и `POST /plugin/greeting` из webapp-плагина. Отметка — `mattermost_greetings` (`ClaimGreeting` до отправки, `ReleaseGreeting` при сбое). Непривязанный канал — не ошибка.

## Пользователи/заказчик/синк

- Диалог создания содержит выбор заказчика (`ownerId`) по той же формуле, что веб (`canPickOwner`: supervisor или управляющий группой, или исполнитель). Список — активные пользователи realm. Порядок полей = веб/плагин: Категория → Площадка → Заголовок → Описание → Заказчик.
- `dialogOwnerID` на сабмите валидирует право выбирающего и активное членство заказчика в realm; невалидное значение не ломает диалог (owner = nil).
- `SyncRealmUsers` сопоставляет по `mattermost_id`, затем email/username/ФИО; создаёт недостающих (`Source: mattermost`), добавляет в realm, деактивирует/reactivирует только `Source: mattermost`. Права: только realm supervisor; выключенная интеграция/пустой токен — `ErrInvalidInput`. Боты/деактивированные MM пропускаются.
- Автосинк: `tickets.mattermost_users_sync_schedule` (дефолт в коде `@hourly`; явная пустая строка = выключено). Ручной/авто синк сериализуются (`syncMu`), cron — singleton. Автосинк не гейтится `workingHours`.
- Realm-выборки пользователей (`GetAll(realmID)`, `GetByMembership`) — только активные `u.is_active && ur.is_active`; глобальный `GetAll(nil)` полный. Сабмит защищён `validateOwnerSelection`.

## Рассылка (DM broadcast)

- Роуты `GET/POST .../mattermost/recipients|message`, `GET .../message/:jobId` — вне Casbin-группы областей (только VerifyToken); право решает сервис (`isRealmSupervisor`), проверяется до чтения multipart.
- Файлы только в память (лимит `UPLOAD_MAX_SIZE`, max 5). Файл загружается в каждый DM-канал отдельно. Рассылка фоном (`BroadcastJob` в памяти, TTL 1ч), опрос раз в секунду. Сбой получателя не останавливает остальных.
- Перед отправкой получатели проверяются `GetUsersByIDs`: удалённые/отключённые MM получают человекочитаемую причину в отчёте. Id бота — из токена.
- Фронт: вкладка `BroadcastTab` (видна по `isRealmAdmin`), текст — `MarkdownField`, вложения можно вставлять из буфера (общий `utils/clipboardFiles.ts`). Черновик чистится только после полного успеха, если не менялся во время отправки.

## Совместимость/важные детали MM

- У каждого `actions[]` обязателен непустой уникальный в посте `id` (`actionID`/`ticketActionID`), иначе 404/кнопка не рисуется на MM ≥11.10.
- Ссылка на заявку — `title_link` (не `url`).
- `registerCustomRoute`-компонент обязан сам задавать `grid-area: center` (и `main` на ≤768px), иначе уезжает в колонку `lhs` и перекрывает меню.
- DM-ссылки: plugin `/plug/issuetrack/ticket/<id>` (доступ по атрибутам тикета), web `{baseURL}/tasks/<id>` — только если получатель веб-пользователь (`Source != mattermost`) и есть coarse `ticket:read` в realm тикета. Гейт в `mattermostNotifier.links` и `MattermostService.showWebLink`; при отсутствии веб-доступа даётся plugin deep-link.
- Клик по plugin deep-link внутри MM перехватывается (`deepLink.installDeepLinkClickHandler`) и открывает модалку поверх чата без навигации/перезагрузки (работает в bound-DM, где смонтирован `ChannelHeaderIcon`). Запасной путь `/plug/issuetrack/ticket/:id` (`TicketDeepLinkPage`) оставлен, но основной — перехват клика. Не переносить на `registerNeedsTeamRoute`/трамплин — проверено, не помогло.
- Иконка App Bar (`registerAppBarComponent`, если доступна) открывает ту же модалку через `requestPluginOpen`/`subscribePluginOpen`; хост модалки порталится в `document.body`, поэтому открыть можно не только из DM. Для свежего пользователя DM резолвится бэкендом (`GET /plugin/dm`) по боту реалма.
- Черновик формы создания (веб/плагин) — `sessionStorage`, ключ включает realm+user, версия `v`. Закрытие по backdrop/Escape блокируется при непустом черновике; очистка — явная (успех/кнопка). `File` не персистятся. Автоназначение в вебе не должно затирать восстановленный черновик.
- Плагин-форма учитывает роли из `/plugin/context` (`isManager`/`isExecutor`), но авторитетен бэкенд (`TicketService.Create`). Автоназначение в плагине зеркалит веб, подмена полей прав не даёт.
- Вставка файлов из буфера в плагине — `useClipboardFiles` (window capture `paste`, проверка `clipboardData.files/items`). Работает в http (не `navigator.clipboard`); при открытой модалке вставка отдаётся плагину и не должна дублироваться в composer MM (`preventDefault` + `stopImmediatePropagation`).
