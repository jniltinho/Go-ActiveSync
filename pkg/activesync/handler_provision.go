package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleProvision processes a Provision command.
// Phase 1: client requests policy → server sends policy + temp key.
// Phase 2: client acknowledges policy → server sends permanent key.
func (h *Handler) HandleProvision(c *echo.Context, backend Backend, deviceState *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	// Determine if this is Phase 1 (request) or Phase 2 (acknowledgment)
	phase := 1
	var clientPolicyKey string

	if dec != nil {
		if err := dec.MustStartTag("Provision"); err == nil {
			for dec.PeekTag() != "" {
				switch dec.PeekTag() {
				case "Policies":
					_ = dec.MustStartTag("Policies")
					for dec.PeekTag() == "Policy" {
						_ = dec.MustStartTag("Policy")
						for dec.PeekTag() != "" {
							switch dec.PeekTag() {
							case "PolicyType":
								_, _ = dec.ReadStringTag("PolicyType")
							case "PolicyKey":
								clientPolicyKey, _ = dec.ReadStringTag("PolicyKey")
								if clientPolicyKey != "" {
									phase = 2
								}
							case "Status":
								_, _ = dec.ReadStringTag("Status")
							default:
								tok, _ := dec.Token()
								if tok.Type == wbxml.TokenTypeStartTag {
									_, _ = dec.ReadContent()
									_ = dec.MustEndTag()
								}
							}
						}
						_ = dec.MustEndTag() // Policy
					}
					_ = dec.MustEndTag() // Policies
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

	policy, err := backend.GetDevicePolicy(ctx)
	if err != nil {
		h.logger.Error("Provision: GetDevicePolicy", zap.Error(err))
		return writeProvisionError(c, protocol.ProvisionGeneralFailure)
	}
	if policy == nil {
		policy = protocol.DefaultPolicy()
	}

	policyKey, err := GeneratePolicyKey()
	if err != nil {
		return writeProvisionError(c, protocol.ProvisionGeneralFailure)
	}

	if phase == 2 && clientPolicyKey != "" {
		// Acknowledge the policy
		if err := backend.AcknowledgePolicy(ctx, clientPolicyKey); err != nil {
			h.logger.Warn("Provision: AcknowledgePolicy", zap.Error(err))
		}
		deviceState.PolicyKey = policyKey
		deviceState.PolicyAcked = true
		_ = h.deviceStore.Save(deviceState)
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Provision")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.ProvisionSuccess))
	_ = enc.StartTag("Policies")
	_ = enc.StartTag("Policy")
	_ = enc.StringElement("PolicyType", policy.PolicyType)
	_ = enc.StringElement("PolicyKey", policyKey)
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.ProvisionSuccess))

	if phase == 1 {
		_ = enc.StartTag("Data")
		_ = enc.StartTag("EASProvisionDoc")
		writePolicyFields(enc, policy)
		enc.EndTag() // EASProvisionDoc
		enc.EndTag() // Data
	}

	enc.EndTag() // Policy
	enc.EndTag() // Policies
	enc.EndTag() // Provision

	return writeWBXML(c, enc)
}

func writePolicyFields(enc *wbxml.Encoder, p *protocol.Policy) {
	boolStr := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	_ = enc.StringElement("DevicePasswordEnabled", boolStr(p.DevicePasswordEnabled))
	_ = enc.StringElement("AlphanumericDevicePasswordRequired", boolStr(p.AlphanumericDevicePasswordRequired))
	_ = enc.StringElement("RequireDeviceEncryption", boolStr(p.RequireDeviceEncryption))
	_ = enc.StringElement("AllowSimpleDevicePassword", boolStr(p.AllowSimpleDevicePassword))
	_ = enc.StringElement("MaxDevicePasswordFailedAttempts", fmt.Sprintf("%d", p.MaxDevicePasswordFailedAttempts))
	_ = enc.StringElement("MaxInactivityTimeDeviceLock", fmt.Sprintf("%d", p.MaxInactivityTimeDeviceLock))
	_ = enc.StringElement("AllowStorageCard", boolStr(p.AllowStorageCard))
	_ = enc.StringElement("AllowCamera", boolStr(p.AllowCamera))
	_ = enc.StringElement("AllowWiFi", boolStr(p.AllowWiFi))
	_ = enc.StringElement("AllowBrowser", boolStr(p.AllowBrowser))
	_ = enc.StringElement("AttachmentsEnabled", boolStr(p.AttachmentsEnabled))
	_ = enc.StringElement("AllowHTMLEmail", boolStr(p.AllowHTMLEmail))
	_ = enc.StringElement("MaxEmailAgeFilter", fmt.Sprintf("%d", p.MaxEmailAgeFilter))
}

func writeProvisionError(c *echo.Context, status protocol.ProvisionStatus) error {
	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Provision")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", status))
	enc.EndTag()
	return writeWBXML(c, enc)
}
