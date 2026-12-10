package mattermost

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
)

// pluginChangeStatusRequest — запрос смены статуса заявки из плагина.
type pluginChangeStatusRequest struct {
	ChannelID string `json:"channelId" binding:"required"`
	UserID    string `json:"userId" binding:"required"`
	BotUserID string `json:"botUserId"`
	Status    string `json:"status" binding:"required"`
}

// handlePluginChangeStatus меняет статус заявки (действия владельца:
// «Подтвердить решение» / «Вернуть в работу» / «Отменить заявку»).
func (h *Handler) handlePluginChangeStatus(c *gin.Context) {
	var req pluginChangeStatusRequest
	if err := utils.BindJSON(c, &req); err != nil {
		response.SendError(c, err)
		return
	}

	scope := models.PluginScope{ChannelID: req.ChannelID, MmUserID: req.UserID, BotUserID: req.BotUserID}
	if err := h.service.PluginChangeStatus(c, scope, c.Param("id"), req.Status); err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, gin.H{"ok": true})
}

func (h *Handler) handlePluginGetComments(c *gin.Context) {
	scope := pluginScope(c)
	if scope.ChannelID == "" || scope.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	ticketID := c.Param("id")

	comments, err := h.service.PluginGetComments(c, scope, ticketID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, comments)
}

func (h *Handler) handlePluginCreateComment(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPluginBodyBytes)

	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			response.SendError(c, models.ErrFileTooLarge)
			return
		}
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	input := &models.PluginCreateCommentInput{
		PluginScope: models.PluginScope{
			ChannelID: c.Request.FormValue("channelId"),
			MmUserID:  c.Request.FormValue("userId"),
			BotUserID: c.Request.FormValue("botUserId"),
		},
		TicketID: c.Param("id"),
		Text:     strings.TrimSpace(c.Request.FormValue("text")),
	}

	if input.ChannelID == "" || input.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	files := c.Request.MultipartForm.File["files"]
	if len(files) > maxPluginFiles {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	for _, fh := range files {
		file, err := fh.Open()
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.Files = append(input.Files, models.PluginFile{
			FileName: fh.Filename,
			FileSize: int64(len(data)),
			MimeType: fh.Header.Get("Content-Type"),
			Content:  bytes.NewReader(data),
		})
	}

	comment, err := h.service.PluginCreateComment(c, input)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, comment)
}

func (h *Handler) handlePluginAttachmentContent(c *gin.Context) {
	scope := pluginScope(c)
	if scope.ChannelID == "" || scope.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	att, reader, err := h.service.PluginGetAttachmentContent(c, scope, c.Param("id"))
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
