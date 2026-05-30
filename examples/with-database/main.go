// Example: with-database — a realistic backend backed by a SQL database.
//
// This example demonstrates:
//   - Authenticating users against a database
//   - Reading emails, contacts, and calendar events from SQL tables
//   - Injecting a shared *sql.DB connection pool into the backend
//   - Graceful shutdown
//
// It uses the standard "database/sql" package. Replace the driver import and
// DSN with your own (PostgreSQL, MySQL, SQLite, etc.).
//
// Schema (PostgreSQL):
//
//	CREATE TABLE users   (id SERIAL, email TEXT UNIQUE, password_hash TEXT);
//	CREATE TABLE folders (id TEXT PRIMARY KEY, user_id INT, display_name TEXT, type INT, parent_id TEXT);
//	CREATE TABLE emails  (id TEXT PRIMARY KEY, folder_id TEXT, subject TEXT, from_addr TEXT,
//	                      to_addr TEXT, received_at TIMESTAMPTZ, is_read BOOL, body TEXT);
//
// Run:
//
//	DATABASE_URL=postgres://user:pass@localhost/mydb go run ./examples/with-database/
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"go.uber.org/zap"

	// Replace with your actual driver:
	//   PostgreSQL: _ "github.com/lib/pq"
	//   MySQL:      _ "github.com/go-sql-driver/mysql"
	//   SQLite:     _ "github.com/mattn/go-sqlite3"
	_ "github.com/lib/pq"
)

func main() {
	logger, _ := zap.NewProduction()
	defer logger.Sync() //nolint:errcheck

	// Open the shared database connection pool (one per process, not per request).
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost/activesync?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		logger.Fatal("db open failed", zap.Error(err))
	}
	defer db.Close()

	// Ping to verify connectivity at startup.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := db.PingContext(ctx); err != nil {
		logger.Warn("database not reachable at startup", zap.Error(err))
	}
	cancel()

	srv := activesync.NewServer(activesync.Options{
		Addr:   ":9092",
		Logger: logger,
	})

	// Inject the DB pool into each backend instance via closure.
	// A new backend instance is created per request; the *sql.DB is shared.
	srv.SetBackendFactory(func() activesync.Backend {
		return &DBBackend{db: db, logger: logger}
	})

	appCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("ActiveSync server starting", zap.String("addr", ":9092"))
	if err := srv.Start(appCtx); err != nil {
		logger.Error("server stopped", zap.Error(err))
	}
}

// DBBackend is an ActiveSync backend backed by a SQL database.
// A new instance is created per request; db is shared across all instances.
type DBBackend struct {
	db       *sql.DB
	logger   *zap.Logger
	username string
	userID   int
}

// Logon verifies credentials against the users table.
func (b *DBBackend) Logon(ctx context.Context, username, _, password string) bool {
	var id int
	var hash string
	err := b.db.QueryRowContext(ctx,
		`SELECT id, password_hash FROM users WHERE email = $1`, username,
	).Scan(&id, &hash)
	if err != nil {
		return false
	}
	// Replace with your actual password hashing check (bcrypt, argon2, etc.)
	if !checkPasswordHash(password, hash) {
		return false
	}
	b.username = username
	b.userID = id
	return true
}

func (b *DBBackend) Logoff(_ context.Context) error { return nil }
func (b *DBBackend) Setup(_ context.Context, _, _ string) error { return nil }

// GetFolderList returns all folders for the authenticated user.
func (b *DBBackend) GetFolderList(ctx context.Context) ([]protocol.Folder, error) {
	rows, err := b.db.QueryContext(ctx,
		`SELECT id, display_name, type, parent_id FROM folders WHERE user_id = $1 ORDER BY type`,
		b.userID,
	)
	if err != nil {
		return nil, fmt.Errorf("db: GetFolderList: %w", err)
	}
	defer rows.Close()

	var folders []protocol.Folder
	for rows.Next() {
		var f protocol.Folder
		var parentID sql.NullString
		if err := rows.Scan(&f.ServerID, &f.DisplayName, &f.Type, &parentID); err != nil {
			continue
		}
		if parentID.Valid {
			f.ParentID = parentID.String
		} else {
			f.ParentID = "0"
		}
		folders = append(folders, f)
	}
	return folders, rows.Err()
}

func (b *DBBackend) GetFolderSyncKey(_ context.Context) (string, error) { return "0", nil }
func (b *DBBackend) SetFolderSyncKey(_ context.Context, _ string) error  { return nil }

// GetChanges returns emails added or modified since the last sync.
func (b *DBBackend) GetChanges(ctx context.Context, folderID, syncKey string, opts *activesync.SyncOptions) (string, []protocol.Change, error) {
	newKey := fmt.Sprintf("%d", time.Now().UnixNano())
	if syncKey != "0" {
		// Delta sync: query by received_at > last_sync_time
		// Full implementation requires storing per-device sync timestamps.
		return newKey, nil, nil
	}

	limit := 25
	if opts != nil && opts.WindowSize > 0 {
		limit = opts.WindowSize
	}

	rows, err := b.db.QueryContext(ctx,
		`SELECT id, subject, from_addr, to_addr, received_at, is_read, body
		 FROM emails WHERE folder_id = $1
		 ORDER BY received_at DESC LIMIT $2`,
		folderID, limit,
	)
	if err != nil {
		return newKey, nil, fmt.Errorf("db: GetChanges: %w", err)
	}
	defer rows.Close()

	var changes []protocol.Change
	for rows.Next() {
		var e protocol.EmailItem
		if err := rows.Scan(
			&e.ServerID, &e.Subject, &e.From, &e.To,
			&e.DateReceived, &e.Read, &e.Body,
		); err != nil {
			continue
		}
		e.BodyType = protocol.BodyTypePlainText
		changes = append(changes, protocol.Change{
			Type:     protocol.ChangeAdd,
			ServerID: e.ServerID,
			Data:     &e,
		})
	}
	return newKey, changes, rows.Err()
}

// ApplyChange handles client-originated add/modify/delete operations.
func (b *DBBackend) ApplyChange(ctx context.Context, folderID string, ch protocol.Change) (string, error) {
	switch ch.Type {
	case protocol.ChangeAdd:
		if email, ok := ch.Data.(*protocol.EmailItem); ok {
			_, err := b.db.ExecContext(ctx,
				`INSERT INTO emails (id, folder_id, subject, from_addr, to_addr, received_at, is_read, body)
				 VALUES ($1, $2, $3, $4, $5, NOW(), $6, $7)`,
				ch.ServerID, folderID, email.Subject, email.From, email.To, email.Read, email.Body,
			)
			if err != nil {
				return "", fmt.Errorf("db: ApplyChange insert: %w", err)
			}
		}
	case protocol.ChangeModify:
		if email, ok := ch.Data.(*protocol.EmailItem); ok {
			_, err := b.db.ExecContext(ctx,
				`UPDATE emails SET is_read = $1 WHERE id = $2 AND folder_id = $3`,
				email.Read, ch.ServerID, folderID,
			)
			if err != nil {
				return "", fmt.Errorf("db: ApplyChange update: %w", err)
			}
		}
	case protocol.ChangeDelete:
		_, err := b.db.ExecContext(ctx,
			`DELETE FROM emails WHERE id = $1 AND folder_id = $2`,
			ch.ServerID, folderID,
		)
		if err != nil {
			return "", fmt.Errorf("db: ApplyChange delete: %w", err)
		}
	}
	return ch.ServerID, nil
}

// GetItemCount returns the number of emails in a folder (used by Ping and GetItemEstimate).
func (b *DBBackend) GetItemCount(ctx context.Context, folderID, _ string) (int, error) {
	var count int
	err := b.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM emails WHERE folder_id = $1`, folderID,
	).Scan(&count)
	return count, err
}

func (b *DBBackend) SendMail(_ context.Context, mime []byte, _ bool) error {
	// Integrate with your SMTP relay here.
	// Example: smtp.SendMail("smtp.example.com:587", auth, from, to, mime)
	_ = mime
	return fmt.Errorf("SendMail: SMTP relay not configured in this example")
}

func (b *DBBackend) SmartForward(_ context.Context, _, _ string, _ []byte) error { return nil }
func (b *DBBackend) SmartReply(_ context.Context, _, _ string, _ []byte) error   { return nil }
func (b *DBBackend) GetAttachment(_ context.Context, _ string) ([]byte, string, error) {
	return nil, "", fmt.Errorf("GetAttachment: not implemented")
}

func (b *DBBackend) MoveItems(ctx context.Context, moves []protocol.MoveRequest) ([]protocol.MoveResult, error) {
	results := make([]protocol.MoveResult, len(moves))
	for i, m := range moves {
		_, err := b.db.ExecContext(ctx,
			`UPDATE emails SET folder_id = $1 WHERE id = $2`,
			m.DstFldID, m.SrcMsgID,
		)
		results[i] = protocol.MoveResult{
			SrcMsgID: m.SrcMsgID,
			DstMsgID: m.SrcMsgID,
			Status:   protocol.MoveItemsSuccess,
		}
		if err != nil {
			results[i].Status = protocol.MoveItemsInvalidSourceID
		}
	}
	return results, nil
}

func (b *DBBackend) MeetingResponse(_ context.Context, id, _ string, _ protocol.MeetingResponseStatus) (string, error) {
	return "cal-" + id, nil
}

func (b *DBBackend) Search(ctx context.Context, q *activesync.SearchQuery) ([]protocol.SearchResult, int, error) {
	rows, err := b.db.QueryContext(ctx,
		`SELECT id FROM emails WHERE body ILIKE $1 OR subject ILIKE $1 LIMIT 100`,
		"%"+q.FreeText+"%",
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []protocol.SearchResult
	for rows.Next() {
		var r protocol.SearchResult
		if err := rows.Scan(&r.LongID); err == nil {
			results = append(results, r)
		}
	}
	return results, len(results), rows.Err()
}

func (b *DBBackend) GetDevicePolicy(_ context.Context) (*protocol.Policy, error) {
	return protocol.DefaultPolicy(), nil
}

func (b *DBBackend) AcknowledgePolicy(_ context.Context, _ string) error { return nil }

func (b *DBBackend) GetDeviceInfo(ctx context.Context, deviceID string) (*protocol.DeviceInfo, error) {
	// Optionally load stored device info from your DB.
	return nil, nil
}

func (b *DBBackend) SaveDeviceInfo(ctx context.Context, info *protocol.DeviceInfo) error {
	// Optionally persist device info for policy enforcement or reporting.
	return nil
}

// checkPasswordHash is a placeholder. Use bcrypt or argon2 in production.
func checkPasswordHash(password, hash string) bool {
	// Example with bcrypt:
	//   return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	return password == hash
}
