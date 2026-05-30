package activesync

import (
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

const wbxmlContentType = "application/vnd.ms-sync.wbxml"

// Handler holds shared dependencies for all AS command handlers.
// It lives inside pkg/activesync so it can reference Backend, DeviceStore, Options directly.
type Handler struct {
	backendFactory BackendFactory
	deviceStore    *DeviceStore
	opts           *Options
	logger         *zap.Logger
}

// NewHandler creates a Handler instance.
func NewHandler(factory BackendFactory, deviceStore *DeviceStore, opts *Options, logger *zap.Logger) *Handler {
	return &Handler{
		backendFactory: factory,
		deviceStore:    deviceStore,
		opts:           opts,
		logger:         logger,
	}
}

// writeWBXML writes enc.Bytes() as the response body with the correct content type.
func writeWBXML(c *echo.Context, enc *wbxml.Encoder) error {
	data := enc.Bytes()
	c.Response().Header().Set("Content-Type", wbxmlContentType)
	c.Response().WriteHeader(http.StatusOK)
	_, err := c.Response().Write(data)
	return err
}

// decodeRequest decodes the WBXML body from the request.
// Returns nil if the body is empty (valid for some commands).
func decodeRequest(c *echo.Context) (*wbxml.Decoder, error) {
	req := c.Request()
	if req.ContentLength == 0 {
		return nil, nil
	}
	return wbxml.NewDecoder(req.Body)
}

// requestParams extracts ActiveSync URL query parameters.
type requestParams struct {
	Cmd        protocol.CommandCode
	DeviceID   string
	DeviceType string
	User       string
}

func parseRequestParams(c *echo.Context) requestParams {
	return requestParams{
		Cmd:        protocol.ParseCommand(c.QueryParam("Cmd")),
		DeviceID:   c.QueryParam("DeviceId"),
		DeviceType: c.QueryParam("DeviceType"),
		User:       c.QueryParam("User"),
	}
}
