package confluence

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// object is one entry of entities.xml, whatever it is about.
type object struct {
	class string
	id    string
	// values has plain properties, and the id that a property refers to.
	values map[string]string
	// lists has the ids in each collection. Their order means nothing.
	lists map[string][]string
}

// readObjects calls each with every object in the file. Objects come in any order.
func readObjects(r io.Reader, each func(*object) error) error {
	limited := &limiter{r: r, left: maxValue}
	d := xml.NewDecoder(limited)
	next := func() (xml.Token, error) {
		t, err := d.Token()
		limited.left = maxValue
		return t, err
	}
	root := false
	for {
		t, err := next()
		if err == io.EOF && root {
			return nil
		}
		if err != nil {
			return explain(err)
		}
		start, ok := t.(xml.StartElement)
		switch {
		case !ok:
		case !root && start.Name.Local != "hibernate-generic":
			return errors.New("entities.xml isn't from a Confluence export: it doesn't start with hibernate-generic")
		case !root:
			root = true
		case start.Name.Local == "object":
			o, err := readObject(next, start)
			if err != nil {
				return explain(err)
			}
			if err := each(o); err != nil {
				return err
			}
		default:
			if err := d.Skip(); err != nil {
				return explain(err)
			}
		}
	}
}

func explain(err error) error {
	var syntax *xml.SyntaxError
	if errors.Is(err, io.ErrUnexpectedEOF) || err == io.EOF || errors.As(err, &syntax) && syntax.Msg == "unexpected EOF" {
		return errors.New("entities.xml ends too early: the export is incomplete")
	}
	return fmt.Errorf("entities.xml can't be read: %w", err)
}

func attribute(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// readObject reads up to the end of an object. An id in it belongs to the
// property or collection around it, or else to the object.
func readObject(next func() (xml.Token, error), start xml.StartElement) (*object, error) {
	o := &object{class: attribute(start, "class"), values: map[string]string{}, lists: map[string][]string{}}
	type level struct{ element, name string }
	var inside []level
	var text strings.Builder
	for {
		t, err := next()
		if err != nil {
			return nil, err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if len(inside) == 20 {
				return nil, errors.New("an object is nested too deeply")
			}
			inside = append(inside, level{t.Name.Local, attribute(t, "name")})
			text.Reset()
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if len(inside) == 0 {
				return o, nil
			}
			at := inside[len(inside)-1]
			inside = inside[:len(inside)-1]
			switch {
			case at.element == "id" && len(inside) == 0:
				o.id = strings.TrimSpace(text.String())
			case at.element == "id" && inside[0].element == "property":
				o.values[inside[0].name] = strings.TrimSpace(text.String())
			case at.element == "id" && inside[0].element == "collection":
				o.lists[inside[0].name] = append(o.lists[inside[0].name], strings.TrimSpace(text.String()))
			case at.element == "property" && len(inside) == 0:
				if _, refers := o.values[at.name]; !refers {
					o.values[at.name] = text.String()
				}
			}
			text.Reset()
		}
	}
}
