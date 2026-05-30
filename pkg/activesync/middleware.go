package activesync

import (
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

const (
	ctxKeyUsername = "as_username"
	ctxKeyDomain   = "as_domain"
	ctxKeyPassword = "as_password"
	ctxKeyDeviceID = "as_device_id"
)

func (s *Server) basicAuthMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			auth := c.Request().Header.Get("Authorization")
			if auth == "" {
				c.Response().Header().Set("WWW-Authenticate", `Basic realm="ActiveSync"`)
				return c.NoContent(http.StatusUnauthorized)
			}
			if !strings.HasPrefix(auth, "Basic ") {
				return c.NoContent(http.StatusUnauthorized)
			}
			decoded, err := base64.StdEncoding.DecodeString(auth[6:])
			if err != nil {
				return c.NoContent(http.StatusUnauthorized)
			}
			parts := strings.SplitN(string(decoded), ":", 2)
			if len(parts) != 2 {
				return c.NoContent(http.StatusUnauthorized)
			}
			username, password := parts[0], parts[1]
			domain := ""
			if idx := strings.Index(username, "\\"); idx >= 0 {
				domain = username[:idx]
				username = username[idx+1:]
			}
			c.Set(ctxKeyUsername, username)
			c.Set(ctxKeyDomain, domain)
			c.Set(ctxKeyPassword, password)
			return next(c)
		}
	}
}

func (s *Server) loggingMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()
			err := next(c)
			duration := time.Since(start)

			echoRes, _ := echo.UnwrapResponse(c.Response())
			status := 200
			if echoRes != nil {
				status = echoRes.Status
			}

			req := c.Request()
			s.logger.Info("as-request",
				zap.String("method", req.Method),
				zap.String("path", req.URL.Path),
				zap.String("query", req.URL.RawQuery),
				zap.Int("status", status),
				zap.Duration("latency", duration),
				zap.String("ip", c.RealIP()),
			)
			return err
		}
	}
}

func (s *Server) recoveryMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			defer func() {
				if r := recover(); r != nil {
					s.logger.Error("panic recovered", zap.Any("panic", r))
					err = c.NoContent(http.StatusInternalServerError)
				}
			}()
			return next(c)
		}
	}
}

// credentials returns auth credentials stored by basicAuthMiddleware.
func credentials(c *echo.Context) (username, domain, password string) {
	username, _ = c.Get(ctxKeyUsername).(string)
	domain, _ = c.Get(ctxKeyDomain).(string)
	password, _ = c.Get(ctxKeyPassword).(string)
	return
}
