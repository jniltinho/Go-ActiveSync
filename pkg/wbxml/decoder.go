package wbxml

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// TokenType identifies the kind of WBXML token.
type TokenType int

const (
	TokenTypeStartTag TokenType = iota
	TokenTypeEndTag
	TokenTypeContent
	TokenTypeOpaque
)

// Token is a single decoded WBXML token.
type Token struct {
	Type    TokenType
	Page    byte   // code page (for StartTag)
	Name    string // element name (for StartTag)
	Content []byte // for Content or Opaque
}

// Decoder decodes a stream of WBXML bytes into Tokens.
// It implements the subset of WBXML used by Microsoft ActiveSync.
type Decoder struct {
	r         io.Reader
	currentCP byte // current code page
	buf       []byte
	bufPos    int
	eof       bool

	// unget support for one-token lookahead
	pending *Token

	loopCount map[string]int
}

// MaxLoop is the maximum number of iterations allowed in WBXML decode loops to prevent DoS.
const MaxLoop = 5000

// NewDecoder creates a new WBXML decoder reading from r.
// It reads and validates the WBXML header immediately.
func NewDecoder(r io.Reader) (*Decoder, error) {
	d := &Decoder{
		r:         r,
		loopCount: make(map[string]int),
	}

	// Read full input into buffer for simplicity
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("wbxml: read input: %w", err)
	}
	d.buf = data

	if len(data) == 0 {
		return d, nil
	}

	if err := d.readHeader(); err != nil {
		// Not WBXML — reset position so caller can read raw body
		d.bufPos = 0
		return nil, err
	}
	return d, nil
}

func (d *Decoder) readHeader() error {
	version, err := d.readByte()
	if err != nil {
		return err
	}
	if version != WBXMLVersion {
		return fmt.Errorf("wbxml: unexpected version 0x%02x (expected 0x%02x)", version, WBXMLVersion)
	}

	pubID, err := d.readMBUint()
	if err != nil {
		return err
	}
	if pubID != 1 {
		return fmt.Errorf("wbxml: unexpected public ID %d", pubID)
	}

	charset, err := d.readMBUint()
	if err != nil {
		return err
	}
	if charset != Charset {
		return fmt.Errorf("wbxml: unsupported charset 0x%02x", charset)
	}

	// String table length — must be 0 for ActiveSync
	strTableLen, err := d.readMBUint()
	if err != nil {
		return err
	}
	if strTableLen != 0 {
		// Skip the string table bytes
		if err := d.skip(int(strTableLen)); err != nil {
			return err
		}
	}

	return nil
}

// Token returns the next token from the stream, or io.EOF when done.
func (d *Decoder) Token() (Token, error) {
	if d.pending != nil {
		t := *d.pending
		d.pending = nil
		return t, nil
	}
	return d.nextToken()
}

// Unget pushes a token back so it is returned by the next Token() call.
func (d *Decoder) Unget(t Token) {
	d.pending = &t
}

func (d *Decoder) nextToken() (Token, error) {
	for {
		b, err := d.readByte()
		if err != nil {
			return Token{}, err
		}

		switch b {
		case TokenSwitchPage:
			page, err := d.readByte()
			if err != nil {
				return Token{}, err
			}
			d.currentCP = page
			continue

		case TokenEnd:
			return Token{Type: TokenTypeEndTag}, nil

		case TokenStrI:
			s, err := d.readNullTermString()
			if err != nil {
				return Token{}, err
			}
			return Token{Type: TokenTypeContent, Content: []byte(s)}, nil

		case TokenOpaque:
			length, err := d.readMBUint()
			if err != nil {
				return Token{}, err
			}
			data := make([]byte, length)
			if _, err := io.ReadFull(d.reader(data), data); err != nil {
				return Token{}, fmt.Errorf("wbxml: read opaque: %w", err)
			}
			return Token{Type: TokenTypeOpaque, Content: data}, nil

		default:
			// It's a tag token, possibly with content flag
			hasContent := (b & FlagWithContent) != 0
			tagByte := b &^ FlagWithContent &^ FlagWithAttributes

			if tagByte < 0x05 {
				return Token{}, fmt.Errorf("wbxml: invalid tag token 0x%02x on page %d", b, d.currentCP)
			}

			name := LookupTag(d.currentCP, tagByte)
			if name == "" {
				name = fmt.Sprintf("Unknown_%d_%02x", d.currentCP, tagByte)
			}

			tok := Token{
				Type: TokenTypeStartTag,
				Page: d.currentCP,
				Name: name,
			}

			if !hasContent {
				// Self-closing tag — emit StartTag then immediately queue EndTag
				// Return StartTag now; EndTag will come next via pending
				endTok := Token{Type: TokenTypeEndTag}
				d.pending = &endTok
			}

			return tok, nil
		}
	}
}

// DecodeAll decodes the entire stream and returns all tokens.
func (d *Decoder) DecodeAll() ([]Token, error) {
	var tokens []Token
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
	}
	return tokens, nil
}

// --- Low-level reading helpers ---

func (d *Decoder) readByte() (byte, error) {
	if d.bufPos >= len(d.buf) {
		return 0, io.EOF
	}
	b := d.buf[d.bufPos]
	d.bufPos++
	return b, nil
}

func (d *Decoder) skip(n int) error {
	if d.bufPos+n > len(d.buf) {
		return io.ErrUnexpectedEOF
	}
	d.bufPos += n
	return nil
}

// readMBUint reads a multi-byte unsigned integer (variable-length encoding).
func (d *Decoder) readMBUint() (uint64, error) {
	var result uint64
	for range 10 {
		b, err := d.readByte()
		if err != nil {
			return 0, err
		}
		result = (result << 7) | uint64(b&0x7f)
		if b&0x80 == 0 {
			return result, nil
		}
	}
	return 0, errors.New("wbxml: MB-uint overflow")
}

func (d *Decoder) readNullTermString() (string, error) {
	var out []byte
	for {
		b, err := d.readByte()
		if err != nil {
			return "", err
		}
		if b == 0x00 {
			return string(out), nil
		}
		out = append(out, b)
	}
}

// reader implements io.Reader over an existing byte slice destination.
func (d *Decoder) reader(dst []byte) io.Reader {
	return &sliceReader{buf: d.buf, pos: &d.bufPos, dst: dst}
}

type sliceReader struct {
	buf []byte
	pos *int
	dst []byte
}

func (sr *sliceReader) Read(p []byte) (int, error) {
	if *sr.pos >= len(sr.buf) {
		return 0, io.EOF
	}
	n := copy(p, sr.buf[*sr.pos:])
	*sr.pos += n
	return n, nil
}

// Remaining returns the number of unread bytes in the buffer.
func (d *Decoder) Remaining() int {
	return len(d.buf) - d.bufPos
}

// HasMore returns true if there are more bytes to decode.
func (d *Decoder) HasMore() bool {
	return d.bufPos < len(d.buf) || d.pending != nil
}

// --- Convenience parsing helpers ---

// MustStartTag reads the next token and panics if it is not a StartTag with the given name.
func (d *Decoder) MustStartTag(name string) error {
	tok, err := d.Token()
	if err != nil {
		return fmt.Errorf("wbxml: expected <%s>, got EOF: %w", name, err)
	}
	if tok.Type != TokenTypeStartTag || tok.Name != name {
		return fmt.Errorf("wbxml: expected <%s>, got %+v", name, tok)
	}
	return nil
}

// MustEndTag reads the next token and returns an error if it is not an EndTag.
func (d *Decoder) MustEndTag() error {
	tok, err := d.Token()
	if err != nil {
		return fmt.Errorf("wbxml: expected end tag, got EOF: %w", err)
	}
	if tok.Type != TokenTypeEndTag {
		return fmt.Errorf("wbxml: expected end tag, got %+v", tok)
	}
	return nil
}

// ReadContent reads content tokens until a non-content token is found, which is ungetted.
// Returns the concatenated content bytes.
func (d *Decoder) ReadContent() ([]byte, error) {
	var out []byte
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if tok.Type == TokenTypeContent || tok.Type == TokenTypeOpaque {
			out = append(out, tok.Content...)
		} else {
			d.Unget(tok)
			break
		}
	}
	return out, nil
}

// ReadStringTag reads <name>content</name> and returns the string content.
func (d *Decoder) ReadStringTag(name string) (string, error) {
	if err := d.MustStartTag(name); err != nil {
		return "", err
	}
	content, err := d.ReadContent()
	if err != nil {
		return "", err
	}
	if err := d.MustEndTag(); err != nil {
		return "", err
	}
	return string(content), nil
}

// PeekTag peeks at the next token without consuming it.
// Returns empty string if not a StartTag or on error.
func (d *Decoder) PeekTag() string {
	tok, err := d.Token()
	if err != nil {
		return ""
	}
	d.Unget(tok)
	if tok.Type == TokenTypeStartTag {
		return tok.Name
	}
	return ""
}

// ensure binary import is used (for ReadUint32 helper)
var _ = binary.BigEndian
