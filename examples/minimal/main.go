// Example: minimal — the simplest possible Go-ActiveSync integration.
//
// This example shows how to embed the ActiveSync server in your own Go program
// with a stub backend that accepts any username/password and returns sample data.
//
// Run:
//
//	go run ./examples/minimal/
//
// Test:
//
//	./bin/go-activesync-client -server http://localhost:9090 options
//	./bin/go-activesync-client -server http://localhost:9090 foldersync
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
)

func main() {
	srv := activesync.NewServer(activesync.Options{
		Addr: ":9090",
	})

	srv.SetBackendFactory(func() activesync.Backend {
		return &StubBackend{}
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fmt.Println("ActiveSync server listening on :9090")
	if err := srv.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// StubBackend accepts any non-empty credentials and returns hardcoded data.
// Replace this with your own implementation.
type StubBackend struct{}

func (b *StubBackend) Logon(_ context.Context, user, _, pass string) bool {
	return user != "" && pass != ""
}

func (b *StubBackend) Logoff(_ context.Context) error { return nil }

func (b *StubBackend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *StubBackend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	return []protocol.Folder{
		{ServerID: "inbox", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
		{ServerID: "sent", ParentID: "0", DisplayName: "Sent Items", Type: protocol.FolderDefaultSent},
		{ServerID: "calendar", ParentID: "0", DisplayName: "Calendar", Type: protocol.FolderDefaultCalendar},
		{ServerID: "contacts", ParentID: "0", DisplayName: "Contacts", Type: protocol.FolderDefaultContacts},
	}, nil
}

func (b *StubBackend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *StubBackend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *StubBackend) GetChanges(_ context.Context, folderID, syncKey string, _ *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("key-%d", time.Now().UnixNano())
	if syncKey != "0" || folderID != "inbox" {
		return newKey, nil, nil
	}
	return newKey, []protocol.Change{
		{
			Type:     protocol.ChangeAdd,
			ServerID: "msg-001",
			Data: &protocol.EmailItem{
				ServerID: "msg-001",
				Subject:  "Hello from Go-ActiveSync",
				From:     "no-reply@example.com",
				To:       "user@example.com",
				Read:     false,
				BodyType: protocol.BodyTypePlainText,
				Body:     "This is a test message.",
			},
		},
	}, nil
}

func (b *StubBackend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return fmt.Sprintf("srv-%d", time.Now().UnixNano()), nil
}

func (b *StubBackend) GetItemCount(_ context.Context, folderID, _ string) (int, error) {
	if folderID == "inbox" {
		return 1, nil
	}
	return 0, nil
}

func (b *StubBackend) SendMail(_ context.Context, _ []byte, _ bool) error              { return nil }
func (b *StubBackend) SmartForward(_ context.Context, _, _ string, _ []byte) error    { return nil }
func (b *StubBackend) SmartReply(_ context.Context, _, _ string, _ []byte) error      { return nil }
func (b *StubBackend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *StubBackend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	out := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		out[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return out, nil
}
func (b *StubBackend) MeetingResponse(_ context.Context, id, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return "cal-" + id, nil
}
func (b *StubBackend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}
func (b *StubBackend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}
func (b *StubBackend) AcknowledgePolicy(_ context.Context, _ string) error               { return nil }
func (b *StubBackend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}
func (b *StubBackend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }
