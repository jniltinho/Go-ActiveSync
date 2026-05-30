package wbxml_test

import (
	"bytes"
	"testing"

	"github.com/jniltinho/Go-ActiveSync/pkg/wbxml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildWBXML constructs a minimal WBXML byte sequence for testing.
// Header: version=0x03, pubID=0x01 (MB), charset=0x6A (MB), strTableLen=0x00
// Then token sequence.
func buildWBXML(tokens ...byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x03, 0x01, 0x6A, 0x00}) // WBXML header
	buf.Write(tokens)
	return buf.Bytes()
}

func TestDecoder_FolderSyncRequest(t *testing.T) {
	// Minimal FolderSync request: <FolderSync><SyncKey>0</SyncKey></FolderSync>
	// FolderSync = page 7, token 0x16 | 0x40 = 0x56
	// SyncKey    = page 7, token 0x12 | 0x40 = 0x52
	// Content "0" = STR_I (0x03) "0" 0x00
	// END = 0x01

	data := buildWBXML(
		wbxml.TokenSwitchPage, 0x07, // switch to page 7
		0x56,               // FolderSync with content
		0x52,               // SyncKey with content
		0x03, '0', 0x00,    // "0"
		0x01,               // end SyncKey
		0x01,               // end FolderSync
	)

	dec, err := wbxml.NewDecoder(bytes.NewReader(data))
	require.NoError(t, err)

	tokens, err := dec.DecodeAll()
	require.NoError(t, err)

	require.Len(t, tokens, 5)
	assert.Equal(t, wbxml.TokenTypeStartTag, tokens[0].Type)
	assert.Equal(t, "FolderSync", tokens[0].Name)
	assert.Equal(t, byte(7), tokens[0].Page)

	assert.Equal(t, wbxml.TokenTypeStartTag, tokens[1].Type)
	assert.Equal(t, "SyncKey", tokens[1].Name)

	assert.Equal(t, wbxml.TokenTypeContent, tokens[2].Type)
	assert.Equal(t, "0", string(tokens[2].Content))

	assert.Equal(t, wbxml.TokenTypeEndTag, tokens[3].Type)
	assert.Equal(t, wbxml.TokenTypeEndTag, tokens[4].Type)
}

func TestEncoder_RoundTrip(t *testing.T) {
	// Encode <FolderSync><SyncKey>0</SyncKey></FolderSync> and decode it back.
	var buf bytes.Buffer
	enc := wbxml.NewEncoder(&buf)
	require.NoError(t, enc.StartTag("FolderSync"))
	require.NoError(t, enc.StringElement("SyncKey", "0"))
	enc.EndTag() // FolderSync
	require.NoError(t, enc.Flush())

	dec, err := wbxml.NewDecoder(bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)

	tokens, err := dec.DecodeAll()
	require.NoError(t, err)

	names := make([]string, 0)
	for _, tok := range tokens {
		if tok.Type == wbxml.TokenTypeStartTag {
			names = append(names, tok.Name)
		}
	}
	assert.Equal(t, []string{"FolderSync", "SyncKey"}, names)
}

func TestEncoder_OpaqueData(t *testing.T) {
	payload := []byte{0xDE, 0xAD, 0xBE, 0xEF}
	var buf bytes.Buffer
	enc := wbxml.NewEncoder(&buf)
	require.NoError(t, enc.StartTag("FolderSync"))
	enc.Opaque(payload)
	enc.EndTag()
	require.NoError(t, enc.Flush())

	dec, err := wbxml.NewDecoder(bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)
	tokens, err := dec.DecodeAll()
	require.NoError(t, err)

	var opaque *wbxml.Token
	for i := range tokens {
		if tokens[i].Type == wbxml.TokenTypeOpaque {
			opaque = &tokens[i]
		}
	}
	require.NotNil(t, opaque)
	assert.Equal(t, payload, opaque.Content)
}

func TestLookupTag_AllPages(t *testing.T) {
	// Verify a few tags across different pages
	cases := []struct {
		page  byte
		token byte
		want  string
	}{
		{0, 0x05, "Synchronize"},
		{7, 0x16, "FolderSync"},
		{13, 0x05, "Ping"},
		{14, 0x05, "Provision"},
		{17, 0x0a, "Body"},
	}
	for _, c := range cases {
		got := wbxml.LookupTag(c.page, c.token)
		assert.Equal(t, c.want, got, "page=%d token=0x%02x", c.page, c.token)
	}
}

func TestLookupToken_Found(t *testing.T) {
	page, token, ok := wbxml.LookupToken("FolderSync")
	assert.True(t, ok)
	assert.Equal(t, byte(7), page)
	assert.Equal(t, byte(0x16), token)
}

func TestDecoder_EmptyBody(t *testing.T) {
	_, err := wbxml.NewDecoder(bytes.NewReader([]byte{}))
	require.NoError(t, err)
}

func TestDecoder_InvalidVersion(t *testing.T) {
	data := []byte{0x02, 0x01, 0x6A, 0x00}
	_, err := wbxml.NewDecoder(bytes.NewReader(data))
	assert.Error(t, err)
}
