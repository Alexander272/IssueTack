package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// Delete удаляет единицу оборудования. Потомки (если были) автоматически
// отсоединяются от комплекта (parent_id = NULL).
func (s *EquipmentService) Delete(ctx context.Context, dto *models.DelEquipmentDTO) error {
	if err := s.repo.Delete(ctx, dto); err != nil {
		return fmt.Errorf("failed to delete equipment. error: %w", err)
	}
	// Вложения единицы удалены вместе с ней не будут (entity_id полиморфен, FK
	// нет) — чистим best-effort после успешного удаления строки: сбой очистки
	// не откатывает уже выполненное удаление, только Warn (как в тикетах).
	if s.attachments != nil {
		if err := s.attachments.DeleteByEntity(ctx, nil, "equipment", dto.ID); err != nil {
			logger.Warn("failed to cleanup deleted equipment attachments",
				logger.StringAttr("equipment_id", dto.ID.String()), logger.ErrAttr(err))
		} else {
			s.attachments.RemoveEntityDir("equipment", dto.ID)
		}
	}
	return nil
}

// ensureParentCanBePart проверяет, что единица, у которой задан родитель
// (физический состав, parent_id), относится к типу, допустимому в составе:
// комплектующему или расходнику. Комплекту parent_id не нужен — состав ведётся
// через kit_compositions, поэтому комплект в чужой физический состав не кладётся.
func (s *EquipmentService) ensureParentCanBePart(ctx context.Context, dto *models.EquipmentDTO) error {
	if dto.ParentID == nil {
		return nil
	}
	// Типа нет только у комплекта — он в физический состав не входит.
	if dto.IsKit || dto.TypeID == nil {
		return models.ErrEquipmentParentNotPart
	}
	eqType, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.TypeID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment type. error: %w", err)
	}
	if !eqType.Kind.CanBePart() {
		return models.ErrEquipmentParentNotPart
	}
	return nil
}

// ensureParentCanHost проверяет, что единица, которой назначают родителя
// (физический состав, parent_id), способна содержать состав: только устройство
// или периферия. В комплектующее или расходник физически ничего вложить нельзя,
// а комплект ведёт состав логически — через kit_compositions, не через parent_id.
func (s *EquipmentService) ensureParentCanHost(ctx context.Context, dto *models.EquipmentDTO) error {
	if dto.ParentID == nil {
		return nil
	}
	parent, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *dto.ParentID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get parent equipment. error: %w", err)
	}
	if parent.TypeKind.CanBePart() || parent.IsKit {
		return models.ErrEquipmentParentCannotHost
	}
	return nil
}
