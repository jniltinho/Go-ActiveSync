package wbxml

import (
	"bytes"
	"fmt"
	"io"
)

// Encoder encodes WBXML tokens to a binary stream.
// It handles code page switching automatically.
type Encoder struct {
	w         io.Writer
	currentCP byte
	buf       *bytes.Buffer
}

// NewEncoder creates a new WBXML encoder writing to w.
// Call Flush to write any buffered data after encoding is complete.
func NewEncoder(w io.Writer) *Encoder {
	e := &Encoder{
		w:   w,
		buf: &bytes.Buffer{},
	}
	e.writeHeader()
	return e
}

func (e *Encoder) writeHeader() {
	e.buf.WriteByte(WBXMLVersion) // version
	e.writeMBUint(PublicID)       // public identifier
	e.writeMBUint(Charset)        // UTF-8
	e.writeMBUint(0)              // string table length = 0
}

// StartTag emits an opening tag. If hasContent is false, it also emits EndTag immediately.
func (e *Encoder) StartTag(name string) error {
	page, token, ok := LookupToken(name)
	if !ok {
		return fmt.Errorf("wbxml: unknown element name %q", name)
	}
	e.switchPageIfNeeded(page)
	// Emit tag with content flag set; caller must emit EndTag
	e.buf.WriteByte(token | FlagWithContent)
	return nil
}

// EndTag emits a closing tag (WBXML END token).
func (e *Encoder) EndTag() {
	e.buf.WriteByte(TokenEnd)
}

// EmptyTag emits a tag with no content (start + end in one token).
func (e *Encoder) EmptyTag(name string) error {
	page, token, ok := LookupToken(name)
	if !ok {
		return fmt.Errorf("wbxml: unknown element name %q", name)
	}
	e.switchPageIfNeeded(page)
	// Tag without content flag
	e.buf.WriteByte(token)
	return nil
}

// Content emits inline string content (STR_I encoding).
func (e *Encoder) Content(s string) {
	if len(s) == 0 {
		return
	}
	e.buf.WriteByte(TokenStrI)
	e.buf.WriteString(s)
	e.buf.WriteByte(0x00) // null terminator
}

// Opaque emits binary opaque data.
func (e *Encoder) Opaque(data []byte) {
	if len(data) == 0 {
		return
	}
	e.buf.WriteByte(TokenOpaque)
	e.writeMBUint(uint64(len(data)))
	e.buf.Write(data)
}

// StringElement emits <name>value</name> as a shorthand.
func (e *Encoder) StringElement(name, value string) error {
	if err := e.StartTag(name); err != nil {
		return err
	}
	e.Content(value)
	e.EndTag()
	return nil
}

// Flush writes all buffered bytes to the underlying writer.
func (e *Encoder) Flush() error {
	_, err := e.w.Write(e.buf.Bytes())
	return err
}

// Bytes returns the encoded bytes without writing to the writer.
func (e *Encoder) Bytes() []byte {
	return e.buf.Bytes()
}

func (e *Encoder) switchPageIfNeeded(page byte) {
	if page != e.currentCP {
		e.buf.WriteByte(TokenSwitchPage)
		e.buf.WriteByte(page)
		e.currentCP = page
	}
}

// writeMBUint writes a multi-byte unsigned integer.
func (e *Encoder) writeMBUint(v uint64) {
	if v == 0 {
		e.buf.WriteByte(0x00)
		return
	}
	var tmp [10]byte
	n := 0
	for v > 0 {
		tmp[n] = byte(v & 0x7f)
		v >>= 7
		n++
	}
	// Write in big-endian order, setting continuation bits
	for i := n - 1; i >= 0; i-- {
		if i > 0 {
			e.buf.WriteByte(tmp[i] | 0x80)
		} else {
			e.buf.WriteByte(tmp[i])
		}
	}
}
