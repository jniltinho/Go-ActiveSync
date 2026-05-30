package activesync

import (
	"fmt"
	"net/http"
	"time"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

type pingFolder struct {
	ID    string
	Class string
}

// HandlePing processes a Ping command (long-poll for server-side changes).
// The server holds the connection open until changes arrive or the heartbeat
// interval expires.
func (h *Handler) HandlePing(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	heartbeat := h.opts.MaxPingInterval
	var folders []pingFolder

	if dec != nil {
		if err := dec.MustStartTag("Ping"); err == nil {
			for dec.PeekTag() != "" {
				switch dec.PeekTag() {
				case "HeartbeatInterval":
					s, _ := dec.ReadStringTag("HeartbeatInterval")
					fmt.Sscanf(s, "%d", &heartbeat)
					if heartbeat > h.opts.MaxPingInterval {
						heartbeat = h.opts.MaxPingInterval
					}
					if heartbeat < h.opts.MinPingInterval {
						heartbeat = h.opts.MinPingInterval
					}
				case "Folders":
					_ = dec.MustStartTag("Folders")
					for dec.PeekTag() == "Folder" {
						_ = dec.MustStartTag("Folder")
						var f pingFolder
						for dec.PeekTag() != "" {
							switch dec.PeekTag() {
							case "Id":
								f.ID, _ = dec.ReadStringTag("Id")
							case "Class":
								f.Class, _ = dec.ReadStringTag("Class")
							default:
								tok, _ := dec.Token()
								if tok.Type == wbxml.TokenTypeStartTag {
									_ = dec.MustEndTag()
								}
							}
						}
						_ = dec.MustEndTag() // Folder
						if f.ID != "" {
							folders = append(folders, f)
						}
					}
					_ = dec.MustEndTag() // Folders
				default:
					tok, _ := dec.Token()
					if tok.Type == wbxml.TokenTypeStartTag {
						_, _ = dec.ReadContent()
						_ = dec.MustEndTag()
					}
				}
			}
		}
	}

	if len(folders) == 0 {
		return writePingResponse(c, protocol.PingMissingFolders, nil)
	}

	// Long-poll: check for changes every 5 seconds until heartbeat expires
	deadline := time.Now().Add(time.Duration(heartbeat) * time.Second)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-ticker.C:
			var changedFolders []string
			for _, f := range folders {
				count, err := backend.GetItemCount(ctx, f.ID, "ping")
				if err != nil {
					h.logger.Warn("Ping: GetItemCount error", zap.Error(err), zap.String("folder", f.ID))
					continue
				}
				if count > 0 {
					changedFolders = append(changedFolders, f.ID)
				}
			}
			if len(changedFolders) > 0 {
				return writePingResponse(c, protocol.PingChanges, changedFolders)
			}
			if time.Now().After(deadline) {
				return writePingResponse(c, protocol.PingNoChanges, nil)
			}
		}
	}
}

func writePingResponse(c *echo.Context, status protocol.PingStatus, changedFolders []string) error {
	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Ping")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", status))
	if len(changedFolders) > 0 {
		_ = enc.StartTag("Folders")
		for _, fid := range changedFolders {
			_ = enc.StringElement("Folder", fid)
		}
		enc.EndTag() // Folders
	}
	enc.EndTag() // Ping
	return writeWBXML(c, enc)
}
