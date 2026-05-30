package activesync

import (
	"encoding/xml"
	"net/http"

	"github.com/labstack/echo/v5"
)

// autodiscoverRequest is the incoming XML payload from the client.
type autodiscoverRequest struct {
	XMLName xml.Name `xml:"Autodiscover"`
	Request struct {
		EmailAddress string `xml:"EMailAddress"`
		Schema       string `xml:"AcceptableResponseSchema"`
	} `xml:"Request"`
}

// autodiscoverResponse is the outgoing XML payload.
type autodiscoverResponse struct {
	XMLName  xml.Name `xml:"Autodiscover"`
	Xmlns    string   `xml:"xmlns,attr"`
	Response struct {
		Culture string `xml:"Culture"`
		User    struct {
			DisplayName  string `xml:"DisplayName"`
			EMailAddress string `xml:"EMailAddress"`
		} `xml:"User"`
		Action struct {
			Settings struct {
				Server []autodiscoverServer `xml:"Server"`
			} `xml:"Settings"`
		} `xml:"Action"`
	} `xml:"Response"`
}

type autodiscoverServer struct {
	Type                  string `xml:"Type"`
	Url                   string `xml:"Url"`
	Name                  string `xml:"Name"`
	ServerData            string `xml:"ServerData,omitempty"`
	MobileSync            string `xml:"MobileSync,omitempty"`
}

// HandleAutodiscover responds to Exchange Autodiscover requests.
// It returns the server URL for ActiveSync configuration.
func (h *Handler) HandleAutodiscover(c *echo.Context) error {
	var req autodiscoverRequest
	if err := xml.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}

	host := c.Request().Host
	if host == "" {
		host = "localhost"
	}
	scheme := "https"
	if c.Request().TLS == nil {
		scheme = "http"
	}
	serverURL := scheme + "://" + host + "/Microsoft-Server-ActiveSync"

	resp := autodiscoverResponse{
		Xmlns: "http://schemas.microsoft.com/exchange/autodiscover/responseschema/2006",
	}
	resp.Response.Culture = "en:en"
	resp.Response.User.DisplayName = req.Request.EmailAddress
	resp.Response.User.EMailAddress = req.Request.EmailAddress
	resp.Response.Action.Settings.Server = []autodiscoverServer{
		{
			Type:        "MobileSync",
			Url:         serverURL,
			Name:        serverURL,
			MobileSync:  serverURL,
		},
	}

	c.Response().Header().Set("Content-Type", "text/xml; charset=utf-8")
	return xml.NewEncoder(c.Response()).Encode(resp)
}
