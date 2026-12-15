package licenses

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// ProcessExpiring — авто-задачи на продление: для каждой лицензии из окна
// настроек своего реалма создаётся заявка «Обновить лицензию…». Дедуп —
// строка журнала цикла (source='auto', частичный уникальный индекс): одна
// авто-задача на пару (лицензия, expires_at); закрытие задачи без продления
// новую авто-задачу не порождает (вариант A), продление сдвигает expires_at
// и открывает новый цикл.
func (s *LicenseService) ProcessExpiring(ctx context.Context) error {
	if s.repo == nil || s.tickets == nil {
		return nil
	}
	items, err := s.repo.GetExpiringLicenses(ctx)
	if err != nil {
		return fmt.Errorf("failed to get expiring licenses. error: %w", err)
	}
	for _, item := range items {
		if err := s.createAutoRenewal(ctx, item); err != nil {
			error_bot.BestEffort("failed to create license renewal ticket", err, map[string]string{
				"license_id": item.LicenseID.String(),
				"realm_id":   item.RealmID.String(),
			})
		}
	}
	return nil
}

func (s *LicenseService) createAutoRenewal(ctx context.Context, item *models.LicenseExpiring) error {
	settings := item.Settings
	if settings == nil || !settings.Enabled || settings.CategoryID == nil || settings.CreatedBy == nil {
		// Без автора правила заявку создавать некому (как у периодических
		// шаблонов без CreatedBy): пропускаем, задача повторится при
		// следующем прогоне уже с настроенным правилом.
		return nil
	}
	expiresAt := item.ExpiresAt.Format("2006-01-02")

	task := &models.LicenseRenewalTask{
		ID:        uuid.New(),
		RealmID:   item.RealmID,
		LicenseID: item.LicenseID,
		ExpiresAt: expiresAt,
		Source:    models.LicenseRenewalAuto,
		CreatedBy: settings.CreatedBy,
	}
	// Строка цикла пишется до заявки: уникальный индекс решает гонку
	// параллельных прогонов, проигравший просто пропускает лицензию.
	inserted, err := s.repo.CreateRenewalTask(ctx, nil, task)
	if err != nil {
		return err
	}
	if !inserted {
		return nil
	}

	ticketDTO, err := s.buildRenewalTicket(ctx, renewalSubject{
		licenseID:  item.LicenseID,
		realmID:    item.RealmID,
		name:       item.Name,
		vendor:     item.Vendor,
		siteID:     item.SiteID,
		siteName:   item.SiteName,
		totalSeats: item.TotalSeats,
		usedSeats:  item.UsedSeats,
		expiresAt:  item.ExpiresAt,
	}, settings, *settings.CreatedBy)
	if err != nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return err
	}
	if err := s.createTicket(ctx, ticketDTO); err != nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return err
	}
	if ticketDTO.ID == nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return fmt.Errorf("ticket ID is nil after creation")
	}
	return s.repo.SetRenewalTaskTicket(ctx, nil, task.ID, *ticketDTO.ID)
}

// ManualRun создаёт задачу на продление вручную из карточки лицензии —
// по аналогии с «Запустить сейчас» у периодических задач оборудования:
// заявку создаёт нажавший, окно days_before не применяется, но открытой
// задачи продления быть не должно и настройки реалма должны быть включены
// (нужны категория/приоритет/тексты).
// Цикл при этом не «потребляется» для авто-джоба жёстко: строка manual не
// блокирует авто-строку, но открытая заявка блокирует и то и другое.
func (s *LicenseService) ManualRun(ctx context.Context, dto *models.ManualLicenseRenewalDTO) error {
	if dto.Actor == nil {
		return models.ErrPermissionDenied
	}
	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: dto.LicenseID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get license. error: %w", err)
	}
	if license.ExpiresAt == nil || *license.ExpiresAt == "" || !license.RenewalTaskEnabled {
		return models.ErrInvalidInput
	}
	settings, err := s.repo.GetTaskSettings(ctx, dto.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get license task settings. error: %w", err)
	}
	if settings == nil || !settings.Enabled || settings.CategoryID == nil {
		return models.ErrLicenseTaskNotConfigured
	}
	open, err := s.repo.HasOpenRenewalTask(ctx, dto.LicenseID)
	if err != nil {
		return fmt.Errorf("failed to check open renewal task. error: %w", err)
	}
	if open {
		return models.ErrLicenseRenewalOpen
	}

	expiresAt, err := time.Parse("2006-01-02", *license.ExpiresAt)
	if err != nil {
		return models.ErrInvalidInput
	}
	task := &models.LicenseRenewalTask{
		ID:        uuid.New(),
		RealmID:   dto.RealmID,
		LicenseID: dto.LicenseID,
		ExpiresAt: *license.ExpiresAt,
		Source:    models.LicenseRenewalManual,
		CreatedBy: &dto.Actor.ID,
	}
	if _, err := s.repo.CreateRenewalTask(ctx, nil, task); err != nil {
		return err
	}

	ticketDTO, err := s.buildRenewalTicket(ctx, renewalSubject{
		licenseID:  license.ID,
		realmID:    license.RealmID,
		name:       license.Name,
		vendor:     license.Vendor,
		siteID:     license.SiteID,
		siteName:   license.SiteName,
		totalSeats: license.TotalSeats,
		usedSeats:  license.UsedSeats,
		expiresAt:  expiresAt,
	}, settings, dto.Actor.ID)
	if err != nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return err
	}
	// Инициатор ручного запуска — автор заявки (как ManualRunTask оборудования).
	ticketDTO.Actor = dto.Actor
	if err := s.createTicket(ctx, ticketDTO); err != nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return err
	}
	if ticketDTO.ID == nil {
		_ = s.repo.DeleteRenewalTask(ctx, nil, task.ID)
		return fmt.Errorf("ticket ID is nil after creation")
	}
	return s.repo.SetRenewalTaskTicket(ctx, nil, task.ID, *ticketDTO.ID)
}

func (s *LicenseService) GetRenewalTasks(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseRenewalTask, error) {
	data, err := s.repo.GetRenewalTasks(ctx, realmID, licenseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license renewal tasks. error: %w", err)
	}
	return data, nil
}

type renewalSubject struct {
	licenseID  uuid.UUID
	realmID    uuid.UUID
	name       string
	vendor     string
	siteID     *uuid.UUID
	siteName   string
	totalSeats int
	usedSeats  int
	expiresAt  time.Time
}

// buildRenewalTicket собирает заявку на продление. Исполнитель не задаётся:
// его подставит autoAssign группы категории (принятое решение — без
// персонального ответственного в карточке). Срок заявки — дата истечения
// лицензии: просроченная фаза обычных напоминаний начинается в этот день.
func (s *LicenseService) buildRenewalTicket(ctx context.Context, subject renewalSubject, settings *models.LicenseTaskSettings, authorID uuid.UUID) (*models.TicketDTO, error) {
	category, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: *settings.CategoryID, RealmID: settings.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get category. error: %w", err)
	}
	if category.GroupID == uuid.Nil {
		return nil, fmt.Errorf("license task category %s has no group", category.ID)
	}

	holders := s.openHoldersLabel(ctx, subject.realmID, subject.licenseID)

	expiresLabel := subject.expiresAt.Format("02.01.2006")
	siteLabel := subject.siteName
	if siteLabel == "" {
		siteLabel = "не указана"
	}
	seatsLabel := fmt.Sprintf("занято мест: %d", subject.usedSeats)
	if subject.totalSeats > 0 {
		seatsLabel += fmt.Sprintf(" из %d", subject.totalSeats)
	}

	title := settings.Title
	if title == "" {
		title = fmt.Sprintf("Обновить лицензию: %s", subject.name)
	} else {
		title = fillRenewalTemplate(title, subject, settings, expiresLabel, siteLabel, holders)
	}
	description := settings.Description
	if description == "" {
		// Без пользовательского шаблона список держателей дописываем сами;
		// в шаблоне это делает токен {holders} — куда поставили, там и есть.
		description = fmt.Sprintf("Лицензия «%s» не будет продлена автоматически.\nСрок действия до: %s\nПлощадка: %s\n%s.",
			subject.name, expiresLabel, siteLabel, seatsLabel)
		if holders != "" {
			description += "\nВыдана: " + holders + "."
		}
		description += "\nПосле продления обновите дату окончания в карточке лицензии."
	} else {
		description = fillRenewalTemplate(description, subject, settings, expiresLabel, siteLabel, holders)
	}
	if subject.vendor != "" && settings.Title == "" {
		title += fmt.Sprintf(" (%s)", subject.vendor)
	}

	priority := models.Priority(settings.Priority)
	if !priority.IsValid() {
		priority = ""
	}

	var siteID uuid.UUID
	if subject.siteID != nil {
		siteID = *subject.siteID
	}
	due := subject.expiresAt.UTC()

	return &models.TicketDTO{
		Actor: &models.Actor{
			ID:   authorID,
			Name: s.authorName(ctx, authorID),
		},
		RealmID:     &subject.realmID,
		Title:       title,
		Description: description,
		Status:      models.StatusOpen,
		Priority:    priority,
		CategoryID:  *settings.CategoryID,
		GroupID:     &category.GroupID,
		OwnerID:     &authorID,
		CreatorID:   authorID,
		SiteID:      siteID,
		LicenseID:   &subject.licenseID,
		DueDate:     &due,
	}, nil
}

// fillRenewalTemplate подставляет плейсхолдеры настроек в заголовок/текст:
// {license} {vendor} {expiresAt} {site} {seats} {daysLeft} {holders}.
// {holders} — список открытых держателей через запятую (пусто, если их нет);
// подставляется только где стоит в шаблоне — сам не дописывается.
func fillRenewalTemplate(text string, subject renewalSubject, settings *models.LicenseTaskSettings, expiresLabel, siteLabel, holders string) string {
	seats := fmt.Sprintf("%d", subject.usedSeats)
	if subject.totalSeats > 0 {
		seats = fmt.Sprintf("%d/%d", subject.usedSeats, subject.totalSeats)
	}
	replacer := strings.NewReplacer(
		"{license}", subject.name,
		"{vendor}", subject.vendor,
		"{expiresAt}", expiresLabel,
		"{site}", siteLabel,
		"{seats}", seats,
		"{daysLeft}", fmt.Sprintf("%d", settings.DaysBefore),
		"{holders}", holders,
	)
	return replacer.Replace(text)
}

// openHoldersLabel — список текущих держателей мест для описания заявки
// (best-effort: сбой не должен ронять создание задачи).
func (s *LicenseService) openHoldersLabel(ctx context.Context, realmID, licenseID uuid.UUID) string {
	assignments, err := s.repo.GetAssignments(ctx, realmID, licenseID)
	if err != nil {
		return ""
	}
	labels := []string{}
	for _, a := range assignments {
		if a.ReturnedAt != nil {
			continue
		}
		label := a.HolderFullName
		if label == "" {
			label = a.HolderName
		}
		if label == "" {
			label = a.EquipmentName
		}
		if label == "" {
			continue
		}
		if a.Seats > 1 {
			label = fmt.Sprintf("%s (%d мест)", label, a.Seats)
		}
		labels = append(labels, label)
		if len(labels) >= 10 {
			break
		}
	}
	return strings.Join(labels, ", ")
}

// createTicket создаёт заявку; отказ по сроку от TicketService (автор не
// вправе его ставить) не роняет задачу — повторяем без срока, как у
// периодических задач оборудования.
func (s *LicenseService) createTicket(ctx context.Context, dto *models.TicketDTO) error {
	err := s.tickets.Create(ctx, dto)
	if err == nil || dto.DueDate == nil || !errors.Is(err, models.ErrPermissionDenied) {
		return err
	}
	logger.Warn("license renewal ticket due date denied, creating without due date",
		logger.StringAttr("license_id", dto.LicenseID.String()),
		logger.ErrAttr(err),
	)
	dto.DueDate = nil
	return s.tickets.Create(ctx, dto)
}

func (s *LicenseService) authorName(ctx context.Context, userID uuid.UUID) string {
	if s.users == nil {
		return ""
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil || user == nil {
		return ""
	}
	name := models.PersonName(user.LastName, user.FirstName)
	if user.Username != "" {
		if name == "" {
			return user.Username
		}
		name = fmt.Sprintf("%s (%s)", name, user.Username)
	}
	return name
}
