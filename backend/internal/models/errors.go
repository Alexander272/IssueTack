package models

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// DomainError is a custom error type that carries HTTP response information.
// It implements the HTTPError interface defined in the response package.
type DomainError struct {
	err     error
	status  int
	code    string
	message string
}

func (e *DomainError) Error() string {
	return e.err.Error()
}

func (e *DomainError) Unwrap() error {
	return e.err
}

func (e *DomainError) Status() int {
	return e.status
}

func (e *DomainError) Code() string {
	return e.code
}

func (e *DomainError) Message() string {
	return e.message
}

// NewDomainError creates a new DomainError.
func NewDomainError(err error, status int, code string, message string) *DomainError {
	return &DomainError{err: err, status: status, code: code, message: message}
}

var (
	// 404 Not Found
	ErrNotFound = NewDomainError(errors.New("resource not found"), http.StatusNotFound, "NF001", "Ничего не найдено")
	ErrNoRows   = NewDomainError(errors.New("row not found"), http.StatusNotFound, "NF002", "Запись не найдена")
	ErrNoData   = NewDomainError(errors.New("no data"), http.StatusNotFound, "NF003", "Данные отсутствуют")
	// ErrChannelNotBound — Mattermost-канал не привязан ни к одному реалму.
	ErrChannelNotBound = NewDomainError(errors.New("channel is not bound to a realm"), http.StatusNotFound, "NF004", "Канал не привязан к системе учёта заявок")

	// 409 Conflict
	ErrAlreadyExists = NewDomainError(errors.New("resource already exists"), http.StatusConflict, "AE001", "Запись уже существует")
	// 409 Conflict
	ErrSubtasksNotResolved   = NewDomainError(errors.New("ticket has unresolved subtasks"), http.StatusConflict, "TK001", "Нельзя отметить задачу решённой, пока не решены все её подзадачи")
	ErrCloseRequiresResolved = NewDomainError(errors.New("cannot close ticket that is not resolved"), http.StatusConflict, "TK002", "Нельзя закрыть нерешённую задачу. Задачу можно только отменить")
	ErrTicketFrozen          = NewDomainError(errors.New("ticket is resolved/closed/cancelled"), http.StatusConflict, "TK003", "Заявка решена, закрыта или отменена — изменение данных недоступно")
	// ErrReasonRequired — диалог «Вернуть заявку в работу» отправлен без причины.
	ErrReasonRequired = NewDomainError(errors.New("reason is required"), http.StatusBadRequest, "TK005", "Укажите причину возврата заявки в работу")
	// ErrDueDateRequestAlreadyPending — на тикет уже есть активный pending-запрос на перенос срока.
	ErrDueDateRequestAlreadyPending = NewDomainError(errors.New("due date request already pending"), http.StatusConflict, "TK006", "На этой заявке уже есть запрос на перенос срока")
	// ErrDueDateRequestNotPending — запрос уже был решён и нельзя его изменить/решить повторно.
	ErrDueDateRequestNotPending = NewDomainError(errors.New("due date request not pending"), http.StatusConflict, "TK007", "Запрос на перенос срока уже обработан")
	// Ошибки связывания дублей (TK008–TK014).
	ErrDuplicateOwnTicket        = NewDomainError(errors.New("ticket cannot be a duplicate of itself"), http.StatusBadRequest, "TK008", "Заявка не может быть дублем самой себя")
	ErrDuplicateCycle            = NewDomainError(errors.New("duplicate cycle detected"), http.StatusConflict, "TK009", "Обнаружен цикл дублей: основная заявка сама ссылается на дубль")
	ErrDuplicatePrimaryInactive  = NewDomainError(errors.New("primary ticket is inactive"), http.StatusConflict, "TK010", "Основную заявку нельзя указать: она отменена")
	ErrDuplicateChainTooDeep     = NewDomainError(errors.New("duplicate chain is too deep"), http.StatusConflict, "TK011", "Цепочка дублей слишком длинная")
	ErrDuplicateNotLinked        = NewDomainError(errors.New("ticket is not a duplicate"), http.StatusConflict, "TK012", "Заявка не является дублем")
	ErrDuplicateStatusNotAllowed = NewDomainError(errors.New("duplicate status is not allowed"), http.StatusConflict, "TK013", "Дублем можно отметить только открытую, работу, ожидающую, отложенную, решённую или уже привязанную заявку")
	ErrDuplicateNotFound         = NewDomainError(errors.New("primary ticket not found"), http.StatusNotFound, "TK014", "Основная заявка не найдена")
	// TK015 — основная заявка с дублями не удаляется: duplicate_of объявлен ON DELETE RESTRICT.
	ErrDuplicatePrimaryHasDuplicates = NewDomainError(errors.New("primary ticket has duplicates"), http.StatusConflict, "TK015", "Нельзя удалить заявку, на которую ссылаются дубли")

	// 409 Conflict (шаблоны чек-листов)
	ErrTemplateNameExists = NewDomainError(errors.New("checklist template with this title already exists"), http.StatusConflict, "CL001", "Шаблон с таким названием уже существует")

	// 409 Conflict (удаление справочников)
	ErrGroupHasOpenTickets    = NewDomainError(errors.New("group has open tickets"), http.StatusConflict, "GR001", "Нельзя удалить группу, пока в ней есть незакрытые заявки")
	ErrCategoryHasOpenTickets = NewDomainError(errors.New("category has open tickets"), http.StatusConflict, "CT001", "Нельзя удалить категорию, пока в ней есть незакрытые заявки")
	ErrCategoryGroupInUse     = NewDomainError(errors.New("category group has categories"), http.StatusConflict, "CT002", "Нельзя удалить раздел, пока в нём есть категории")
	ErrCategoryModifierInUse  = NewDomainError(errors.New("category modifier has tickets"), http.StatusConflict, "CT003", "Нельзя удалить подкатегорию, пока она указана в заявках")

	// 409 Conflict (оборудование)
	ErrEquipmentTypeInUse             = NewDomainError(errors.New("equipment type has equipment"), http.StatusConflict, "EQ001", "Нельзя удалить тип, пока к нему привязано оборудование")
	ErrEquipmentSerialExists          = NewDomainError(errors.New("equipment with this serial number already exists"), http.StatusConflict, "EQ002", "Оборудование с таким серийным номером уже существует")
	ErrEquipmentInvExists             = NewDomainError(errors.New("equipment with this inventory number already exists"), http.StatusConflict, "EQ003", "Оборудование с таким инвентарным номером уже существует")
	ErrEquipmentCycle                 = NewDomainError(errors.New("equipment parent cycle detected"), http.StatusConflict, "EQ004", "Нельзя вложить оборудование в самого себя или в собственный компонент")
	ErrEquipmentHasChildren           = NewDomainError(errors.New("equipment has components"), http.StatusConflict, "EQ005", "У оборудования есть состав — сначала отвяжите или спишите компоненты")
	ErrEquipmentWrittenOff            = NewDomainError(errors.New("equipment is written off"), http.StatusConflict, "EQ006", "Списанное оборудование изменить нельзя")
	ErrEquipmentNotAssignable         = NewDomainError(errors.New("equipment is not available for assignment"), http.StatusConflict, "EQ007", "Нельзя выдать оборудование в этом статусе")
	ErrEquipmentNoHoldersOrLocation   = NewDomainError(errors.New("equipment must have a holder or location"), http.StatusConflict, "EQ008", "Укажите, за кем закрепить оборудование, или локацию — единица должна быть физически учтена")
	ErrEquipmentAssigned              = NewDomainError(errors.New("equipment is already assigned to another holder"), http.StatusConflict, "EQ009", "Оборудование уже выдано другому держателю — снимите выдачу или повторите с принудительным переназначением")
	ErrEquipmentComponentInKit        = NewDomainError(errors.New("component already belongs to a kit"), http.StatusConflict, "EQ010", "Компонент уже входит в комплект — сначала исключите его оттуда")
	ErrEquipmentNotKit                = NewDomainError(errors.New("equipment is not a kit"), http.StatusConflict, "EQ011", "Состав можно вести только для комплекта")
	ErrEquipmentActGeneration         = NewDomainError(errors.New("failed to build act content"), http.StatusConflict, "EQ012", "Не удалось сформировать акт")
	ErrEquipmentStatusTransition      = NewDomainError(errors.New("equipment status transition is not allowed"), http.StatusConflict, "EQ013", "Недопустимый переход статуса оборудования")
	ErrEquipmentParentNotPart         = NewDomainError(errors.New("only a component or consumable can have a parent"), http.StatusBadRequest, "EQ014", "В физический состав можно включить только комплектующее или расходник")
	ErrEquipmentParentCannotHost      = NewDomainError(errors.New("a component, consumable or kit cannot host equipment"), http.StatusBadRequest, "EQ015", "Родителем может быть только устройство или периферия")
	ErrEquipmentActNotSigned          = NewDomainError(errors.New("equipment act is not signed"), http.StatusConflict, "EQ016", "Подписанный акт ещё не загружен")
	ErrEquipmentAssignDateInFuture    = NewDomainError(errors.New("assignment date is in the future"), http.StatusBadRequest, "EQ017", "Дата выдачи не может быть в будущем")
	ErrEquipmentPartInKit             = NewDomainError(errors.New("a component or consumable cannot be a kit member"), http.StatusBadRequest, "EQ018", "В логический комплект можно включить только устройство или периферию")
	ErrEquipmentReturnDueBeforeAssign = NewDomainError(errors.New("return due date is before the assignment date"), http.StatusBadRequest, "EQ019", "Срок возврата не может быть раньше даты выдачи")
	ErrEquipmentDefectNotAllowed      = NewDomainError(errors.New("defect can be reported only for an active unit"), http.StatusConflict, "EQ020", "Дефект можно добавить только для единицы в эксплуатации или на складе (не для комплекта)")
	ErrEquipmentWriteOffNotDefective  = NewDomainError(errors.New("only a defective unit can be written off"), http.StatusConflict, "EQ021", "Списать можно только дефектную единицу")
	ErrEquipmentWriteOffForbidden     = NewDomainError(errors.New("only a realm supervisor can write off equipment"), http.StatusForbidden, "EQ022", "Списывать оборудование может только начальник области")
	ErrEquipmentDefectDateInFuture    = NewDomainError(errors.New("defect date is in the future"), http.StatusBadRequest, "EQ023", "Дата обнаружения дефекта не может быть в будущем")
	ErrEquipmentComponentNotAttached  = NewDomainError(errors.New("component is not attached"), http.StatusBadRequest, "EQ024", "Компонент не состоит в указанном составе")
	ErrSiteLocationInUse              = NewDomainError(errors.New("site location is in use"), http.StatusConflict, "EQ025", "Нельзя удалить расположение, пока оно указано у оборудования, в выдачах или актах")
	ErrSiteLocationHasEquipment       = NewDomainError(errors.New("site location has equipment"), http.StatusConflict, "EQ026", "Нельзя архивировать расположение, пока в нём находится оборудование")
	ErrEquipmentInvalidQuantity       = NewDomainError(errors.New("invalid quantity"), http.StatusBadRequest, "EQ027", "Укажите положительное количество с точностью до трёх знаков")
	ErrEquipmentWriteOffReasonEmpty   = NewDomainError(errors.New("write-off reason is required"), http.StatusBadRequest, "EQ028", "Укажите причину списания")
	ErrEquipmentInsufficientQuantity  = NewDomainError(errors.New("insufficient quantity"), http.StatusConflict, "EQ029", "Недостаточно количества на складе")
	ErrEquipmentQuantityMode          = NewDomainError(errors.New("operation is not available in quantity accounting"), http.StatusConflict, "EQ030", "Операция недоступна для позиции количественного учёта")
	ErrEquipmentQuantityModeChange    = NewDomainError(errors.New("quantity accounting mode cannot be changed"), http.StatusConflict, "EQ031", "Нельзя изменить режим количественного учёта, пока есть связанные позиции")
	ErrEquipmentQuantityDuplicate     = NewDomainError(errors.New("quantity position already exists"), http.StatusConflict, "EQ032", "Такая количественная позиция уже существует")
	ErrEquipmentUnitChange            = NewDomainError(errors.New("equipment unit cannot be changed"), http.StatusConflict, "EQ033", "Нельзя изменить единицу измерения, пока есть позиции этого типа")
	ErrEquipmentInstallDateInFuture   = NewDomainError(errors.New("installation date is in the future"), http.StatusBadRequest, "EQ034", "Дата установки не может быть в будущем")
	// 409 Conflict (лицензии)
	ErrLicenseSeatsExceeded     = NewDomainError(errors.New("license seats exceeded"), http.StatusConflict, "LC001", "Свободных мест лицензии не хватает на эту выдачу")
	ErrLicenseAssignmentClosed  = NewDomainError(errors.New("license assignment already returned"), http.StatusConflict, "LC002", "Выдача уже возвращена")
	ErrLicenseTaskNotConfigured = NewDomainError(errors.New("license renewal task is not configured"), http.StatusConflict, "LC003", "Сначала настройте задачу на продление во вкладке «Напоминания»")
	ErrLicenseRenewalOpen       = NewDomainError(errors.New("license renewal task already open"), http.StatusConflict, "LC004", "Задача на продление уже создана и ещё не закрыта")
	ErrSiteHasActiveTickets     = NewDomainError(errors.New("site has active tickets"), http.StatusConflict, "ST001", "Нельзя архивировать площадку, пока к ней привязаны активные заявки")
	ErrSiteHasEquipment         = NewDomainError(errors.New("site has equipment"), http.StatusConflict, "ST002", "Нельзя архивировать площадку, пока к ней или её расположениям привязано оборудование")
	ErrSiteHidden               = NewDomainError(errors.New("site is hidden"), http.StatusBadRequest, "ST003", "Площадка скрыта и недоступна для заявок")
	// 400 Bad Request
	ErrInvalidInput          = NewDomainError(errors.New("invalid input data"), http.StatusBadRequest, "BR001", "Переданы некорректные данные")
	ErrRelatedRecordNotFound = NewDomainError(errors.New("related record not found"), http.StatusBadRequest, "BR002", "Указанный связанный ресурс не существует")
	ErrNotValid              = NewDomainError(errors.New("data is not valid"), http.StatusBadRequest, "BR003", "Данные не валидны")
	// Роль без прямых permissions допустима только при наследованиях.
	ErrRoleRequiresPermissionOrInheritance = NewDomainError(errors.New("role must have at least one permission or inheritance"), http.StatusBadRequest, "BR005", "Роль должна содержать хотя бы один permission или наследование")

	// 401 & 403
	ErrUnauthenticated  = NewDomainError(errors.New("unauthenticated"), http.StatusUnauthorized, "AU001", "Требуется авторизация")
	ErrPermissionDenied = NewDomainError(errors.New("permission denied"), http.StatusForbidden, "AU002", "Недостаточно прав для выполнения операции")
	ErrSessionEmpty     = NewDomainError(errors.New("user session not found"), http.StatusUnauthorized, "AU003", "Сессия пользователя не найдена")
	ErrSessionExpired   = NewDomainError(errors.New("session expired"), http.StatusUnauthorized, "AU004", "Время сессии истекло, повторите вход")
	ErrInvalidToken     = NewDomainError(errors.New("invalid token"), http.StatusUnauthorized, "AU005", "Токен невалиден")
	ErrUntrustedSource  = NewDomainError(errors.New("untrusted request source"), http.StatusForbidden, "AU006", "Запрос от недоверенного источника")

	// 500 & 504
	ErrInternal         = NewDomainError(errors.New("internal server error"), http.StatusInternalServerError, "SRV01", "Внутренняя ошибка сервера")
	ErrDeadlineExceeded = NewDomainError(errors.New("deadline exceeded"), http.StatusGatewayTimeout, "SRV02", "Время ожидания операции истекло")
	ErrPolicyCheck      = NewDomainError(errors.New("policy check error"), http.StatusInternalServerError, "SRV03", "Ошибка во время проверки прав")

	// Role errors
	ErrReservedRole          = NewDomainError(errors.New("cannot create or update reserved role"), http.StatusBadRequest, "RL001", "Нельзя создать или обновить зарезервированную роль")
	ErrCannotInheritFromSelf = NewDomainError(errors.New("role cannot inherit from itself"), http.StatusBadRequest, "RL002", "Роль не может наследоваться от самой себя")
	ErrParentRoleNotFound    = NewDomainError(errors.New("parent role not found or inactive"), http.StatusNotFound, "RL003", "Указанная родительская роль не найдена")
	ErrCircularInheritance   = NewDomainError(errors.New("circular inheritance detected"), http.StatusConflict, "RL004", "Обнаружено циклическое наследование ролей")
	ErrRoleNotEditable       = NewDomainError(errors.New("role is not editable"), http.StatusBadRequest, "RL005", "Роль не редактируема")

	// 501 Not Implemented
	ErrNotImplemented = NewDomainError(errors.New("not implemented"), http.StatusNotImplemented, "NI001", "Метод не реализован")

	// Дополнительные ошибки (преобразованы в DomainError)
	ErrChangeRealm         = NewDomainError(errors.New("cannot change realm"), http.StatusForbidden, "CH001", "Невозможно изменить область")
	ErrConstraintViolation = NewDomainError(errors.New("constraint violation"), http.StatusBadRequest, "CV001", "Нарушение ограничения целостности")
	ErrInvalidPermission   = NewDomainError(errors.New("invalid permission"), http.StatusForbidden, "PE001", "Недопустимое разрешение")
	ErrFieldNotAllowed     = NewDomainError(errors.New("field is not allowed"), http.StatusForbidden, "PE002", "Поле недопустимо")

	// 400 (business)
	ErrCommentExpired = NewDomainError(errors.New("comment delete window expired"), http.StatusBadRequest, "BR010", "Время на удаление комментария истекло (15 минут)")

	// 400 (вложения)
	ErrFileTooLarge = NewDomainError(errors.New("file exceeds maximum allowed size"), http.StatusBadRequest, "UP001", "Файл превышает допустимый размер")
)

// ErrKeycloakSyncLinkedUsers — синхронизация из Keycloak остановлена, потому что среди
// пользователей, которых она собирается удалить, есть те, у кого есть заявки. Удаление
// такого пользователя унесло бы его заявки: tickets.creator_id/owner_id объявлены как
// ON DELETE CASCADE. Список имён динамический, поэтому ошибка собирается функцией:
// response.SendError отдаёт клиенту Message() и не различает обёрнутые ошибки,
// так что статичный sentinel с пустым телом здесь не подошёл бы.
//
// Обход — явный force на POST /users/sync, то есть решение об удалении заявок принимает
// человек, а не молчаливый прогон синхронизации.
func ErrKeycloakSyncLinkedUsers(usernames []string, total int) *DomainError {
	const shown = 10

	listed := usernames
	suffix := ""
	if len(listed) > shown {
		listed = listed[:shown]
		suffix = " и другие"
	}
	message := fmt.Sprintf(
		"Синхронизация остановлена: найдены пользователи с заявками, которых нет в группе Keycloak (всего: %d). "+
			"Удаление унесёт их заявки. Устраните расхождение или повторите синхронизацию с параметром force=1: %s%s",
		total, strings.Join(listed, ", "), suffix,
	)

	return NewDomainError(
		fmt.Errorf("keycloak sync would delete %d users with tickets: %s", total, strings.Join(usernames, ", ")),
		http.StatusConflict, "SY001", message,
	)
}
