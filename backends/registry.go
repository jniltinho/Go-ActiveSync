// Package backends provides a factory that creates the correct activesync.Backend
// implementation based on the configuration backend.type value.
package backends

import (
	"fmt"

	"github.com/jniltinho/Go-ActiveSync/backends/caldav"
	"github.com/jniltinho/Go-ActiveSync/backends/carddav"
	"github.com/jniltinho/Go-ActiveSync/backends/combined"
	"github.com/jniltinho/Go-ActiveSync/backends/imap"
	"github.com/jniltinho/Go-ActiveSync/backends/kopano"
	"github.com/jniltinho/Go-ActiveSync/backends/maildir"
	"github.com/jniltinho/Go-ActiveSync/backends/openxchange"
	"github.com/jniltinho/Go-ActiveSync/backends/zimbra"
	"github.com/jniltinho/Go-ActiveSync/config"
	"github.com/jniltinho/Go-ActiveSync/pkg/activesync"
	"go.uber.org/zap"
)

// NewFactory returns an activesync.BackendFactory for the configured driver type.
func NewFactory(cfg *config.Config, logger *zap.Logger) (activesync.BackendFactory, error) {
	switch cfg.Backend.Type {
	case "imap":
		return imap.NewFactory(&cfg.Backend.IMAP, logger), nil

	case "maildir":
		return maildir.NewFactory(&cfg.Backend.Maildir, logger), nil

	case "carddav":
		return carddav.NewFactory(&cfg.Backend.CardDAV, logger), nil

	case "caldav":
		return caldav.NewFactory(&cfg.Backend.CalDAV, logger), nil

	case "combined":
		return combined.NewFactory(&cfg.Backend.Combined, logger), nil

	case "zimbra":
		return zimbra.NewFactory(&cfg.Backend.Zimbra, logger), nil

	case "kopano", "zarafa":
		return kopano.NewFactory(&cfg.Backend.Kopano, logger), nil

	case "openxchange":
		return openxchange.NewFactory(&cfg.Backend.OpenXchange, logger), nil

	default:
		return nil, fmt.Errorf("unknown backend type %q", cfg.Backend.Type)
	}
}
