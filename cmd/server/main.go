// Command server is the Go-ActiveSync ActiveSync server.
//
// Usage:
//
//	server [--config <file>] serve
//	server version
//	server validate-config [--config <file>]
//
// The server reads its configuration from a TOML file (default: ./config.toml),
// overlaid by environment variables (prefix: GO_ACTIVESYNC_) and CLI flags.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jniltinho/Go-ActiveSync/backends"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Build-time variables injected by -ldflags.
var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var cfgFile string

	root := &cobra.Command{
		Use:          "go-activesync",
		Short:        "Microsoft Exchange ActiveSync server",
		Long:         "Go-ActiveSync: a production-grade EAS 14.1 server with pluggable mail-system backends.",
		SilenceUsage: true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVarP(&cfgFile, "config", "c", "",
		"config file (default: ./config.toml, ~/.go-activesync/config.toml, /etc/go-activesync/config.toml)")

	root.AddCommand(
		newServeCmd(&cfgFile),
		newVersionCmd(),
		newValidateConfigCmd(&cfgFile),
	)
	return root
}

// newServeCmd creates the `serve` subcommand.
func newServeCmd(cfgFile *string) *cobra.Command {
	// Flags that can override config file values
	var (
		addr     string
		tlsCert  string
		tlsKey   string
		logLevel string
		backend  string
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the ActiveSync server",
		Long:  "Start the ActiveSync HTTP(S) server using the configured backend.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(*cfgFile)
			if err != nil {
				return err
			}

			// CLI flags override config file (bind pflag → viper precedence)
			if cmd.Flags().Changed("addr") {
				cfg.Server.Addr = addr
			}
			if cmd.Flags().Changed("tls-cert") {
				cfg.Server.TLSCert = tlsCert
			}
			if cmd.Flags().Changed("tls-key") {
				cfg.Server.TLSKey = tlsKey
			}
			if cmd.Flags().Changed("log") {
				cfg.Server.LogLevel = logLevel
			}
			if cmd.Flags().Changed("backend") {
				cfg.Backend.Type = backend
			}

			if err := cfg.Validate(); err != nil {
				return err
			}

			return runServer(cfg)
		},
	}

	cmd.Flags().StringVar(&addr, "addr", "", "listen address (overrides config)")
	cmd.Flags().StringVar(&tlsCert, "tls-cert", "", "TLS certificate file (overrides config)")
	cmd.Flags().StringVar(&tlsKey, "tls-key", "", "TLS key file (overrides config)")
	cmd.Flags().StringVar(&logLevel, "log", "", "log level: debug|info|warn|error (overrides config)")
	cmd.Flags().StringVar(&backend, "backend", "", "backend type: imap|maildir|combined|... (overrides config)")

	return cmd
}

// newVersionCmd creates the `version` subcommand.
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("go-activesync %s (commit=%s built=%s)\n", version, commit, buildDate)
		},
	}
}

// newValidateConfigCmd creates the `validate-config` subcommand.
func newValidateConfigCmd(cfgFile *string) *cobra.Command {
	return &cobra.Command{
		Use:   "validate-config",
		Short: "Validate the configuration file without starting the server",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(*cfgFile)
			if err != nil {
				return err
			}
			if err := cfg.Validate(); err != nil {
				return err
			}
			fmt.Println("Configuration is valid.")
			fmt.Printf("  backend type : %s\n", cfg.Backend.Type)
			fmt.Printf("  listen addr  : %s\n", cfg.Server.Addr)
			fmt.Printf("  log level    : %s\n", cfg.Server.LogLevel)
			return nil
		},
	}
}

// runServer starts the ActiveSync HTTP server.
func runServer(cfg *config.Config) error {
	logger, err := buildLogger(cfg.Server.LogLevel)
	if err != nil {
		return fmt.Errorf("logger: %w", err)
	}
	defer logger.Sync() //nolint:errcheck

	// Build the backend factory from config
	factory, err := backends.NewFactory(cfg, logger)
	if err != nil {
		return fmt.Errorf("backend: %w", err)
	}

	srv := activesync.NewServer(activesync.Options{
		Addr:                cfg.Server.Addr,
		TLSCert:             cfg.Server.TLSCert,
		TLSKey:              cfg.Server.TLSKey,
		Logger:              logger,
		EnforceProvisioning: cfg.Server.EnforceProvisioning,
	})
	srv.SetBackendFactory(factory)

	logger.Info("Go-ActiveSync starting",
		zap.String("version", version),
		zap.String("addr", cfg.Server.Addr),
		zap.String("backend", cfg.Backend.Type),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return srv.Start(ctx)
}

func buildLogger(level string) (*zap.Logger, error) {
	cfg := zap.NewProductionConfig()
	switch level {
	case "debug":
		cfg.Level.SetLevel(zap.DebugLevel)
	case "warn":
		cfg.Level.SetLevel(zap.WarnLevel)
	case "error":
		cfg.Level.SetLevel(zap.ErrorLevel)
	default:
		cfg.Level.SetLevel(zap.InfoLevel)
	}
	return cfg.Build()
}

// ensure viper import is used (imported transitively via config package)
var _ = viper.New
