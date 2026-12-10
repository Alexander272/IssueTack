package tickets

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

func sameRealm(a, b *models.Ticket) bool {
	if a.RealmID == nil || b.RealmID == nil {
		return a.RealmID == nil && b.RealmID == nil
	}
	return *a.RealmID == *b.RealmID
}

// GetDuplicates отдаёт дубли основной заявки. Рекурсивный обход тут тот же, что
// при связывании: он ограничен глубиной duplicateChainLimit и не зацикливается.
// Каждая найденная заявка дополнительно проходит CheckAccessOnTicket — список
// не должен раскрывать дубли, которые актору не положено видеть.
func (s *TicketService) GetDuplicates(ctx context.Context, dto *models.GetDuplicatesDTO) ([]*models.DuplicateRef, error) {
	if dto == nil || dto.Actor == nil {
		return nil, models.ErrInvalidInput
	}

	primary, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
	if err != nil {
		return nil, err
	}
	if err := s.access.CheckAccessOnTicket(ctx, primary, dto.Actor.ID, string(access.Read)); err != nil {
		return nil, err
	}

	ids, err := s.repo.GetDuplicateDescendants(ctx, nil, []uuid.UUID{primary.ID})
	if err != nil {
		return nil, err
	}

	// Дубли всегда closed, поэтому статус в карточке бесполезен. А объём
	// комментариев и вложений — наоборот, показывает, что там обсуждалось.
	activity, err := s.repo.CountDuplicateActivity(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to count duplicate activity: %w", err)
	}

	refs := make([]*models.DuplicateRef, 0, len(ids))
	for _, id := range ids {
		if id == primary.ID {
			continue
		}
		ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: id})
		if err != nil {
			return nil, fmt.Errorf("failed to load duplicate %s: %w", id, err)
		}
		if err := s.access.CheckAccessOnTicket(ctx, ticket, dto.Actor.ID, string(access.Read)); err != nil {
			if errors.Is(err, models.ErrPermissionDenied) {
				continue
			}
			return nil, err
		}
		canUnlink, err := s.canUnlinkDuplicate(ctx, ticket, primary, dto.Actor.ID)
		if err != nil {
			return nil, err
		}
		counts := activity[ticket.ID]
		refs = append(refs, &models.DuplicateRef{
			ID:               ticket.ID,
			TicketNumber:     ticket.TicketNumber,
			Title:            ticket.Title,
			CreatorName:      duplicateUserLabel(&ticket.Creator),
			AssigneeName:     duplicateUserLabel(ticket.Assignee),
			CommentsCount:    counts.Comments,
			AttachmentsCount: counts.Attachments,
			CreatedAt:        ticket.CreatedAt,
			CanUnlink:        canUnlink,
		})
	}

	sort.Slice(refs, func(i, j int) bool {
		if refs[i].TicketNumber != nil && refs[j].TicketNumber != nil && *refs[i].TicketNumber != *refs[j].TicketNumber {
			return *refs[i].TicketNumber < *refs[j].TicketNumber
		}
		if refs[i].TicketNumber != nil && refs[j].TicketNumber == nil {
			return true
		}
		if refs[i].TicketNumber == nil && refs[j].TicketNumber != nil {
			return false
		}
		return refs[i].Title < refs[j].Title
	})

	return refs, nil
}
