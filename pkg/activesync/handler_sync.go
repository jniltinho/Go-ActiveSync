package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleSync processes a Sync command.
// The client sends collection sync keys; the server returns changes.
func (h *Handler) HandleSync(c *echo.Context, backend Backend, deviceState *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil || dec == nil {
		return c.NoContent(http.StatusBadRequest)
	}

	type clientAdd struct {
		ClientID string
		Data     map[string]string
	}
	type clientModify struct {
		ServerID string
		Data     map[string]string
	}
	type clientDelete struct {
		ServerID string
	}
	type collectionReq struct {
		FolderID   string
		SyncKey    string
		WindowSize int
		Options    SyncOptions
		GetChanges bool
		Adds       []clientAdd
		Modifies   []clientModify
		Deletes    []clientDelete
	}

	var collections []collectionReq

	// Parse <Sync><Collections>...</Collections></Sync>
	if err := dec.MustStartTag("Synchronize"); err != nil {
		h.logger.Warn("Sync: missing Synchronize tag", zap.Error(err))
		return c.NoContent(http.StatusBadRequest)
	}

	for dec.PeekTag() != "" && dec.PeekTag() != "" {
		tag := dec.PeekTag()
		if tag == "Folders" {
			if err := dec.MustStartTag("Folders"); err != nil {
				break
			}
			for dec.PeekTag() == "Folder" {
				if err := dec.MustStartTag("Folder"); err != nil {
					break
				}
				var col collectionReq
				col.WindowSize = 100 // default
				for dec.PeekTag() != "" {
					inner := dec.PeekTag()
					switch inner {
					case "SyncKey":
						col.SyncKey, _ = dec.ReadStringTag("SyncKey")
					case "FolderId":
						col.FolderID, _ = dec.ReadStringTag("FolderId")
					case "GetChanges":
						col.GetChanges = true
						_ = dec.MustStartTag("GetChanges")
						_ = dec.MustEndTag()
					case "WindowSize":
						s, _ := dec.ReadStringTag("WindowSize")
						fmt.Sscanf(s, "%d", &col.WindowSize)
					default:
						// Skip unknown tags
						tok, _ := dec.Token()
						if tok.Type == wbxml.TokenTypeStartTag {
							_ = dec.MustEndTag()
						}
					}
				}
				_ = dec.MustEndTag() // Folder
				collections = append(collections, col)
			}
			_ = dec.MustEndTag() // Folders
		} else {
			// Skip other top-level tags (DeletesAsMoves, WindowSize, etc.)
			tok, _ := dec.Token()
			if tok.Type == wbxml.TokenTypeStartTag {
				_, _ = dec.ReadContent()
				_ = dec.MustEndTag()
			}
		}
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Synchronize")
	_ = enc.StartTag("Folders")

	for _, col := range collections {
		newKey, err := GenerateSyncKey()
		if err != nil {
			newKey = col.SyncKey
		}

		_ = enc.StartTag("Folder")
		_ = enc.StringElement("SyncKey", newKey)
		_ = enc.StringElement("FolderId", col.FolderID)
		_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.SyncSuccess))

		// Fetch changes from backend
		opts := col.Options
		if opts.WindowSize == 0 {
			opts.WindowSize = col.WindowSize
		}
		_, changes, backendErr := backend.GetChanges(ctx, col.FolderID, col.SyncKey, &opts)
		if backendErr != nil {
			h.logger.Error("Sync: GetChanges", zap.Error(backendErr), zap.String("folder", col.FolderID))
		}

		if len(changes) > 0 {
			_ = enc.StartTag("Perform")
			for _, ch := range changes {
				switch ch.Type {
				case protocol.ChangeAdd:
					_ = enc.StartTag("Add")
					_ = enc.StringElement("ServerEntryId", ch.ServerID)
					_ = enc.StartTag("Data")
					encodeItemData(enc, ch.Data)
					enc.EndTag() // Data
					enc.EndTag() // Add
				case protocol.ChangeModify:
					_ = enc.StartTag("Modify")
					_ = enc.StringElement("ServerEntryId", ch.ServerID)
					_ = enc.StartTag("Data")
					encodeItemData(enc, ch.Data)
					enc.EndTag() // Data
					enc.EndTag() // Modify
				case protocol.ChangeDelete:
					_ = enc.StartTag("Remove")
					_ = enc.StringElement("ServerEntryId", ch.ServerID)
					enc.EndTag() // Remove
				}
			}
			enc.EndTag() // Perform
		}

		enc.EndTag() // Folder

		deviceState.SetSyncKey(col.FolderID, newKey)
	}

	enc.EndTag() // Folders
	enc.EndTag() // Synchronize

	if err := h.deviceStore.Save(deviceState); err != nil {
		h.logger.Warn("Sync: failed to save device state", zap.Error(err))
	}

	return writeWBXML(c, enc)
}

// encodeItemData writes item fields into the WBXML stream.
// For a full implementation, this would marshal Email/Contact/Calendar/Task structs.
func encodeItemData(enc *wbxml.Encoder, data any) {
	switch v := data.(type) {
	case *protocol.EmailItem:
		_ = enc.StringElement("Subject", v.Subject)
		_ = enc.StringElement("From", v.From)
		_ = enc.StringElement("To", v.To)
		if v.Read {
			_ = enc.StringElement("Read", "1")
		} else {
			_ = enc.StringElement("Read", "0")
		}
	case *protocol.ContactItem:
		_ = enc.StringElement("FirstName", v.FirstName)
		_ = enc.StringElement("LastName", v.LastName)
		_ = enc.StringElement("Email1Address", v.Email1Address)
		_ = enc.StringElement("CompanyName", v.CompanyName)
	case *protocol.CalendarItem:
		_ = enc.StringElement("Subject", v.Subject)
		_ = enc.StringElement("UID", v.UID)
	case *protocol.TaskItem:
		_ = enc.StringElement("Subject", v.Subject)
	}
}
