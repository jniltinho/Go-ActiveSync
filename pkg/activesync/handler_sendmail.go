package activesync

import (
	"fmt"
	"io"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleSendMail processes a SendMail command.
// The request body contains raw MIME data (not WBXML).
func (h *Handler) HandleSendMail(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	mime, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	saveInSent := c.QueryParam("SaveInSentItems") != "0"

	if err := backend.SendMail(ctx, mime, saveInSent); err != nil {
		h.logger.Error("SendMail: backend error", zap.Error(err))
		enc := wbxml.NewEncoder(nil)
		_ = enc.StartTag("SendMail")
		_ = enc.StringElement("Status", "2") // protocol error
		enc.EndTag()
		return writeWBXML(c, enc)
	}

	// Success response is empty 200
	c.Response().Header().Set("Content-Type", wbxmlContentType)
	return c.NoContent(http.StatusOK)
}

// HandleSmartForward processes a SmartForward command.
func (h *Handler) HandleSmartForward(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	mime, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	itemID := c.QueryParam("ItemId")
	folderID := c.QueryParam("CollectionId")

	if err := backend.SmartForward(ctx, itemID, folderID, mime); err != nil {
		h.logger.Error("SmartForward: backend error", zap.Error(err))
		return c.String(http.StatusInternalServerError, fmt.Sprintf("SmartForward failed: %v", err))
	}

	return c.NoContent(http.StatusOK)
}

// HandleSmartReply processes a SmartReply command.
func (h *Handler) HandleSmartReply(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	mime, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	itemID := c.QueryParam("ItemId")
	folderID := c.QueryParam("CollectionId")

	if err := backend.SmartReply(ctx, itemID, folderID, mime); err != nil {
		h.logger.Error("SmartReply: backend error", zap.Error(err))
		return c.String(http.StatusInternalServerError, fmt.Sprintf("SmartReply failed: %v", err))
	}

	return c.NoContent(http.StatusOK)
}
