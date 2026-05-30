// Command client is a command-line test client for the Go-ActiveSync server.
//
// It exercises the core ActiveSync commands using real WBXML encoding:
//
//	client options      - HTTP OPTIONS (capability discovery)
//	client provision    - Exchange device security policy (Phase 1 + 2)
//	client foldersync   - Sync the folder hierarchy
//	client sync         - Sync items in a folder
//	client ping         - Long-poll for changes
//	client estimate     - Get item count estimate
//
// Global flags:
//
//	-server   server base URL (default "http://localhost:8080")
//	-user     username for Basic Auth (default "testuser")
//	-pass     password for Basic Auth (default "testpass")
//	-device   device ID (default "GoASTestClient001")
//	-verbose  print raw WBXML bytes
package main

import (
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
)

var (
	serverURL  string
	username   string
	password   string
	deviceID   string
	deviceType string
	verbose    bool
	httpClient = &http.Client{Timeout: 60 * time.Second}
)

func main() {
	flag.StringVar(&serverURL, "server", "http://localhost:8080", "ActiveSync server base URL")
	flag.StringVar(&username, "user", "testuser", "username")
	flag.StringVar(&password, "pass", "testpass", "password")
	flag.StringVar(&deviceID, "device", "GoASTestClient001", "device ID")
	flag.StringVar(&deviceType, "dtype", "GoClient", "device type")
	flag.BoolVar(&verbose, "verbose", false, "print raw WBXML tokens")
	flag.Parse()

	if flag.NArg() == 0 {
		fmt.Println("Usage: client [flags] <command>")
		fmt.Println("Commands: options, provision, foldersync, sync, ping, estimate")
		flag.PrintDefaults()
		os.Exit(1)
	}

	cmd := flag.Arg(0)
	var err error
	switch cmd {
	case "options":
		err = cmdOptions()
	case "provision":
		err = cmdProvision()
	case "foldersync":
		err = cmdFolderSync()
	case "sync":
		folder := "inbox"
		if flag.NArg() > 1 {
			folder = flag.Arg(1)
		}
		err = cmdSync(folder)
	case "ping":
		err = cmdPing()
	case "estimate":
		folder := "inbox"
		if flag.NArg() > 1 {
			folder = flag.Arg(1)
		}
		err = cmdGetItemEstimate(folder)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// --- Command implementations ---

func cmdOptions() error {
	fmt.Println("=== OPTIONS ===")
	req, _ := http.NewRequest(http.MethodOptions, asURL(""), nil)
	addAuthHeader(req)

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	fmt.Printf("Status: %s\n", resp.Status)
	for _, h := range []string{
		"Ms-Server-Activesync",
		"Ms-Asprotocolversions",
		"Ms-Asprotocolcommands",
		"X-Aspnet-Version",
	} {
		if v := resp.Header.Get(h); v != "" {
			fmt.Printf("%-35s %s\n", h+":", v)
		}
	}
	return nil
}

func cmdProvision() error {
	fmt.Println("=== PROVISION (Phase 1: request policy) ===")

	// Build <Provision><Policies><Policy><PolicyType>MS-EAS-Provisioning-WBXML</PolicyType></Policy></Policies></Provision>
	enc := wbxml.NewEncoder(nil)
	mustStart(enc, "Provision")
	mustStart(enc, "Policies")
	mustStart(enc, "Policy")
	mustStringElem(enc, "PolicyType", "MS-EAS-Provisioning-WBXML")
	enc.EndTag() // Policy
	enc.EndTag() // Policies
	enc.EndTag() // Provision

	resp, body, err := postWBXML("Provision", enc.Bytes())
	if err != nil {
		return err
	}
	fmt.Printf("Status: %s\n", resp.Status)

	dec, err := wbxml.NewDecoder(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	printTokens(dec)
	return nil
}

func cmdFolderSync() error {
	fmt.Println("=== FOLDERSYNC (SyncKey=0, full hierarchy) ===")

	enc := wbxml.NewEncoder(nil)
	mustStart(enc, "FolderSync")
	mustStringElem(enc, "SyncKey", "0")
	enc.EndTag()

	resp, body, err := postWBXML("FolderSync", enc.Bytes())
	if err != nil {
		return err
	}
	fmt.Printf("Status: %s\n", resp.Status)

	dec, err := wbxml.NewDecoder(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	printTokens(dec)
	return nil
}

func cmdSync(folderID string) error {
	fmt.Printf("=== SYNC (folder=%s, SyncKey=0) ===\n", folderID)

	enc := wbxml.NewEncoder(nil)
	mustStart(enc, "Synchronize")
	mustStart(enc, "Folders")
	mustStart(enc, "Folder")
	mustStringElem(enc, "SyncKey", "0")
	mustStringElem(enc, "FolderId", folderID)
	mustStringElem(enc, "WindowSize", "100")
	mustStart(enc, "GetChanges")
	enc.EndTag() // GetChanges (empty)
	enc.EndTag() // Folder
	enc.EndTag() // Folders
	enc.EndTag() // Synchronize

	resp, body, err := postWBXML("Sync", enc.Bytes())
	if err != nil {
		return err
	}
	fmt.Printf("Status: %s\n", resp.Status)

	dec, err := wbxml.NewDecoder(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	printTokens(dec)
	return nil
}

func cmdPing() error {
	fmt.Println("=== PING (heartbeat=30s, folder=inbox) ===")

	enc := wbxml.NewEncoder(nil)
	mustStart(enc, "Ping")
	mustStringElem(enc, "HeartbeatInterval", "30")
	mustStart(enc, "Folders")
	mustStart(enc, "Folder")
	mustStringElem(enc, "Id", "inbox")
	mustStringElem(enc, "Class", "Email")
	enc.EndTag() // Folder
	enc.EndTag() // Folders
	enc.EndTag() // Ping

	fmt.Println("(Waiting up to 30 seconds for server response...)")
	resp, body, err := postWBXML("Ping", enc.Bytes())
	if err != nil {
		return err
	}
	fmt.Printf("Status: %s\n", resp.Status)

	dec, err := wbxml.NewDecoder(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	printTokens(dec)
	return nil
}

func cmdGetItemEstimate(folderID string) error {
	fmt.Printf("=== GETITEMESTIMATE (folder=%s) ===\n", folderID)

	enc := wbxml.NewEncoder(nil)
	mustStart(enc, "GetItemEstimate")
	mustStart(enc, "Folders")
	mustStart(enc, "Folder")
	mustStringElem(enc, "FolderId", folderID)
	mustStringElem(enc, "SyncKey", "0")
	enc.EndTag() // Folder
	enc.EndTag() // Folders
	enc.EndTag() // GetItemEstimate

	resp, body, err := postWBXML("GetItemEstimate", enc.Bytes())
	if err != nil {
		return err
	}
	fmt.Printf("Status: %s\n", resp.Status)

	dec, err := wbxml.NewDecoder(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	printTokens(dec)
	return nil
}

// --- HTTP helpers ---

func asURL(extra string) string {
	base := strings.TrimRight(serverURL, "/")
	return base + "/Microsoft-Server-ActiveSync" + extra
}

func asURLWithParams(cmd string) string {
	return fmt.Sprintf("%s?Cmd=%s&User=%s&DeviceId=%s&DeviceType=%s",
		asURL(""), cmd, username, deviceID, deviceType)
}

func addAuthHeader(req *http.Request) {
	creds := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	req.Header.Set("Authorization", "Basic "+creds)
}

func postWBXML(cmd string, body []byte) (*http.Response, []byte, error) {
	if verbose {
		fmt.Printf("[verbose] Sending %d bytes WBXML for %s\n", len(body), cmd)
	}

	req, err := http.NewRequest(http.MethodPost, asURLWithParams(cmd), bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	addAuthHeader(req)
	req.Header.Set("Content-Type", "application/vnd.ms-sync.wbxml")
	req.Header.Set("MS-ASProtocolVersion", "14.1")
	req.Header.Set("User-Agent", "Go-ActiveSync-Client/1.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp, nil, err
	}

	if verbose {
		fmt.Printf("[verbose] Response %d bytes\n", len(respBody))
	}

	return resp, respBody, nil
}

// --- Encoding helpers ---

func mustStart(enc *wbxml.Encoder, name string) {
	if err := enc.StartTag(name); err != nil {
		fmt.Fprintf(os.Stderr, "WBXML StartTag %q: %v\n", name, err)
		os.Exit(1)
	}
}

func mustStringElem(enc *wbxml.Encoder, name, value string) {
	if err := enc.StringElement(name, value); err != nil {
		fmt.Fprintf(os.Stderr, "WBXML StringElement %q: %v\n", name, err)
		os.Exit(1)
	}
}

// --- Pretty-print helpers ---

func printTokens(dec *wbxml.Decoder) {
	tokens, err := dec.DecodeAll()
	if err != nil {
		fmt.Printf("[decode error: %v]\n", err)
		return
	}

	indent := 0
	for _, tok := range tokens {
		switch tok.Type {
		case wbxml.TokenTypeStartTag:
			fmt.Printf("%s<%s>\n", strings.Repeat("  ", indent), tok.Name)
			indent++
		case wbxml.TokenTypeEndTag:
			indent--
			if indent < 0 {
				indent = 0
			}
		case wbxml.TokenTypeContent:
			fmt.Printf("%s%s\n", strings.Repeat("  ", indent), string(tok.Content))
		case wbxml.TokenTypeOpaque:
			fmt.Printf("%s[opaque: %d bytes]\n", strings.Repeat("  ", indent), len(tok.Content))
		}
	}
}
