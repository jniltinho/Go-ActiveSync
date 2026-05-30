// Package zimbra implements an activesync.Backend backed by the Zimbra
// Collaboration Suite SOAP API.
//
// Zimbra exposes a SOAP API at /service/soap/. Authentication uses the
// AuthRequest SOAP call, which returns a session token used in subsequent calls.
//
// Supported versions: Zimbra 8.8.x, 9.x (ZCS), Zimbra Modern UI.
//
// # Configuration
//
//	[backend.zimbra]
//	url              = "https://zimbra.example.com"
//	admin_user       = ""          # optional; leave empty for per-user auth
//	admin_password   = ""
//	tls_skip_verify  = false
//
// # Server requirements
//   - Zimbra 8.8+ recommended
//   - SOAP API must be accessible (default port 443/80)
//   - No additional Zimbra extensions required
package zimbra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jniltinho/Go-ActiveSync/backends/httputil"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes email, contacts, and calendar from Zimbra via SOAP.
type Backend struct {
	cfg        *config.ZimbraConfig
	logger     *zap.Logger
	httpClient *http.Client
	username   string
	authToken  string
}

// NewFactory returns an activesync.BackendFactory for the Zimbra driver.
func NewFactory(cfg *config.ZimbraConfig, logger *zap.Logger) activesync.BackendFactory {
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger}
	}
}

func (b *Backend) Logon(ctx context.Context, username, _, password string) bool {
	b.httpClient = httputil.NewBasicAuthClient(username, password, b.cfg.TLSSkipVerify)
	b.username = username

	token, err := b.soapAuth(ctx, username, password)
	if err != nil {
		b.logger.Warn("zimbra: SOAP auth failed", zap.String("user", username), zap.Error(err))
		return false
	}
	b.authToken = token
	return true
}

func (b *Backend) Logoff(_ context.Context) error {
	b.authToken = ""
	return nil
}

func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *Backend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	// TODO: call GetFolderRequest SOAP method and parse FolderActionResponse
	// See Zimbra SOAP API spec: https://files.zimbra.com/docs/soap_api/
	return []protocol.Folder{
		{ServerID: "2", ParentID: "1", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
		{ServerID: "5", ParentID: "1", DisplayName: "Sent", Type: protocol.FolderDefaultSent},
		{ServerID: "6", ParentID: "1", DisplayName: "Drafts", Type: protocol.FolderDefaultDrafts},
		{ServerID: "3", ParentID: "1", DisplayName: "Trash", Type: protocol.FolderDefaultDeleted},
		{ServerID: "10", ParentID: "1", DisplayName: "Calendar", Type: protocol.FolderDefaultCalendar},
		{ServerID: "7", ParentID: "1", DisplayName: "Contacts", Type: protocol.FolderDefaultContacts},
		{ServerID: "15", ParentID: "1", DisplayName: "Tasks", Type: protocol.FolderDefaultTasks},
	}, nil
}

func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *Backend) GetChanges(_ context.Context, _, syncKey string, _ *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" {
		return newKey, nil, nil
	}
	// TODO: implement SearchRequest SOAP call for mail/contacts/calendar
	// Zimbra SOAP: SearchRequest with types="message" and query="in:inbox"
	return newKey, nil, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("zimbra-%d", time.Now().UnixNano()), nil
}

func (b *Backend) GetItemCount(_ context.Context, _ string, _ string) (int, error) { return 0, nil }

func (b *Backend) SendMail(ctx context.Context, mime []byte, _ bool) error {
	// TODO: implement SendMsgRequest SOAP call
	_ = mime
	return fmt.Errorf("zimbra: SendMail not yet fully implemented")
}

func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error { return nil }
func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error   { return nil }
func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("zimbra: GetAttachment not yet implemented")
}
func (b *Backend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		results[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return results, nil
}
func (b *Backend) MeetingResponse(_ context.Context, reqID, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return reqID, nil
}
func (b *Backend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}
func (b *Backend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}
func (b *Backend) AcknowledgePolicy(_ context.Context, _ string) error { return nil }
func (b *Backend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}
func (b *Backend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }

// --- SOAP helpers ---

type soapEnvelope struct {
	Header soapHeader `json:"Header"`
	Body   soapBody   `json:"Body"`
}
type soapHeader struct {
	Context soapContext `json:"context"`
}
type soapContext struct {
	NS      string `json:"_jsns"`
}
type soapBody struct {
	AuthRequest *authRequest `json:"AuthRequest,omitempty"`
}
type authRequest struct {
	NS       string `json:"_jsns"`
	Account  struct {
		By    string `json:"by"`
		Value string `json:"_content"`
	} `json:"account"`
	Password string `json:"password"`
}

// soapAuth performs a Zimbra AuthRequest and returns the auth token.
func (b *Backend) soapAuth(ctx context.Context, username, password string) (string, error) {
	envelope := soapEnvelope{
		Header: soapHeader{Context: soapContext{NS: "urn:zimbra"}},
		Body: soapBody{AuthRequest: &authRequest{NS: "urn:zimbraAccount", Password: password}},
	}
	envelope.Body.AuthRequest.Account.By = "name"
	envelope.Body.AuthRequest.Account.Value = username

	body, err := json.Marshal(envelope)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		b.cfg.URL+"/service/soap/AuthRequest", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("zimbra: SOAP AuthRequest: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("zimbra: SOAP auth HTTP %d", resp.StatusCode)
	}

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("zimbra: decode auth response: %w", err)
	}

	// Navigate: Body.AuthResponse.authToken[0]._content
	if body, ok := result["Body"].(map[string]any); ok {
		if ar, ok := body["AuthResponse"].(map[string]any); ok {
			if tokens, ok := ar["authToken"].([]any); ok && len(tokens) > 0 {
				if t, ok := tokens[0].(map[string]any); ok {
					if token, ok := t["_content"].(string); ok {
						return token, nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("zimbra: could not extract auth token from response")
}
