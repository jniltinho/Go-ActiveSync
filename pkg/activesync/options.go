package activesync

import "go.uber.org/zap"

// Options configures the ActiveSync server.
type Options struct {
	// Addr is the listen address, e.g. ":8080" or ":443".
	Addr string

	// TLSCert and TLSKey are paths to the TLS certificate and key files.
	// If empty, the server starts without TLS (not suitable for production).
	TLSCert string
	TLSKey  string

	// Logger is the zap logger. If nil, a production logger is created.
	Logger *zap.Logger

	// MaxPingInterval is the maximum heartbeat interval for Ping commands (seconds).
	// Default: 540 (9 minutes).
	MaxPingInterval int

	// MinPingInterval is the minimum heartbeat interval (seconds).
	// Default: 60.
	MinPingInterval int

	// MaxPingFolders is the maximum number of folders a Ping command may monitor.
	// Default: 100.
	MaxPingFolders int

	// EnforceProvisioning requires clients to exchange a policy before syncing.
	// Default: false (permissive for testing).
	EnforceProvisioning bool

	// ServerHeader overrides the X-MS-Server-ActiveSync header value.
	ServerHeader string
}

func (o *Options) applyDefaults() {
	if o.Addr == "" {
		o.Addr = ":8080"
	}
	if o.MaxPingInterval == 0 {
		o.MaxPingInterval = 540
	}
	if o.MinPingInterval == 0 {
		o.MinPingInterval = 60
	}
	if o.MaxPingFolders == 0 {
		o.MaxPingFolders = 100
	}
	if o.Logger == nil {
		o.Logger, _ = zap.NewProduction()
	}
	if o.ServerHeader == "" {
		o.ServerHeader = "Microsoft-ActiveSync/14.1"
	}
}
