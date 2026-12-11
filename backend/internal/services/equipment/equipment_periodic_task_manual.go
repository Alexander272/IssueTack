package equipment

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// ManualRunTask запускает периодическую задачу вручную: всегда создаёт заявку
// сейчас. Семантика цепочки:
//   - shift=true — ручной запуск заменяет ближайший плановый: pending считается
//     выполненным сейчас, заявка создаётся сейчас, следующий автоматический
//     старт = now + период;
//   - shift=false — pending остаётся на исходном расписании (при отсутствии pending
//     создаётся новый старт на now + период — цепочка обязана стартовать);
//   - pending нет вообще — создаём старт на now + период и заявку сейчас.
func (s *EquipmentPeriodicTaskService) ManualRunTask(ctx context.Context, dto *models.ManualPeriodicTaskRunDTO, actor *models.Actor) error {
	if actor == nil {
		return models.ErrPermissionDenied
	}

	template, err := s.repo.GetPeriodicTaskTemplateByID(ctx, nil, dto.TemplateID, dto.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get template: %w", err)
	}
	if !template.Enabled {
		return models.ErrNotValid
	}

	eq, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.EquipmentID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment: %w", err)
	}

	now := time.Now().UTC()

	pending, err := s.repo.GetPendingPeriodicTaskInstance(ctx, dto.TemplateID, dto.EquipmentID, dto.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get pending periodic task: %w", err)
	}

	shiftNext := dto.ShiftNext
	pendingFromDB := pending != nil
	if pending == nil {
		// pending нет — первая задача цепочки: старт на now, создаём экземпляр
		// (цепочка обязана стартовать).
		assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, eq.ID)
		if err != nil {
			return fmt.Errorf("failed to get last assignment: %w", err)
		}
		lastAssignmentID := (*uuid.UUID)(nil)
		if assignment != nil {
			lastAssignmentID = &assignment.ID
		}
		pending = &models.EquipmentPeriodicTaskInstance{
			ID:               uuid.New(),
			RealmID:          template.RealmID,
			TemplateID:       template.ID,
			EquipmentID:      eq.ID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      now,
			LastAssignmentID: lastAssignmentID,
			CreatedBy:        &actor.ID,
			StartSource:      models.PeriodicStartManual,
		}
		inserted, err := s.repo.CreatePeriodicTaskInstance(ctx, nil, pending)
		if err != nil {
			return fmt.Errorf("failed to create periodic task instance: %w", err)
		}
		if !inserted {
			// Параллельный старт успел раньше: работаем с его pending.
			existing, err := s.repo.GetPendingPeriodicTaskInstance(ctx, dto.TemplateID, dto.EquipmentID, dto.RealmID)
			if err != nil {
				return fmt.Errorf("failed to get pending periodic task: %w", err)
			}
			if existing != nil {
				pending = existing
				pendingFromDB = true
			}
		}
	}

	// Запуск всегда создаёт заявку сейчас: актор — инициатор ручного запуска.
	// Срок считаем как now + аванс — тем же интервалом «заявка появляется за N
	// дней до срока». Срок «now» сделал бы заявку просроченной сразу после
	// создания, а при N = 0 срок по-прежнему не ставится.
	ticketDTO, err := s.buildTicket(ctx, template, eq, now.AddDate(0, 0, template.CreateAheadDays))
	if err != nil {
		return err
	}
	ticketDTO.Actor = actor
	ticketDTO.CreatorID = actor.ID
	ticketDTO.OwnerID = &actor.ID

	if err := s.createTicket(ctx, ticketDTO); err != nil {
		return fmt.Errorf("failed to create ticket: %w", err)
	}
	if ticketDTO.ID == nil {
		return fmt.Errorf("ticket ID is nil after creation")
	}
	ticketID := *ticketDTO.ID

	// Сдвиг: при shift=true ручной запуск заменяет ближайший плановый — экземпляр
	// считается выполненным сейчас (расписание переписывается на now), поэтому
	// следующий автоматический старт = now + период. При shift=false pending
	// остаётся на исходном расписании.
	if shiftNext && pendingFromDB {
		if err := s.repo.ReschedulePendingInstance(ctx, nil, pending, now); err != nil {
			return fmt.Errorf("failed to reschedule pending periodic task: %w", err)
		}
		pending.ScheduledAt = now
	}

	// Заявка создана — привязываем экземпляр. Следующий старт планируется сразу
	// только в режиме plan (якорь — расписание, не now): в режиме completion он
	// будет создан по дате выполнения заявки.
	planNext := template.BaseMode != models.PeriodicBaseCompletion
	created := *pending
	created.Status = models.TaskInstanceCreated
	created.TicketID = &ticketID
	created.CreatedAt = &now
	var nextAt time.Time
	if planNext {
		nextAt = created.ScheduledAt.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays)
		created.NextScheduledAt = &nextAt
	} else {
		created.NextScheduledAt = nil
	}
	if err := s.repo.UpdatePeriodicTaskInstance(ctx, nil, &created); err != nil {
		return fmt.Errorf("failed to update periodic task instance: %w", err)
	}
	if !planNext {
		return nil
	}

	nextInstance := &models.EquipmentPeriodicTaskInstance{
		ID:               uuid.New(),
		RealmID:          template.RealmID,
		TemplateID:       template.ID,
		EquipmentID:      eq.ID,
		Status:           models.TaskInstancePending,
		ScheduledAt:      nextAt,
		LastAssignmentID: created.LastAssignmentID,
		CreatedBy:        created.CreatedBy,
		// Преемник наследует origin цепочки (у только что созданного ручного
		// pending это manual, у существующего — его исходный источник).
		StartSource: created.StartSource.Normalized(),
	}
	if _, err := s.repo.CreatePeriodicTaskInstance(ctx, nil, nextInstance); err != nil {
		return err
	}
	return nil
}
