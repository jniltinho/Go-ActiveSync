package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleSettings processes a Settings command.
func (h *Handler) HandleSettings(c *echo.Context, backend Backend, deviceState *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	deviceInfo := &protocol.DeviceInfo{
		DeviceID:   deviceState.DeviceID,
		DeviceType: deviceState.DeviceType,
		UserAgent:  c.Request().UserAgent(),
	}

	if dec != nil {
		if err := dec.MustStartTag("Settings"); err == nil {
			for dec.PeekTag() != "" {
				switch dec.PeekTag() {
				case "DeviceInformation":
					_ = dec.MustStartTag("DeviceInformation")
					for dec.PeekTag() != "" {
						switch dec.PeekTag() {
						case "Set":
							_ = dec.MustStartTag("Set")
							for dec.PeekTag() != "" {
								switch dec.PeekTag() {
								case "Model":
									deviceInfo.Model, _ = dec.ReadStringTag("Model")
								case "IMEI":
									deviceInfo.IMEI, _ = dec.ReadStringTag("IMEI")
								case "FriendlyName":
									deviceInfo.FriendlyName, _ = dec.ReadStringTag("FriendlyName")
								case "OS":
									deviceInfo.OS, _ = dec.ReadStringTag("OS")
								case "OSLanguage":
									deviceInfo.OSLanguage, _ = dec.ReadStringTag("OSLanguage")
								case "PhoneNumber":
									deviceInfo.PhoneNumber, _ = dec.ReadStringTag("PhoneNumber")
								case "UserAgent":
									deviceInfo.UserAgent, _ = dec.ReadStringTag("UserAgent")
								default:
									tok, _ := dec.Token()
									if tok.Type == wbxml.TokenTypeStartTag {
										_, _ = dec.ReadContent()
										_ = dec.MustEndTag()
									}
								}
							}
							_ = dec.MustEndTag() // Set
						default:
							tok, _ := dec.Token()
							if tok.Type == wbxml.TokenTypeStartTag {
								_, _ = dec.ReadContent()
								_ = dec.MustEndTag()
							}
						}
					}
					_ = dec.MustEndTag() // DeviceInformation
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

	if err := backend.SaveDeviceInfo(ctx, deviceInfo); err != nil {
		h.logger.Warn("Settings: SaveDeviceInfo", zap.Error(err))
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Settings")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.SettingsSuccess))
	_ = enc.StartTag("DeviceInformation")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.SettingsSuccess))
	enc.EndTag() // DeviceInformation
	enc.EndTag() // Settings

	return writeWBXML(c, enc)
}
