package activesync

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// Server is the ActiveSync server. It wraps an Echo instance and routes
// all AS protocol requests through the registered Backend.
type Server struct {
	echo           *echo.Echo
	opts           Options
	backendFactory BackendFactory
	deviceStore    *DeviceStore
	logger         *zap.Logger
	disp           *Dispatcher
}

// NewServer creates a new ActiveSync server with the given options.
// Call SetBackendFactory before Start.
func NewServer(opts Options) *Server {
	opts.applyDefaults()

	e := echo.New()

	s := &Server{
		echo:        e,
		opts:        opts,
		deviceStore: NewDeviceStore(),
		logger:      opts.Logger,
	}

	s.registerRoutes()
	return s
}

// SetBackendFactory registers the factory that creates a Backend per request.
func (s *Server) SetBackendFactory(f BackendFactory) {
	s.backendFactory = f
	s.disp = nil // reset so dispatcher is rebuilt with new factory
}

// Echo returns the underlying Echo instance for advanced customization.
func (s *Server) Echo() *echo.Echo {
	return s.echo
}

// Start starts the HTTP server. Blocks until ctx is cancelled or an error occurs.
func (s *Server) Start(ctx context.Context) error {
	sc := echo.StartConfig{
		Address:    s.opts.Addr,
		HideBanner: true,
		HidePort:   true,
	}
	if s.opts.TLSCert != "" && s.opts.TLSKey != "" {
		s.logger.Info("starting ActiveSync server (TLS)", zap.String("addr", s.opts.Addr))
		return sc.StartTLS(ctx, s.echo, s.opts.TLSCert, s.opts.TLSKey)
	}
	s.logger.Info("starting ActiveSync server", zap.String("addr", s.opts.Addr))
	return sc.Start(ctx, s.echo)
}

func (s *Server) registerRoutes() {
	e := s.echo

	e.Use(s.loggingMiddleware())
	e.Use(s.recoveryMiddleware())

	// Microsoft-Server-ActiveSync endpoint
	as := e.Group("/Microsoft-Server-ActiveSync", s.basicAuthMiddleware())
	as.OPTIONS("", s.handleOptions)
	as.POST("", s.handleActiveSyncPost)

	// Autodiscover endpoints
	e.POST("/Autodiscover/Autodiscover.xml", s.handleAutodiscover, s.basicAuthMiddleware())
	e.POST("/Autodiscover/autodiscover.xml", s.handleAutodiscover, s.basicAuthMiddleware())
	e.POST("/.well-known/autodiscover/autodiscover.xml", s.handleAutodiscover, s.basicAuthMiddleware())

	// Health check
	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
}

// dispatcher returns (and lazily creates) the Dispatcher.
func (s *Server) getDispatcher() *Dispatcher {
	if s.disp == nil {
		h := NewHandler(s.backendFactory, s.deviceStore, &s.opts, s.logger)
		s.disp = NewDispatcher(h)
	}
	return s.disp
}

func (s *Server) handleActiveSyncPost(c *echo.Context) error {
	return s.getDispatcher().HandleActiveSyncPost(c)
}

func (s *Server) handleOptions(c *echo.Context) error {
	return s.getDispatcher().HandleOptions(c)
}

func (s *Server) handleAutodiscover(c *echo.Context) error {
	return s.getDispatcher().handler.HandleAutodiscover(c)
}
