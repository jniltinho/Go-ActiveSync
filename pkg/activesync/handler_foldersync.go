package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleFolderSync processes a FolderSync command.
// The client sends its current folder sync key; the server returns any changes
// to the folder hierarchy since that key.
func (h *Handler) HandleFolderSync(c *echo.Context, backend Backend, deviceState *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	// Parse <FolderSync><SyncKey>...</SyncKey></FolderSync>
	syncKey := "0"
	if dec != nil {
		if err := dec.MustStartTag("FolderSync"); err != nil {
			h.logger.Warn("FolderSync: parse error", zap.Error(err))
			return c.NoContent(http.StatusBadRequest)
		}
		if dec.PeekTag() == "SyncKey" {
			syncKey, err = dec.ReadStringTag("SyncKey")
			if err != nil {
				return c.NoContent(http.StatusBadRequest)
			}
		}
	}

	// Get current folder list from backend
	folders, err := backend.GetFolderList(ctx)
	if err != nil {
		h.logger.Error("FolderSync: GetFolderList", zap.Error(err))
		return writeFolderSyncError(c, protocol.FolderSyncUnknownError)
	}

	// Generate new sync key
	newKey, err := GenerateSyncKey()
	if err != nil {
		return writeFolderSyncError(c, protocol.FolderSyncUnknownError)
	}

	// Build response
	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("FolderSync")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.FolderSyncSuccess))
	_ = enc.StringElement("SyncKey", newKey)

	if syncKey == "0" {
		// Full sync: send all folders as Add
		_ = enc.StartTag("Changes")
		_ = enc.StringElement("Count", fmt.Sprintf("%d", len(folders)))
		for _, f := range folders {
			_ = enc.StartTag("Add")
			_ = enc.StringElement("ServerEntryId", f.ServerID)
			_ = enc.StringElement("ParentId", f.ParentID)
			_ = enc.StringElement("DisplayName", f.DisplayName)
			_ = enc.StringElement("Type", fmt.Sprintf("%d", f.Type))
			enc.EndTag() // Add
		}
		enc.EndTag() // Changes
	} else {
		// Delta sync: for now return empty changes (full implementation requires state diff)
		_ = enc.StartTag("Changes")
		_ = enc.StringElement("Count", "0")
		enc.EndTag() // Changes
	}
	enc.EndTag() // FolderSync

	// Update device state
	deviceState.FolderSyncKey = newKey
	if err := h.deviceStore.Save(deviceState); err != nil {
		h.logger.Warn("FolderSync: failed to save device state", zap.Error(err))
	}

	return writeWBXML(c, enc)
}

func writeFolderSyncError(c *echo.Context, status protocol.FolderSyncStatus) error {
	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("FolderSync")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", status))
	enc.EndTag()
	return writeWBXML(c, enc)
}
