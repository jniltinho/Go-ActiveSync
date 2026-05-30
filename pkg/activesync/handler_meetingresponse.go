package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleMeetingResponse processes a MeetingResponse command.
func (h *Handler) HandleMeetingResponse(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil || dec == nil {
		return c.NoContent(http.StatusBadRequest)
	}

	type meetingReq struct {
		RequestID    string
		FolderID     string
		UserResponse protocol.MeetingResponseStatus
	}
	var reqs []meetingReq

	if err := dec.MustStartTag("MeetingResponse"); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	for dec.PeekTag() == "Request" {
		_ = dec.MustStartTag("Request")
		var req meetingReq
		for dec.PeekTag() != "" {
			switch dec.PeekTag() {
			case "RequestId":
				req.RequestID, _ = dec.ReadStringTag("RequestId")
			case "FolderId":
				req.FolderID, _ = dec.ReadStringTag("FolderId")
			case "UserResponse":
				s, _ := dec.ReadStringTag("UserResponse")
				var v int
				fmt.Sscanf(s, "%d", &v)
				req.UserResponse = protocol.MeetingResponseStatus(v)
			default:
				tok, _ := dec.Token()
				if tok.Type == wbxml.TokenTypeStartTag {
					_, _ = dec.ReadContent()
					_ = dec.MustEndTag()
				}
			}
		}
		_ = dec.MustEndTag() // Request
		reqs = append(reqs, req)
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("MeetingResponse")
	for _, req := range reqs {
		calID, err := backend.MeetingResponse(ctx, req.RequestID, req.FolderID, req.UserResponse)
		status := 1
		if err != nil {
			h.logger.Error("MeetingResponse: backend error", zap.Error(err))
			status = 2
		}
		_ = enc.StartTag("Result")
		_ = enc.StringElement("RequestId", req.RequestID)
		_ = enc.StringElement("Status", fmt.Sprintf("%d", status))
		if calID != "" {
			_ = enc.StringElement("CalendarId", calID)
		}
		enc.EndTag() // Result
	}
	enc.EndTag() // MeetingResponse

	return writeWBXML(c, enc)
}
