package xmltree

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
)

// MaxDepth limits nesting, so a malicious file cannot blow up the stack.
const MaxDepth = 2048

var (
	// ErrMalformed: the XML is not well formed.
	ErrMalformed = errors.New("lauda: malformed xml")
	// ErrDTD: a DOCTYPE that declares its own content (entities and the like),
	// which is the door for "billion laughs" style attacks.
	ErrDTD = errors.New("lauda: xml with DOCTYPE declarations is not accepted")
	// ErrTooDeep: nesting beyond MaxDepth.
	ErrTooDeep = errors.New("lauda: xml nested too deeply")
)

// Document is a whole XML file: what comes before the root element
// (declaration, comments), the root, and what comes after it.
type Document struct {
	bom    []byte
	before []*Node
	root   *Node
	after  []*Node
}

// Root is the main element of the document.
func (d *Document) Root() *Node { return d.root }

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Parse reads the whole XML. It uses RawToken, which returns prefixes as they
// are in the file; that is why open/close matching is checked here.
func Parse(data []byte) (*Document, error) {
	doc := &Document{}
	// Our own copy: nodes point into these bytes.
	data = bytes.Clone(data)
	if bytes.HasPrefix(data, utf8BOM) {
		doc.bom, data = data[:len(utf8BOM)], data[len(utf8BOM):]
	}

	decoder := xml.NewDecoder(bytes.NewReader(data))
	var open []*Node // stack of elements still open
	var offset int64

	// add hangs the node on the open element or, outside the root, on the document.
	add := func(node *Node) {
		switch {
		case len(open) > 0:
			parent := open[len(open)-1]
			node.parent, node.at = parent, len(parent.children)
			parent.children = append(parent.children, node)
		case doc.root == nil:
			doc.before = append(doc.before, node)
		default:
			doc.after = append(doc.after, node)
		}
	}

	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		// The slice of the file that produced this token.
		end := decoder.InputOffset()
		raw := data[offset:end:end]
		offset = end

		switch t := token.(type) {
		case xml.StartElement:
			node := &Node{
				kind:        ElementKind,
				name:        Name{Prefix: t.Name.Space, Local: t.Name.Local},
				rawStart:    raw,
				selfClosing: bytes.HasSuffix(raw, []byte("/>")),
			}
			for _, a := range t.Attr {
				node.attrs = append(node.attrs, Attr{Name: Name{Prefix: a.Name.Space, Local: a.Name.Local}, Value: a.Value})
			}
			if len(open) == 0 {
				if doc.root != nil {
					return nil, fmt.Errorf("%w: more than one root element", ErrMalformed)
				}
				doc.root = node
			} else {
				add(node)
			}
			if len(open) >= MaxDepth {
				return nil, ErrTooDeep
			}
			open = append(open, node)

		case xml.EndElement:
			name := Name{Prefix: t.Name.Space, Local: t.Name.Local}
			if len(open) == 0 || open[len(open)-1].name != name {
				return nil, fmt.Errorf("%w: unexpected closing </%s>", ErrMalformed, name)
			}
			// For <a/> the decoder makes up the closing tag, with an empty slice.
			open[len(open)-1].rawEnd = raw
			open = open[:len(open)-1]

		case xml.CharData:
			if len(open) == 0 && len(bytes.TrimSpace(t)) > 0 {
				return nil, fmt.Errorf("%w: text outside the root element", ErrMalformed)
			}
			add(&Node{kind: TextKind, text: string(t), rawStart: raw})

		case xml.Comment:
			add(&Node{kind: CommentKind, text: string(t), rawStart: raw})

		case xml.ProcInst:
			add(&Node{kind: ProcInstKind, text: string(t.Inst), name: Name{Local: t.Target}, rawStart: raw})

		case xml.Directive:
			// Formulas inside older .odt files start with a DOCTYPE that only
			// names an external DTD. It is kept as it is and never fetched. One
			// with an internal subset "[...]" is refused.
			if len(open) > 0 || doc.root != nil || !bytes.HasPrefix(t, []byte("DOCTYPE")) || bytes.ContainsRune(t, '[') {
				return nil, ErrDTD
			}
			add(&Node{kind: DirectiveKind, text: string(t), rawStart: raw})
		}
	}

	if doc.root == nil || len(open) > 0 {
		return nil, fmt.Errorf("%w: incomplete document", ErrMalformed)
	}
	return doc, nil
}
