package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleGetItemEstimate processes a GetItemEstimate command.
// Returns the estimated number of items to sync for each requested collection.
func (h *Handler) HandleGetItemEstimate(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil || dec == nil {
		return c.NoContent(http.StatusBadRequest)
	}

	type folderReq struct {
		FolderID string
		SyncKey  string
	}
	var folders []folderReq

	if err := dec.MustStartTag("GetItemEstimate"); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := dec.MustStartTag("Folders"); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	for dec.PeekTag() == "Folder" {
		_ = dec.MustStartTag("Folder")
		var f folderReq
		for dec.PeekTag() != "" {
			switch dec.PeekTag() {
			case "FolderId":
				f.FolderID, _ = dec.ReadStringTag("FolderId")
			case "SyncKey":
				f.SyncKey, _ = dec.ReadStringTag("SyncKey")
			default:
				tok, _ := dec.Token()
				if tok.Type == wbxml.TokenTypeStartTag {
					_, _ = dec.ReadContent()
					_ = dec.MustEndTag()
				}
			}
		}
		_ = dec.MustEndTag() // Folder
		if f.FolderID != "" {
			folders = append(folders, f)
		}
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("GetItemEstimate")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.GetItemEstimateSuccess))

	for _, f := range folders {
		count, err := backend.GetItemCount(ctx, f.FolderID, f.SyncKey)
		if err != nil {
			h.logger.Warn("GetItemEstimate: GetItemCount", zap.Error(err), zap.String("folder", f.FolderID))
			count = 0
		}
		_ = enc.StartTag("Response")
		_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.GetItemEstimateSuccess))
		_ = enc.StartTag("Folder")
		_ = enc.StringElement("FolderId", f.FolderID)
		_ = enc.StringElement("Estimate", fmt.Sprintf("%d", count))
		enc.EndTag() // Folder
		enc.EndTag() // Response
	}
	enc.EndTag() // GetItemEstimate

	return writeWBXML(c, enc)
}
