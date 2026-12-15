// Package luasv reads and writes the Lua the game uses for SavedVariables: assignments of tables, strings, numbers,
// booleans and nil, which is all the game writes. It is not a Lua interpreter.
package luasv

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// A Lua table. Keys are string, float64 or bool; Lua's array part is stored under float64 keys 1..n.
type Table map[any]any

// Reads every top-level `name = value` assignment in src.
func Parse(src []byte) (map[string]any, error) {
	p := &parser{src: src}
	out := map[string]any{}
	for {
		p.space()
		if p.pos >= len(p.src) {
			return out, nil
		}
		name := p.ident()
		if name == "" {
			return nil, p.errorf("expected a variable name")
		}
		p.space()
		if !p.eat('=') {
			return nil, p.errorf("expected = after %s", name)
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
}

// Reads one table constructor or other value, such as the right side of an assignment found in a larger file.
func ParseValue(src []byte) (any, error) {
	p := &parser{src: src}
	return p.value()
}

type parser struct {
	src []byte
	pos int
}

func (p *parser) errorf(format string, args ...any) error {
	line := 1 + strings.Count(string(p.src[:min(p.pos, len(p.src))]), "\n")
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

// Skips white space and comments.
func (p *parser) space() {
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';':
			p.pos++
		case c == '-' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '-':
			p.pos += 2
			if level, ok := p.longOpen(); ok {
				p.longBody(level)
				continue
			}
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *parser) eat(c byte) bool {
	p.space()
	if p.pos < len(p.src) && p.src[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isIdent(c byte) bool      { return isIdentStart(c) || c >= '0' && c <= '9' }

func (p *parser) ident() string {
	start := p.pos
	if p.pos < len(p.src) && isIdentStart(p.src[p.pos]) {
		for p.pos < len(p.src) && isIdent(p.src[p.pos]) {
			p.pos++
		}
	}
	return string(p.src[start:p.pos])
}

func (p *parser) value() (any, error) {
	p.space()
	if p.pos >= len(p.src) {
		return nil, p.errorf("expected a value")
	}
	c := p.src[p.pos]
	switch {
	case c == '{':
		return p.table()
	case c == '"' || c == '\'':
		return p.quoted()
	case c == '[':
		if level, ok := p.longOpen(); ok {
			return p.longBody(level), nil
		}
		return nil, p.errorf("unexpected [")
	case c == '-' || c == '.' || c >= '0' && c <= '9':
		return p.number()
	case isIdentStart(c):
		switch word := p.ident(); word {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil":
			return nil, nil
		default:
			return nil, p.errorf("unexpected %s", word)
		}
	}
	return nil, p.errorf("unexpected %q", c)
}

func (p *parser) table() (Table, error) {
	p.pos++ // {
	t := Table{}
	next := 1.0
	for {
		if p.eat('}') {
			return t, nil
		}
		p.space()
		var key any
		switch {
		case p.pos < len(p.src) && p.src[p.pos] == '[' && !p.isLongOpen():
			p.pos++
			k, err := p.value()
			if err != nil {
				return nil, err
			}
			if !p.eat(']') || !p.eat('=') {
				return nil, p.errorf("expected ] =")
			}
			key = k
		case p.pos < len(p.src) && isIdentStart(p.src[p.pos]):
			save := p.pos
			name := p.ident()
			p.space()
			if p.pos < len(p.src) && p.src[p.pos] == '=' && (p.pos+1 >= len(p.src) || p.src[p.pos+1] != '=') {
				p.pos++
				key = name
			} else {
				p.pos = save
			}
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		if key == nil {
			key = next
			next++
		}
		if v != nil {
			t[key] = v
		}
		p.space()
		if !p.eat(',') && !p.eat(';') {
			if !p.eat('}') {
				return nil, p.errorf("expected , or }")
			}
			return t, nil
		}
	}
}

func (p *parser) isLongOpen() bool {
	save := p.pos
	_, ok := p.longOpen()
	p.pos = save
	return ok
}

// Reads [[ or [==[ and returns its level.
func (p *parser) longOpen() (int, bool) {
	if p.pos >= len(p.src) || p.src[p.pos] != '[' {
		return 0, false
	}
	i := p.pos + 1
	level := 0
	for i < len(p.src) && p.src[i] == '=' {
		level++
		i++
	}
	if i < len(p.src) && p.src[i] == '[' {
		p.pos = i + 1
		return level, true
	}
	return 0, false
}

func (p *parser) longBody(level int) string {
	end := "]" + strings.Repeat("=", level) + "]"
	rest := string(p.src[p.pos:])
	i := strings.Index(rest, end)
	if i < 0 {
		p.pos = len(p.src)
		return rest
	}
	p.pos += i + len(end)
	return strings.TrimPrefix(rest[:i], "\n")
}

func (p *parser) quoted() (string, error) {
	quote := p.src[p.pos]
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		p.pos++
		switch {
		case c == quote:
			return b.String(), nil
		case c == '\\' && p.pos < len(p.src):
			e := p.src[p.pos]
			p.pos++
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case '\n':
				b.WriteByte('\n')
			default:
				if e >= '0' && e <= '9' {
					n := int(e - '0')
					for k := 0; k < 2 && p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9'; k++ {
						n = n*10 + int(p.src[p.pos]-'0')
						p.pos++
					}
					b.WriteByte(byte(n))
				} else {
					b.WriteByte(e)
				}
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", p.errorf("unterminated string")
}

func (p *parser) number() (float64, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == 'x' || c == 'X' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' ||
			(c == '-' || c == '+') && (p.src[p.pos-1] == 'e' || p.src[p.pos-1] == 'E') {
			p.pos++
			continue
		}
		break
	}
	text := string(p.src[start:p.pos])
	if strings.Contains(strings.ToLower(text), "0x") {
		neg := strings.HasPrefix(text, "-")
		n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(text), "-"), "0x"), 16, 64)
		if err != nil {
			return 0, p.errorf("bad number %s", text)
		}
		if neg {
			n = -n
		}
		return float64(n), nil
	}
	switch text {
	case "inf", "-inf":
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, p.errorf("bad number %s", text)
	}
	return v, nil
}

// Writes `name = value` with the layout the game uses, keys sorted so the output is stable.
func Write(name string, v any) string {
	var b strings.Builder
	b.WriteString(name)
	b.WriteString(" = ")
	writeValue(&b, v, 0)
	b.WriteString("\n")
	return b.String()
}

func writeValue(b *strings.Builder, v any, depth int) {
	switch v := v.(type) {
	case nil:
		b.WriteString("nil")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case string:
		b.WriteString(Quote(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int32:
		b.WriteString(strconv.Itoa(int(v)))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case float64:
		b.WriteString(formatNumber(v))
	case Table:
		writeTable(b, v, depth)
	case map[string]any:
		t := Table{}
		for k, x := range v {
			t[k] = x
		}
		writeTable(b, t, depth)
	case []any:
		t := Table{}
		for i, x := range v {
			t[float64(i+1)] = x
		}
		writeTable(b, t, depth)
	default:
		panic(fmt.Sprintf("luasv: cannot write %T", v))
	}
}

func formatNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func writeTable(b *strings.Builder, t Table, depth int) {
	if len(t) == 0 {
		b.WriteString("{}")
		return
	}
	keys := make([]any, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keyLess(keys[i], keys[j]) })
	b.WriteString("{\n")
	indent := strings.Repeat("\t", depth+1)
	for _, k := range keys {
		b.WriteString(indent)
		b.WriteString("[")
		writeValue(b, k, depth+1)
		b.WriteString("] = ")
		writeValue(b, t[k], depth+1)
		b.WriteString(",\n")
	}
	b.WriteString(strings.Repeat("\t", depth))
	b.WriteString("}")
}

func keyLess(a, b any) bool {
	fa, aNum := a.(float64)
	fb, bNum := b.(float64)
	switch {
	case aNum && bNum:
		return fa < fb
	case aNum != bNum:
		return aNum
	}
	return fmt.Sprint(a) < fmt.Sprint(b)
}

// A Lua string literal for s.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\%03d`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Helpers for reading parsed values.

func (t Table) Table(key any) Table {
	v, _ := t[key].(Table)
	return v
}

func (t Table) String(key any) string {
	v, _ := t[key].(string)
	return v
}

func (t Table) Number(key any) float64 {
	v, _ := t[key].(float64)
	return v
}

func (t Table) Int(key any) int32 { return int32(t.Number(key)) }

// The array part: t[1], t[2], ... until the first missing index.
func (t Table) List() []any {
	var out []any
	for i := 1.0; ; i++ {
		v, ok := t[i]
		if !ok {
			return out
		}
		out = append(out, v)
	}
}
