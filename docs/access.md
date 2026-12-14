# Модель доступа к тикетам

Реализована в `backend/internal/services/ticket_access.go` (`TicketAccessChecker`, `CheckAccess`, `CheckWorkAccess`).

## Базовое правило

`CheckAccess` (`CheckAccessOnTicket`):

1. Проверка по атрибутам тикета (таблица ниже).
2. Если атрибуты отказали — обход у **начальника области** (`IsRealmSupervisor`: realm-wide `category:write` или `site:write` в реалме тикета). Отдельной роли supervisor нет — это предикат по правам, а не slug: начальником делает любая роль с этими правами в реалме (обычно chief/admin). Исключение — **root глобален**: привязка роли `root` в любом одном реалме даёт wildcard-группировку `g, пользователь, root, *` в адаптере Casbin, и такой пользователь — начальник области в каждом реалме (хардкода user id в коде/конфиге нет). Для веб-доступа при этом всё равно нужна активная строка `user_realms` в реалме заголовка (`checkRealmMembership`).

Итого: **`атрибуты || IsRealmSupervisor`**. Та же формула в `CanManage`, `canChangeStatus`, `canAdministerTickets` и во фронтенде (`capabilities.isRealmAdmin`). Web-роуты дополнительно закрыты Casbin-мидлваром (`ticket:read`/`ticket:write`), поэтому supervisor без coarse-прав не откроет страницу заявок, но на уровне сервиса (в т.ч. MM-бот и plugin-пути) видит всё.

- **Реалм для решения о доступе берётся только из `ticket.RealmID`** (`TicketAccessService.ticketRealm`). `CheckAccessOnTicket` не принимает `realm`, у `models.AccessCheckDTO` нет поля `Realm`, у методов `Subtasks` нет параметра `realm` — нельзя подставить клиентский домен в проверку доступа. Тикеты грузятся по id без realm-фильтра (`tickets.GetByID` — `WHERE t.id = $1`).
- Заголовок `realm` задаёт домен только в `middleware.CheckPermissions`; там же `checkRealmMembership` проверяется **до** `Enforce`. Пустой realm не проверяется (на нём `Enforce` ничего не разрешит), это нужно маршрутам вне реалмов.

| Действие | Разрешено |
| --- | --- |
| Read | **создатель**, **исполнитель (assignee)**, **заказчик (owner)**, участник группы тикета или **менеджер группы** |
| Write | **создатель** тикета или **менеджер группы** (создатель **без групп** — заказчик, Write не получает) |
| Delete | только **менеджер группы** (создатель и исполнитель НЕ могут удалять) |

- Для всех трёх действий поверх атрибутов действует обход начальника области: `атрибуты || IsRealmSupervisor` (supervisor может удалить чужой тикет не как менеджер его группы).
- Обхода «realm-wide `ticket:read/write` открывает чужую заявку» нет. Матрица закреплена в `TestTicketService_CheckAccess_AttributeMatrix`.

## Заказчик и автор без групп

- **Заказчик (owner) — участник по чтению.** Чтение по владению есть в `checkTicketAttributes`. Write/Delete владение не даёт. Внешний комментарий owner'у разрешается в `CommentService.Create`, когда `CheckWorkAccess` отказал, но `!dto.IsInternal`, заявка активна и `ticket.Owner.ID == dto.UserID`; внутренние комментарии остаются за исполнителем/менеджером группы/начальником области; видеть внутренние могут также участники группы тикета (`CanSeeInternalComments` — круг видимости шире круга создания).
- **«Взять в работу» заказчику недоступно**: `TicketService.Take` и `AccessFlags.CanTake` гейтятся `ownerReadOnly` (доступ только по владению, не автор/исполнитель/участник/менеджер группы/supervisor). Заказчик, который ещё и участник группы тикета, брать может. Заявку, уже ведущуюся другим (не `open`), рядовой пользователь забрать не может; начальник области (supervisor, в т.ч. root в реалме тикета) — может: он и так переназначает её через `Update`. Отказы `Take` логируются с причиной (`reason` в Warn-`ticket take denied`), все они наружу — один AU002.
- **Автор без групп — «заказчик», а не рабочий.** `TicketAccessService.IsCustomer(...)`: нет ни управляемых, ни членских групп в реалме тикета и не начальник области. Такой автор не получает Write (`checkTicketAttributes` спрашивает `IsCustomer`). Отсюда отсекаются `AccessFlags.CanWork`/`CanTake`, `CheckWorkAccess` (и подзадачи/внутренние комментарии), а `Update` уходит в `ownerOnly` (статусы ограничены `ownerTransitionAllowed`, но `canEditFields` сохраняется — текст своей активной заявки править можно). `CanCreateSubtask` для такого автора — false, `Take` запрещён.
- Вложение к своей заявке заказчику разрешено отдельным `CanAttachToTicket` (work-доступ ИЛИ автор/владелец активной заявки); на него переключён ticket-путь `AttachmentService.checkEntityAccess` при `action == write`.
- Во фронтенде зеркало — `getHasNoGroups` (`userSlice.ts`): `InfoBar` не показывает автору меню «Изменить статус», `Comments` скрывает тумблер «Внутренний» при `!canWork`, `TaskDetail.tsx` разрешает вложения автору/владельцу.

## Статусы, подзадачи, работа

- **`CheckWorkAccess`** = `CheckAccess(Write)` ИЛИ исполнитель тикета. Используется для подзадач, вложений, комментариев; сам по себе права на смену статуса не даёт.
- **Смена статуса** (`canChangeStatus`, `Update`/`computeAllowedStatuses`): только автор, исполнитель, владелец, менеджер группы или realm supervisor. Casbin `write` права на смену статуса не даёт. Закрытие/отмена (`closed`/`cancelled`) — только автор/менеджер/владелец. Терминальные `closed`/`cancelled` неизменяемы.
- **Срок (dueDate)**: при создании — менеджер группы, realm supervisor или исполнитель (участник хотя бы одной группы реалма), проверка в `canSetDueDate` после `autoAssign`. В `Update` гейтится `canEditFields` или режимом `adminOnlyEdit` supervisor'а. Во фронтенде формула уже (`task.access?.isManager || capabilities.isRealmAdmin` + активный статус) — учитывать при изменениях. Поле срока в UI ограничено «сегодня … +10 лет» (`frontend/src/features/tasks/utils/dueDateBounds.ts`, `mmPlugin/webapp/src/dateBounds.ts`); фильтры архива в плагине — «2000-01-01 … сегодня», фильтр срока в вебе — «2000 … +10 лет».
- **Автосрок из категории** (`categories.default_due_days`) применяется только при создании, если срок не задан явно, и доступен любому создателю. Это свойство категории, не право на ручную установку срока. Дефолт подставляется и в формы создания (веб `AdvancedSettingsSection`, плагин `CreateTab`); категория без автосрока сбрасывает поле в форме.
- **Подзадачи**: роуты гейтятся Casbin `read` тикета, решения — в сервисе. Создание — `CanCreateSubtask` (создатель/исполнитель тикета, менеджер группы, realm supervisor; Casbin `write` не даёт право создавать) + блокировка «замороженных». `Update` — `CheckWorkAccess`; содержимое (кроме `status`) — `CanEditSubtask` (автор подзадачи `subtasks.created_by` или `CanManage`); статус — любой с work-доступом. `Delete` — `CheckWorkAccess` + `CheckAccess(Delete)`. Во фронтенде замороженность гейтится пропом `inactive`, а не `canWork` (`AccessFlags.CanWork` не учитывает статус, т.к. нужен для внутреннего комментария исполнителя на закрытой заявке).
- **«Взять в работу»** (`POST /tickets/:id/take`, `canTake`): при read-доступе и активном статусе, если исполнителя нет, либо исполнитель другой и статус `open`; начальник области может забрать и ведущуюся заявку. У пользователя без роли меню статуса остаются только кнопки владельца или ничего. Терминальные `closed`/`cancelled` в `AllowedStatuses` не предлагают переходов (сервер их морозит TK003).
- **Исполнитель при создании** может назначить любого активного пользователя реалма, состоящего хотя бы в одной его группе (`validateRealmExecutor`); группа/приоритет берутся из категории, если не выбраны; заказчик по умолчанию — создатель.
- `TicketService.Update`: только work-access → разрешена только смена статуса (`ActionStatusChanged`, `ActionClosed`) и только при `canChangeStatus`.
- **Владелец/автор** без write/work могут делать только: активный → `cancelled`, `resolved` → `closed`, `resolved` → `in_progress` (`ownerTransitionAllowed`). «Владельцем решений» считается owner, а если owner не задан — автор (`isOwnerOnlyOrCreatorWithoutOwner`). Если owner назначен другой пользователь, автор решений не получает. Фронт показывает эти действия по `task.access.canCancel/canConfirm/canReopen` (считает бэкенд).
- **Supervisor чужой заявки** (`adminOnlyEdit`): может править всё кроме `ActionTitleChanged`/`ActionDescriptionChanged`. Заголовок/описание менять нельзя.
- **В UI «Изменить статус»** видят только исполнитель и менеджер/realm admin (`isStatusManager = isAssignee || isManager`). Автор/владелец ведут заявку решениями владельца; чтобы вести по статусам — берут в работу.
- Терминальные пункты меню (`closed`/`cancelled`) видны только менеджеру.
- `resolved` ставит `resolved_at` (не `closed_at`); автозакрытие resolved — `tickets.resolved_to_closed_after` (0 — выкл). Переход в `resolved` возможен только без активных подзадач (`open/in_progress/pending/on_hold`). `closed` можно поставить только из `resolved`; иначе только `cancelled`.
- На замороженных заявках (`resolved/closed/cancelled`) внешние комментарии запрещены; внутренние писать могут только исполнитель, менеджер группы и начальник области (`CheckInternalAssigneeAccess`), а видеть — также участники группы (`CanSeeInternalComments`). Temporary-закрепление на них запрещено и снимается при заморозке (в `Update` и `AutoCloseResolved`); permanent-избранное разрешено всегда.
- Тикеты без группы в списке видны только создателю или исполнителю (`IncludeUngroupedAssignedTo`).
- **«Мои задачи» (mode=assigned):** `resolved` уходит в архив (`ArchiveWithResolved`), фронт зажимает опции статусов под вкладку (`statusOptionsFor` + `clampStatuses`). Страница «Избранное» вне этого split'а (на «Избранных» доступны все статусы, на «Закреплённых» — активные).
- **Главная «Заявки»** (`Home.tsx`) открывает `TaskList` с `mode='created_or_owned'` (автор ИЛИ заказчик), как «Мои заявки» в MM-боте. Для realm supervisor `mode` не влияет.
- `realm` пробрасывается в сервисы подзадач/вложений (variadic), чтобы Casbin-проверка шла по правильному домену.

## Обычный пользователь без групп

Селектор `getHasNoGroups` (`userSlice.ts`): не начальник области, не управляет группами и не состоит в группах. Во фронтенде скрываются: пункты меню «Задачи/Статистика/Избранное» (`Layout.tsx`, `grouplessHiddenRoutes`), поля приоритета/срока в списках/детали/истории/фильтрах/группировке, группа заявки в `Participants` и соответствующие строки в `ActivityTimeline` (лог без видимых полей скрывается целиком). Скрытые сохранённые фильтры/группировка не мутируются в состоянии, а гасятся производным `effectiveFilters = clampHiddenFields(filters)`.
