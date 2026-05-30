// Example: existing-server — mount Go-ActiveSync alongside your existing Echo v5 routes.
//
// This shows how to add ActiveSync to a server that already has its own routes,
// middleware, and configuration, without conflicting with existing endpoints.
//
// Run:
//
//	go run ./examples/existing-server/
//
// Test:
//
//	curl http://localhost:9091/api/v1/status
//	./bin/go-activesync-client -server http://localhost:9091 options
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

func main() {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync() //nolint:errcheck

	// 1. Create the ActiveSync server (it owns an Echo instance internally).
	as := activesync.NewServer(activesync.Options{
		Addr:   ":9091",
		Logger: logger,
	})
	as.SetBackendFactory(func() activesync.Backend {
		return &MyAppBackend{}
	})

	// 2. Access the underlying Echo instance to add your own routes.
	e := as.Echo()

	// Your existing application routes — these coexist with ActiveSync routes.
	e.GET("/api/v1/status", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "my-app",
		})
	})

	e.GET("/api/v1/users/:id", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"id":   c.Param("id"),
			"name": "Alice",
		})
	})

	// The ActiveSync routes are already registered at:
	//   POST /Microsoft-Server-ActiveSync
	//   POST /Autodiscover/Autodiscover.xml
	//   GET  /healthz

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fmt.Println("Listening on :9091")
	fmt.Println("  GET  /api/v1/status")
	fmt.Println("  GET  /api/v1/users/:id")
	fmt.Println("  OPTIONS/POST /Microsoft-Server-ActiveSync")

	if err := as.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// MyAppBackend is your application's backend implementation.
// It has access to your existing DB connections, user stores, etc.
type MyAppBackend struct {
	// db   *sql.DB         // your database connection
	// repo *UserRepository // your repository layer
}

func (b *MyAppBackend) Logon(_ context.Context, user, _, pass string) bool {
	// Replace with a real credential check against your user store.
	return user != "" && pass == "demo"
}

func (b *MyAppBackend) Logoff(_ context.Context) error { return nil }
func (b *MyAppBackend) Setup(_ context.Context, _, _ string) error { return nil }

func (b *MyAppBackend) GetFolderList(_ context.Context) ([]protocol.Folder, error) {
	return []protocol.Folder{
		{ServerID: "inbox", ParentID: "0", DisplayName: "Inbox", Type: protocol.FolderDefaultInbox},
	}, nil
}

func (b *MyAppBackend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *MyAppBackend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

func (b *MyAppBackend) GetChanges(_ context.Context, _, syncKey string, _ *activesync.SyncOptions) (string, []protocol.Change, error) {
	return fmt.Sprintf("k-%d", 0), nil, nil
}

func (b *MyAppBackend) ApplyChange(_ context.Context, _ string, _ protocol.Change) (string, error) {
	return "new-id", nil
}

func (b *MyAppBackend) GetItemCount(_ context.Context, _ string, _ string) (int, error) {
	return 0, nil
}

func (b *MyAppBackend) SendMail(_ context.Context, _ []byte, _ bool) error           { return nil }
func (b *MyAppBackend) SmartForward(_ context.Context, _, _ string, _ []byte) error  { return nil }
func (b *MyAppBackend) SmartReply(_ context.Context, _, _ string, _ []byte) error    { return nil }
func (b *MyAppBackend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", nil
}
func (b *MyAppBackend) MoveItems(_ context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	out := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		out[i] = protocol.MoveResult{SrcMsgID: m.SrcMsgID, Status: protocol.MoveItemsSuccess}
	}
	return out, nil
}
func (b *MyAppBackend) MeetingResponse(_ context.Context, id, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return id, nil
}
func (b *MyAppBackend) Search(_ context.Context, _ *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	return nil, 0, nil
}
func (b *MyAppBackend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}
func (b *MyAppBackend) AcknowledgePolicy(_ context.Context, _ string) error               { return nil }
func (b *MyAppBackend) GetDeviceInfo(_ context.Context, _ string) (*protocol.DeviceInfo, error) {
	return nil, nil
}
func (b *MyAppBackend) SaveDeviceInfo(_ context.Context, _ *protocol.DeviceInfo) error { return nil }
