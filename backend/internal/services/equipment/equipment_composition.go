package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

// GetComposition возвращает текущий состав логического комплекта.
func (s *EquipmentService) GetComposition(ctx context.Context, realmID, kitID uuid.UUID) ([]*models.Equipment, error) {
	kit, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: kitID, RealmID: realmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if !kit.IsKit {
		return nil, models.ErrEquipmentNotKit
	}
	data, err := s.repo.GetOpenComposition(ctx, kitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get composition. error: %w", err)
	}
	return data, nil
}

// GetCompositionHistory возвращает историю состава комплекта.
func (s *EquipmentService) GetCompositionHistory(ctx context.Context, realmID, kitID uuid.UUID) ([]*models.KitComposition, error) {
	if _, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: kitID, RealmID: realmID}); err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	data, err := s.repo.GetCompositionHistory(ctx, kitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get composition history. error: %w", err)
	}
	return data, nil
}

// AddComponents добавляет единицы в состав комплекта. Компонент одновременно
// может входить только в один комплект.
func (s *EquipmentService) AddComponents(ctx context.Context, dto *models.KitCompositionOpDTO) error {
	kit, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if !kit.IsKit {
		return models.ErrEquipmentNotKit
	}
	if len(dto.Components) == 0 {
		return models.ErrInvalidInput
	}

	// Бизнес-дата добавления: из формы (бэкдейт разрешён в пределах
	// непересечения с предыдущим членством — проверка в openComponents),
	// по умолчанию — момент операции. Будущее запрещено до транзакции.
	installedAt := time.Now()
	if dto.InstalledAt != nil {
		if dto.InstalledAt.After(installedAt) {
			return models.ErrEquipmentInstallDateInFuture
		}
		installedAt = *dto.InstalledAt
	}

	var opened []uuid.UUID
	if err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		opened, txErr = s.openComponents(ctx, tx, &models.OpenComponentsDTO{
			RealmID: dto.RealmID, KitID: dto.ID, Components: dto.Components,
			Reason: dto.Reason, Actor: dto.Actor, StartedAt: installedAt,
		})
		return txErr
	}); err != nil {
		return err
	}

	// Периодические задачи от установки — после коммита, best-effort, только
	// для вновь открытых (идемпотентный повтор уже открытого компонент не
	// перезапускает: его в opened нет).
	for _, id := range opened {
		s.startPeriodicOnInstall(ctx, id, dto.RealmID, installedAt)
	}
	return nil
}

// openComponents открывает членство компонентов в комплекте и пишет событие
// журнала на каждый — в переданной транзакции. Один набор правил на два входа:
// AddComponents и Create (стартовый состав нового комплекта).
//
// Возвращает id именно вновь открытых компонентов: уже открытый в этом же
// комплекте компонент пропускается идемпотентно и в список не попадает —
// по нему нельзя запускать install-цепочку второй раз.
func (s *EquipmentService) openComponents(ctx context.Context, tx repository.Tx, dto *models.OpenComponentsDTO) ([]uuid.UUID, error) {
	opID := uuid.New()
	now := dto.StartedAt
	if now.IsZero() {
		now = time.Now()
	}
	actor := models.ActorID(dto.Actor)
	opened := []uuid.UUID{}

	for _, comp := range dto.Components {
		if comp.ComponentID == dto.KitID {
			return nil, models.ErrEquipmentCycle
		}
		item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: comp.ComponentID, RealmID: dto.RealmID})
		if err != nil {
			return nil, fmt.Errorf("failed to get component. error: %w", err)
		}
		// Логический комплект — это про устройства (ноутбук, монитор, мышь),
		// а комплектующие и расходники — про физический состав (parent_id).
		// Оси разные, смешивать их нельзя: проверка одна на оба входа
		// (AddComponents и стартовый состав в Create).
		if item.TypeKind.CanBePart() {
			return nil, models.ErrEquipmentPartInKit
		}
		open, err := s.repo.GetOpenByComponent(ctx, comp.ComponentID)
		if err != nil && !errors.Is(err, models.ErrNotFound) {
			return nil, fmt.Errorf("failed to get open composition. error: %w", err)
		}
		if err == nil {
			if open.KitID == dto.KitID {
				continue
			}
			return nil, models.ErrEquipmentComponentInKit
		}

		// Непересечение интервалов: бизнес-дата нового членства не раньше
		// ended_at предыдущей закрытой записи этого компонента (стык
		// startedAt == endedAt допустим — интервалы [started, ended)).
		// Без проверки бэкдейт нарисовал бы историю с перекрытием, и
		// проверка ended_at > started_at по строке это не ловит.
		lastEnd, err := s.repo.GetLastClosedCompositionEnd(ctx, comp.ComponentID)
		if err != nil {
			return nil, fmt.Errorf("failed to get last composition end. error: %w", err)
		}
		if lastEnd != nil && now.Before(*lastEnd) {
			return nil, models.ErrInvalidInput
		}

		if err := s.repo.OpenComposition(ctx, tx, &models.KitComposition{
			KitID: dto.KitID, ComponentID: comp.ComponentID, StartedAt: now,
			StartedBy: actor, Reason: dto.Reason,
		}); err != nil {
			return nil, fmt.Errorf("failed to open composition. error: %w", err)
		}
		if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
			EquipmentID: dto.KitID, EventType: models.EquipmentEventComponentAdded, OperationID: opID,
			ComponentID: &comp.ComponentID, NewValue: componentJSON(item),
			UserID: actor, Comment: dto.Reason,
		}); err != nil {
			return nil, fmt.Errorf("failed to create event. error: %w", err)
		}
		opened = append(opened, comp.ComponentID)
	}
	return opened, nil
}

// AttachComponents прикрепляет единицы к физическому хосту: компонентам
// проставляется parent_id (установка в устройство/периферию) и в журнал
// оборудования пишется событие component_added. Операция — отдельная от Update
// единицы: событие пишет сервис операции, а не апдейт через PUT.
//
// Компонент, у которого уже есть другой родитель, переносится к новому
// хосту без явного Detach (прежнее поведение молча переписывало parent_id):
// перенос — это «снятие + установка», поэтому после коммита install-цепочка
// отменяется и заводится заново от даты переноса. Уже прикреплённый к этому
// же хосту компонент пропускается идемпотентно (событие повторно не пишется).
func (s *EquipmentService) AttachComponents(ctx context.Context, dto *models.PhysicalComponentOpDTO) error {
	if len(dto.Components) == 0 {
		return models.ErrInvalidInput
	}

	// Бизнес-дата установки: из формы (бэкдейт разрешён — первую задачу
	// планировщик создаст сразу на ближайшем тике, если дата+период уже в
	// прошлом), по умолчанию — момент операции. Будущее запрещено до
	// транзакции, как у даты выдачи.
	installedAt := time.Now()
	if dto.InstalledAt != nil {
		if dto.InstalledAt.After(installedAt) {
			return models.ErrEquipmentInstallDateInFuture
		}
		installedAt = *dto.InstalledAt
	}

	type installedUnit struct {
		id    uuid.UUID
		moved bool
	}
	var installed []installedUnit

	err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		opID := uuid.New()
		actor := models.ActorID(dto.Actor)

		host, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
		if err != nil {
			return fmt.Errorf("failed to get equipment. error: %w", err)
		}
		if host.TypeKind.CanBePart() || host.IsKit {
			return models.ErrEquipmentParentCannotHost
		}

		for _, comp := range dto.Components {
			item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: comp.ComponentID, RealmID: dto.RealmID})
			if err != nil {
				return fmt.Errorf("failed to get component. error: %w", err)
			}
			if !item.TypeKind.CanBePart() {
				return models.ErrEquipmentParentNotPart
			}
			open, err := s.repo.GetOpenByComponent(ctx, comp.ComponentID)
			if err != nil && !errors.Is(err, models.ErrNotFound) {
				return fmt.Errorf("failed to get open composition. error: %w", err)
			}
			if err == nil && open.KitID != dto.ID {
				return models.ErrEquipmentComponentInKit
			}
			if err == nil {
				continue // уже состоит в этом хосте — идемпотентно
			}
			if item.ParentID != nil && *item.ParentID == dto.ID {
				continue // уже прикреплён к этому хосту — идемпотентно
			}
			moved := item.ParentID != nil

			item.ParentID = &dto.ID
			if err := s.setComponentParent(ctx, tx, item, dto.ID); err != nil {
				return err
			}
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: dto.ID, EventType: models.EquipmentEventComponentAdded, OperationID: opID,
				ComponentID: &comp.ComponentID, NewValue: componentJSON(item), UserID: actor, Comment: dto.Reason,
			}); err != nil {
				return fmt.Errorf("failed to create event. error: %w", err)
			}
			installed = append(installed, installedUnit{id: comp.ComponentID, moved: moved})
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Периодические задачи от установки — после коммита, best-effort как при
	// выдаче: сбой не откатывает установку, потерянный старт доводит
	// reconcile-джоба планировщика.
	for _, unit := range installed {
		if unit.moved {
			s.cancelPeriodicOnRemoval(ctx, unit.id, dto.RealmID, true)
		}
		s.startPeriodicOnInstall(ctx, unit.id, dto.RealmID, installedAt)
	}
	return nil
}

// DetachComponents открепляет единицы от физического хоста: компонентам
// проставляется parent_id = NULL (снятие с установки) и в журнал оборудования
// пишется событие component_removed.
func (s *EquipmentService) DetachComponents(ctx context.Context, dto *models.PhysicalComponentOpDTO) error {
	if len(dto.Components) == 0 {
		return models.ErrInvalidInput
	}

	var detached []uuid.UUID
	err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		opID := uuid.New()
		actor := models.ActorID(dto.Actor)

		for _, comp := range dto.Components {
			item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: comp.ComponentID, RealmID: dto.RealmID})
			if err != nil {
				return fmt.Errorf("failed to get component. error: %w", err)
			}
			if item.ParentID == nil || *item.ParentID != dto.ID {
				return models.ErrEquipmentComponentNotAttached
			}

			item.ParentID = nil
			if err := s.setComponentParent(ctx, tx, item, uuid.Nil); err != nil {
				return err
			}
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: dto.ID, EventType: models.EquipmentEventComponentRemoved, OperationID: opID,
				ComponentID: &comp.ComponentID, OldValue: componentRefJSON(comp.ComponentID, item.Name), UserID: actor, Comment: dto.Reason,
			}); err != nil {
				return fmt.Errorf("failed to create event. error: %w", err)
			}
			detached = append(detached, comp.ComponentID)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Отмена install-цепочек — строго после коммита: предикат «всё ещё
	// установлена» внутри сервиса отмены обязан видеть уже отсоединённое
	// состояние (единица могла остаться установленной по другой оси).
	for _, id := range detached {
		s.cancelPeriodicOnRemoval(ctx, id, dto.RealmID, false)
	}
	return nil
}

// startPeriodicOnInstall запускает install-цепочки единицы после коммита
// установки (best-effort): сбой логируется в error_bot, но установку не
// откатывает — потерянный старт доводит reconcile-джоба.
func (s *EquipmentService) startPeriodicOnInstall(ctx context.Context, equipmentID, realmID uuid.UUID, installedAt time.Time) {
	if s.periodicStarter == nil {
		return
	}
	if err := s.periodicStarter.StartPeriodicTasksForInstallation(ctx, equipmentID, realmID, installedAt); err != nil {
		error_bot.BestEffort("failed to start equipment periodic task on install", err, map[string]string{
			"equipment_id": equipmentID.String(),
		})
	}
}

// cancelPeriodicOnRemoval отменяет install-цепочки единицы после коммита
// снятия/переноса (best-effort, см. startPeriodicOnInstall).
func (s *EquipmentService) cancelPeriodicOnRemoval(ctx context.Context, equipmentID, realmID uuid.UUID, force bool) {
	if s.periodicStarter == nil {
		return
	}
	if err := s.periodicStarter.CancelPeriodicTasksOnRemoval(ctx, equipmentID, realmID, force); err != nil {
		error_bot.BestEffort("failed to cancel equipment periodic tasks on removal", err, map[string]string{
			"equipment_id": equipmentID.String(),
		})
	}
}

// setComponentParent меняет только физического родителя единицы: parent_id хоста
// при установке или NULL при снятии. Полный Update здесь не нужен — он делал бы
// лишний SELECT ради модели, которую вызывающий выбрасывает, и перезаписывал бы
// все поля значениями из прочитанной до транзакции единицы.
func (s *EquipmentService) setComponentParent(ctx context.Context, tx repository.Tx, item *models.Equipment, hostID uuid.UUID) error {
	parentID := item.ParentID
	if hostID != uuid.Nil {
		parentID = &hostID
	}
	if err := s.repo.SetParent(ctx, tx, item.RealmID, item.ID, parentID); err != nil {
		return fmt.Errorf("failed to update equipment parent. error: %w", err)
	}
	return nil
}

// RemoveComponents исключает единицы из состава комплекта.
func (s *EquipmentService) RemoveComponents(ctx context.Context, dto *models.KitCompositionOpDTO) error {
	kit, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if !kit.IsKit {
		return models.ErrEquipmentNotKit
	}
	if len(dto.Components) == 0 {
		return models.ErrInvalidInput
	}

	var removed []uuid.UUID
	if err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		opID := uuid.New()
		actorID := models.ActorID(dto.Actor)

		for _, comp := range dto.Components {
			open, err := s.repo.GetOpenByComponent(ctx, comp.ComponentID)
			if err != nil {
				if errors.Is(err, models.ErrNotFound) {
					continue
				}
				return fmt.Errorf("failed to get open composition. error: %w", err)
			}
			if open.KitID != dto.ID {
				return models.ErrEquipmentComponentInKit
			}

			if err := s.repo.CloseOpenByComponent(ctx, tx, comp.ComponentID, actorID, dto.Reason, nil); err != nil {
				return fmt.Errorf("failed to close composition. error: %w", err)
			}
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: dto.ID, EventType: models.EquipmentEventComponentRemoved, OperationID: opID,
				ComponentID: &comp.ComponentID, OldValue: componentRefJSON(comp.ComponentID, open.ComponentName),
				UserID: actorID, Comment: dto.Reason,
			}); err != nil {
				return fmt.Errorf("failed to create event. error: %w", err)
			}
			removed = append(removed, comp.ComponentID)
		}
		return nil
	}); err != nil {
		return err
	}

	// Отмена install-цепочек исключённых — строго после коммита (предикат
	// видит уже закрытое членство).
	for _, id := range removed {
		s.cancelPeriodicOnRemoval(ctx, id, dto.RealmID, false)
	}
	return nil
}

// componentJSON сериализует компонент для old/new_value события.
func componentJSON(eq *models.Equipment) []byte {
	data, err := json.Marshal(actPosition{
		EquipmentID: eq.ID, TypeName: eq.TypeName, Name: eq.Name,
		SerialNumber: eq.SerialNumber, InventoryNumber: eq.InventoryNumber,
	})
	if err != nil {
		return nil
	}
	return data
}

// componentRefJSON — снимок исключаемого компонента. Полного набора полей под рукой
// нет (открытая запись состава знает только имя из compositionSelectBase), но ленте
// истории для подписи этого достаточно — и она не тянет справочник оборудования.
func componentRefJSON(id uuid.UUID, name string) []byte {
	data, err := json.Marshal(map[string]any{"equipmentId": id, "name": name})
	if err != nil {
		return nil
	}
	return data
}
