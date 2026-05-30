package activesync

import (
	"fmt"
	"net/http"

	"github.com/jniltinho/Go-ActiveSync/pkg/protocol"
	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"
)

// HandleSearch processes a Search command.
func (h *Handler) HandleSearch(c *echo.Context, backend Backend, _ *DeviceState) error {
	ctx := c.Request().Context()

	dec, err := decodeRequest(c)
	if err != nil || dec == nil {
		return c.NoContent(http.StatusBadRequest)
	}

	query := &SearchQuery{
		RangeEnd: 99, // default: return up to 100 results
	}

	if err := dec.MustStartTag("Search"); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	for dec.PeekTag() != "" {
		switch dec.PeekTag() {
		case "Store":
			_ = dec.MustStartTag("Store")
			for dec.PeekTag() != "" {
				switch dec.PeekTag() {
				case "Name":
					query.StoreName, _ = dec.ReadStringTag("Name")
				case "Query":
					query.FreeText, _ = dec.ReadStringTag("Query")
				case "Options":
					_ = dec.MustStartTag("Options")
					for dec.PeekTag() != "" {
						switch dec.PeekTag() {
						case "Range":
							r, _ := dec.ReadStringTag("Range")
							fmt.Sscanf(r, "%d-%d", &query.RangeStart, &query.RangeEnd)
						case "DeepTraversal":
							query.DeepTraversal = true
							_ = dec.MustStartTag("DeepTraversal")
							_ = dec.MustEndTag()
						default:
							tok, _ := dec.Token()
							if tok.Type == wbxml.TokenTypeStartTag {
								_, _ = dec.ReadContent()
								_ = dec.MustEndTag()
							}
						}
					}
					_ = dec.MustEndTag() // Options
				default:
					tok, _ := dec.Token()
					if tok.Type == wbxml.TokenTypeStartTag {
						_, _ = dec.ReadContent()
						_ = dec.MustEndTag()
					}
				}
			}
			_ = dec.MustEndTag() // Store
		default:
			tok, _ := dec.Token()
			if tok.Type == wbxml.TokenTypeStartTag {
				_, _ = dec.ReadContent()
				_ = dec.MustEndTag()
			}
		}
	}

	results, total, err := backend.Search(ctx, query)
	if err != nil {
		h.logger.Error("Search: backend error", zap.Error(err))
		return writeSearchError(c, protocol.SearchServerError)
	}

	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Search")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.SearchSuccess))
	_ = enc.StartTag("Response")
	_ = enc.StartTag("Store")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", protocol.SearchSuccess))
	_ = enc.StringElement("Total", fmt.Sprintf("%d", total))
	rangeStr := fmt.Sprintf("%d-%d", query.RangeStart, query.RangeStart+len(results)-1)
	if len(results) > 0 {
		_ = enc.StringElement("Range", rangeStr)
	}

	for _, r := range results {
		_ = enc.StartTag("Result")
		_ = enc.StringElement("LongId", r.LongID)
		enc.EndTag() // Result
	}

	enc.EndTag() // Store
	enc.EndTag() // Response
	enc.EndTag() // Search

	return writeWBXML(c, enc)
}

func writeSearchError(c *echo.Context, status protocol.SearchStatus) error {
	enc := wbxml.NewEncoder(nil)
	_ = enc.StartTag("Search")
	_ = enc.StringElement("Status", fmt.Sprintf("%d", status))
	enc.EndTag()
	return writeWBXML(c, enc)
}
