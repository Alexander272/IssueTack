package licenses

import (
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Вложения лицензии (скан договора, сертификат, переписка с поставщиком)
// живут в общем AttachmentService с entityType=license, но маршруты — здесь,
// под license:read/write/delete, а не под ticket-группами generic-роутов
// /attachments/*: у кладовщика без ticket-прав вложения лицензии иначе были
// бы недоступны. Сервис сам проверяет coarse-право в реалме лицензии.

func registerAttachments(read, write, del *gin.RouterGroup, h *Handler) {
	read.GET("/:id/attachments", h.getLicenseAttachments)
	read.GET("/attachments/content/:id", h.getLicenseAttachmentContent)

	write.POST("/:id/attachments", h.uploadLicenseAttachment)

	del.DELETE("/:id/attachments/:attId", h.deleteLicenseAttachment)
}

func (h *Handler) getLicenseAttachments(c *gin.Context) {
	if h.attachments == nil {
		response.SendError(c, models.ErrPermissionDenied)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	user := utils.GetUser(c)
	if user == nil {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	data, err := h.attachments.GetByEntity(c, &models.EntityAccessDTO{
		EntityType: "license",
		EntityID:   id,
		ActorID:    user.ID,
		Realm:      realmID.String(),
	})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) uploadLicenseAttachment(c *gin.Context) {
	if h.attachments == nil {
		response.SendError(c, models.ErrPermissionDenied)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	user := utils.GetUser(c)
	if user == nil {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	// Лимит тела на парсинге (как в attachments): запас на служебные поля.
	if h.maxSize > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxSize+(64<<10))
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	defer file.Close()

	att, err := h.attachments.Upload(c, nil, &models.UploadAttachmentDTO{
		EntityType: "license",
		EntityID:   id,
		FileName:   header.Filename,
		FileSize:   header.Size,
		MimeType:   header.Header.Get("Content-Type"),
		File:       file,
		UploadedBy: user.ID,
		Realm:      realmID.String(),
	})
	if err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Id: att.ID, Message: "Файл загружен"})
}

func (h *Handler) deleteLicenseAttachment(c *gin.Context) {
	if h.attachments == nil {
		response.SendError(c, models.ErrPermissionDenied)
		return
	}
	attID, err := uuid.Parse(c.Param("attId"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	user := utils.GetUser(c)
	if user == nil {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	if err := h.attachments.Delete(c, nil, &models.DeleteAttachmentDTO{
		ID:      attID,
		ActorID: user.ID,
		Realm:   realmID.String(),
	}); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) getLicenseAttachmentContent(c *gin.Context) {
	if h.attachments == nil {
		response.SendError(c, models.ErrPermissionDenied)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	user := utils.GetUser(c)
	if user == nil {
		return
	}

	att, reader, err := h.attachments.GetContent(c, id, user.ID, utils.GetRealmString(c))
	if err != nil {
		response.SendError(c, err)
		return
	}
	defer reader.Close()

	mimeType := att.MimeType
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(att.FileName))
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}
	size := att.FileSize
	if size == 0 {
		if info, err := os.Stat(att.FilePath); err == nil {
			size = info.Size()
		}
	}

	c.Header("Content-Type", mimeType)
	c.Header("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, att.FileName))
	c.DataFromReader(http.StatusOK, size, mimeType, reader, nil)
}
