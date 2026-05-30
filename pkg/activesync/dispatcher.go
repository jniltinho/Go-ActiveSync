package activesync

import (
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// Dispatcher routes ActiveSync POST requests to the correct handler.
type Dispatcher struct {
	handler *Handler
}

// NewDispatcher creates a Dispatcher from a Handler.
func NewDispatcher(h *Handler) *Dispatcher {
	return &Dispatcher{handler: h}
}

// HandleActiveSyncPost is the main Echo handler for POST /Microsoft-Server-ActiveSync.
func (d *Dispatcher) HandleActiveSyncPost(c *echo.Context) error {
	h := d.handler

	params := parseRequestParams(c)
	if params.Cmd == protocol.CmdUnknown {
		return c.String(http.StatusBadRequest, "Unknown command")
	}

	// Authenticate via backend
	username, domain, password := getCredentials(c)
	if username == "" {
		c.Response().Header().Set("WWW-Authenticate", `Basic realm="ActiveSync"`)
		return c.NoContent(http.StatusUnauthorized)
	}

	backend := h.backendFactory()
	ctx := c.Request().Context()

	if !backend.Logon(ctx, username, domain, password) {
		h.logger.Warn("auth failed", zap.String("user", username))
		return c.NoContent(http.StatusUnauthorized)
	}
	defer func() {
		if err := backend.Logoff(ctx); err != nil {
			h.logger.Warn("Logoff error", zap.Error(err))
		}
	}()

	if err := backend.Setup(ctx, username, ""); err != nil {
		h.logger.Error("Setup failed", zap.Error(err))
		return c.NoContent(http.StatusInternalServerError)
	}

	// Get or create device state
	deviceState := h.deviceStore.Get(params.DeviceID, params.DeviceType, username)

	// Set common response headers
	c.Response().Header().Set("MS-Server-ActiveSync", protocol.ServerHeader)

	return d.dispatch(c, params.Cmd, backend, deviceState)
}

// HandleOptions handles HTTP OPTIONS requests (capability discovery).
func (d *Dispatcher) HandleOptions(c *echo.Context) error {
	c.Response().Header().Set("MS-Server-ActiveSync", protocol.ServerHeader)
	c.Response().Header().Set("MS-ASProtocolVersions", protocol.SupportedVersions)
	c.Response().Header().Set("MS-ASProtocolCommands", protocol.SupportedCommands)
	c.Response().Header().Set("X-AspNet-Version", "4.0.30319")
	return c.NoContent(http.StatusOK)
}

func (d *Dispatcher) dispatch(
	c *echo.Context,
	cmd protocol.CommandCode,
	backend Backend,
	device *DeviceState,
) error {
	h := d.handler
	switch cmd {
	case protocol.CmdFolderSync:
		return h.HandleFolderSync(c, backend, device)
	case protocol.CmdSync:
		return h.HandleSync(c, backend, device)
	case protocol.CmdPing:
		return h.HandlePing(c, backend, device)
	case protocol.CmdGetItemEstimate:
		return h.HandleGetItemEstimate(c, backend, device)
	case protocol.CmdProvision:
		return h.HandleProvision(c, backend, device)
	case protocol.CmdSendMail:
		return h.HandleSendMail(c, backend, device)
	case protocol.CmdSmartForward:
		return h.HandleSmartForward(c, backend, device)
	case protocol.CmdSmartReply:
		return h.HandleSmartReply(c, backend, device)
	case protocol.CmdMoveItems:
		return h.HandleMoveItems(c, backend, device)
	case protocol.CmdMeetingResponse:
		return h.HandleMeetingResponse(c, backend, device)
	case protocol.CmdSearch:
		return h.HandleSearch(c, backend, device)
	case protocol.CmdSettings:
		return h.HandleSettings(c, backend, device)
	default:
		h.logger.Warn("unhandled command", zap.String("cmd", cmd.String()))
		return c.String(http.StatusNotImplemented, "Command not implemented: "+cmd.String())
	}
}

// getCredentials retrieves Basic Auth credentials stored in Echo context.
func getCredentials(c *echo.Context) (username, domain, password string) {
	username, _ = c.Get("as_username").(string)
	domain, _ = c.Get("as_domain").(string)
	password, _ = c.Get("as_password").(string)
	return
}

