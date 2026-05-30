// Package imap implements an activesync.Backend backed by an IMAP4rev1/rev2 server.
//
// Email folders and messages are fetched live over IMAP on every request.
// Contacts and calendar items are not supported by this driver alone — use the
// "combined" backend to pair IMAP with CardDAV and CalDAV.
package imap

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"time"

	imaplib "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"
)

// Backend synchronizes email from an IMAP server.
type Backend struct {
	cfg      *config.IMAPConfig
	logger   *zap.Logger
	username string
	client   *imapclient.Client
}

// NewFactory returns an activesync.BackendFactory for the IMAP driver.
func NewFactory(cfg *config.IMAPConfig, logger *zap.Logger) activesync.BackendFactory {
	return func() activesync.Backend {
		return &Backend{cfg: cfg, logger: logger}
	}
}

func (b *Backend) Logon(ctx context.Context, username, domain, password string) bool {
	if domain != "" {
		username = domain + "\\" + username
	}
	client, err := b.connect(ctx)
	if err != nil {
		b.logger.Warn("IMAP connect failed", zap.String("host", b.cfg.Host), zap.Error(err))
		return false
	}
	if err := client.Login(username, password).Wait(); err != nil {
		client.Close()
		b.logger.Warn("IMAP login failed", zap.String("user", username), zap.Error(err))
		return false
	}
	b.client = client
	b.username = username
	return true
}

func (b *Backend) Logoff(_ context.Context) error {
	if b.client != nil {
		err := b.client.Logout().Wait()
		b.client = nil
		return err
	}
	return nil
}

func (b *Backend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *Backend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	if b.client == nil {
		return nil, fmt.Errorf("imap: not logged in")
	}
	data, err := b.client.List("", "*", &imaplib.ListOptions{
		ReturnStatus: &imaplib.StatusOptions{NumMessages: true},
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap: LIST: %w", err)
	}
	folders := make([]protocol.Folder, 0, len(data))
	for _, item := range data {
		folders = append(folders, protocol.Folder{
			ServerID:    item.Mailbox,
			ParentID:    parentOf(item.Mailbox),
			DisplayName: displayName(item.Mailbox),
			Type:        guessFolderType(item.Mailbox, item.Attrs),
		})
	}
	return folders, nil
}

func (b *Backend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *Backend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *Backend) GetChanges(_ context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	if b.client == nil {
		return "", nil, fmt.Errorf("imap: not logged in")
	}
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" {
		return newKey, nil, nil // delta sync not yet implemented
	}

	selData, err := b.client.Select(folderID, &imaplib.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return "", nil, fmt.Errorf("imap: SELECT %q: %w", folderID, err)
	}
	if selData.NumMessages == 0 {
		return newKey, nil, nil
	}

	windowSize := uint32(25)
	if opts != nil && opts.WindowSize > 0 {
		windowSize = uint32(opts.WindowSize)
	}
	start := uint32(1)
	if selData.NumMessages > windowSize {
		start = selData.NumMessages - windowSize + 1
	}

	var seqSet imaplib.SeqSet
	seqSet.AddRange(start, selData.NumMessages)

	msgs, err := b.client.Fetch(seqSet, &imaplib.FetchOptions{
		Envelope: true,
		Flags:    true,
	}).Collect()
	if err != nil {
		return "", nil, fmt.Errorf("imap: FETCH: %w", err)
	}

	changes := make([]protocol.Change, 0, len(msgs))
	for _, msg := range msgs {
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: fmt.Sprintf("%s:%d", folderID, msg.SeqNum),
			Data:     bufToEmail(msg, folderID),
		})
	}
	return newKey, changes, nil
}

func (b *Backend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("imap-%d", time.Now().UnixNano()), nil
}

func (b *Backend) GetItemCount(_ context.Context, folderID, _ string) (int, error) {
	if b.client == nil {
		return 0, nil
	}
	data, err := b.client.Status(folderID, &imaplib.StatusOptions{NumMessages: true}).Wait()
	if err != nil {
		return 0, nil
	}
	if data.NumMessages != nil {
		return int(*data.NumMessages), nil
	}
	return 0, nil
}

func (b *Backend) SendMail(_ context.Context, _ []byte, _ bool) error {
	return fmt.Errorf("imap backend: outbound mail requires SMTP (not implemented in this driver)")
}

func (b *Backend) SmartForward(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("imap backend: SmartForward requires SMTP")
}

func (b *Backend) SmartReply(_ context.Context, _, _ string, _ []byte) error {
	return fmt.Errorf("imap backend: SmartReply requires SMTP")
}

func (b *Backend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("imap: GetAttachment not yet implemented")
}

func (b *Backend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		results[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return results, nil
}

func (b *Backend) MeetingResponse(_ context.Context, reqID, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return "cal-" + reqID, nil
}

func (b *Backend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}

func (b *Backend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}
func (b *Backend) AcknowledgePolicy(_ context.Context, _ string) error               { return nil }
func (b *Backend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}
func (b *Backend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }

// --- connection helpers ---

func (b *Backend) connect(ctx context.Context) (*imapclient.Client, error) {
	port := b.cfg.Port
	if port == 0 {
		if b.cfg.TLS {
			port = 993
		} else {
			port = 143
		}
	}
	addr := fmt.Sprintf("%s:%d", b.cfg.Host, port)
	tlsCfg := &tls.Config{
		ServerName:         b.cfg.Host,
		InsecureSkipVerify: b.cfg.TLSSkipVerify, //nolint:gosec
	}

	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if b.cfg.TLS {
		conn, err := tls.DialWithDialer(&net.Dialer{}, "tcp", addr, tlsCfg)
		if err != nil {
			return nil, err
		}
		return imapclient.New(conn, nil), nil
	}

	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	opts := &imapclient.Options{}
	if b.cfg.StartTLS {
		opts.TLSConfig = tlsCfg
	}
	return imapclient.New(conn, opts), nil
}

func bufToEmail(msg *imapclient.FetchMessageBuffer, folder string) *protocol.EmailItem {
	email := &protocol.EmailItem{
		ServerID: fmt.Sprintf("%s:%d", folder, msg.SeqNum),
		BodyType: protocol.BodyTypePlainText,
	}
	if msg.Envelope != nil {
		email.Subject = msg.Envelope.Subject
		if len(msg.Envelope.From) > 0 {
			email.From = msg.Envelope.From[0].Addr()
		}
		if len(msg.Envelope.To) > 0 {
			addrs := make([]string, len(msg.Envelope.To))
			for i, a := range msg.Envelope.To {
				addrs[i] = a.Addr()
			}
			email.To = strings.Join(addrs, ", ")
		}
		if !msg.Envelope.Date.IsZero() {
			email.DateReceived = msg.Envelope.Date
		}
	}
	for _, f := range msg.Flags {
		if f == imaplib.FlagSeen {
			email.Read = true
		}
	}
	return email
}

func guessFolderType(name string, attrs []imaplib.MailboxAttr) protocol.FolderType {
	for _, attr := range attrs {
		switch attr {
		case imaplib.MailboxAttrSent:
			return protocol.FolderDefaultSent
		case imaplib.MailboxAttrTrash:
			return protocol.FolderDefaultDeleted
		case imaplib.MailboxAttrDrafts:
			return protocol.FolderDefaultDrafts
		}
	}
	switch strings.ToLower(name) {
	case "inbox":
		return protocol.FolderDefaultInbox
	case "sent", "sent items", "sent messages":
		return protocol.FolderDefaultSent
	case "drafts":
		return protocol.FolderDefaultDrafts
	case "trash", "deleted items", "deleted messages":
		return protocol.FolderDefaultDeleted
	case "outbox":
		return protocol.FolderDefaultOutbox
	}
	return protocol.FolderUserMail
}

func parentOf(mailbox string) string {
	if idx := strings.LastIndex(mailbox, "/"); idx >= 0 {
		return mailbox[:idx]
	}
	return "0"
}

func displayName(mailbox string) string {
	if idx := strings.LastIndex(mailbox, "/"); idx >= 0 {
		return mailbox[idx+1:]
	}
	return mailbox
}
