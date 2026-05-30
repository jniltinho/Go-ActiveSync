package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleMoveItems processes a MoveItems command.
func (h *Handler) HandleMoveItems(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil || dec == nil {
		return c.NoContent(http.StatusBadRequest)
	}

	var moves []protocol.MoveRequest

	if err := dec.MustStartTag("Moves"); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	for dec.PeekTag() == "Move" {
		_ = dec.MustStartTag("Move")
		var m protocol.MoveRequest
		for dec.PeekTag() != "" {
			switch dec.PeekTag() {
			case "SrcMsgId":
				m.SrcMsgID, _ = dec.ReadStringTag("SrcMsgId")
			case "SrcFldId":
				m.SrcFldID, _ = dec.ReadStringTag("SrcFldId")
			case "DstFldId":
				m.DstFldID, _ = dec.ReadStringTag("DstFldId")
			default:
				tok, _ := dec.Token()
				if tok.Type == wbxml.TokenTypeStartTag {
					_, _ = dec.ReadContent()
					_ = dec.MustEndTag()
				}
			}
		}
		_ = dec.MustEndTag() // Move
		moves = append(moves, m)
	}

	results, err := backend.MoveItems(ctx, moves)
	if err != nil {
		h.logger.Error("MoveItems: backend error", zap.Error(err))
		return c.NoContent(http.StatusInternalServerError)
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Moves")
	for _, r := range results {
		_ = enc.StartTag("Response")
		_ = enc.StringElement("SrcMsgId", r.SrcMsgID)
		_ = enc.StringElement("Status", fmt.Sprintf("%d", r.Status))
		if r.DstMsgID != "" {
			_ = enc.StringElement("DstMsgId", r.DstMsgID)
		}
		enc.EndTag() // Response
	}
	enc.EndTag() // Moves

	return writeWBXML(c, enc)
}
