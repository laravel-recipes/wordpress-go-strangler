package wordpress

import (
	"fmt"
	"strconv"
	"strings"
)

// Unserialize reads PHP's serialize() format for plain values, which is how
// WordPress stores arrays in wp_options, wp_usermeta and wp_postmeta: null,
// booleans, integers (int64), floats, strings and arrays. Every array becomes
// a map[string]any keyed by its keys as strings. Objects are refused: writing
// them back from Go is the risky case, so reading them should be a decision.
func Unserialize(data string) (any, error) {
	p := &parser{data: data}
	v, err := p.value()
	if err == nil && p.pos != len(data) {
		err = fmt.Errorf("unserialize: trailing data at %d", p.pos)
	}
	return v, err
}

type parser struct {
	data string
	pos  int
}

func (p *parser) fail(msg string) error {
	return fmt.Errorf("unserialize: %s at %d", msg, p.pos)
}

// until returns the text up to sep and moves past sep.
func (p *parser) until(sep byte) (string, error) {
	i := strings.IndexByte(p.data[p.pos:], sep)
	if i < 0 {
		return "", p.fail("missing " + string(sep))
	}
	s := p.data[p.pos : p.pos+i]
	p.pos += i + 1
	return s, nil
}

func (p *parser) value() (any, error) {
	if p.pos+1 >= len(p.data) {
		return nil, p.fail("unexpected end")
	}
	kind := p.data[p.pos]
	if kind == 'N' && p.data[p.pos+1] == ';' {
		p.pos += 2
		return nil, nil
	}
	if p.data[p.pos+1] != ':' {
		return nil, p.fail("bad type")
	}
	p.pos += 2
	switch kind {
	case 'b', 'i', 'd':
		s, err := p.until(';')
		if err != nil {
			return nil, err
		}
		switch kind {
		case 'b':
			return s == "1", nil
		case 'i':
			return strconv.ParseInt(s, 10, 64)
		default:
			return strconv.ParseFloat(s, 64)
		}
	case 's':
		n, err := p.length(':')
		if err != nil {
			return nil, err
		}
		if p.pos+n+2 > len(p.data) || p.data[p.pos] != '"' || p.data[p.pos+n+1] != '"' || p.data[p.pos+n+2] != ';' {
			return nil, p.fail("bad string")
		}
		s := p.data[p.pos+1 : p.pos+n+1]
		p.pos += n + 3
		return s, nil
	case 'a':
		n, err := p.length(':')
		if err != nil {
			return nil, err
		}
		if p.pos >= len(p.data) || p.data[p.pos] != '{' {
			return nil, p.fail("missing {")
		}
		p.pos++
		m := make(map[string]any, n)
		for range n {
			k, err := p.value()
			if err != nil {
				return nil, err
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			switch k := k.(type) {
			case string:
				m[k] = v
			case int64:
				m[strconv.FormatInt(k, 10)] = v
			default:
				return nil, p.fail("bad array key")
			}
		}
		if p.pos >= len(p.data) || p.data[p.pos] != '}' {
			return nil, p.fail("missing }")
		}
		p.pos++
		return m, nil
	}
	return nil, p.fail("unsupported type " + string(kind))
}

func (p *parser) length(sep byte) (int, error) {
	s, err := p.until(sep)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, p.fail("bad length")
	}
	return n, nil
}
