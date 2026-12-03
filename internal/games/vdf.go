package games

import (
	"errors"
	"strings"
)

// A minimal reader for Valve's text KeyValues format (.vdf / .acf).

type vdfNode struct {
	key      string
	value    string
	children []*vdfNode // nil for plain key/value pairs
}

func (n *vdfNode) get(key string) string {
	for _, c := range n.children {
		if strings.EqualFold(c.key, key) && c.children == nil {
			return c.value
		}
	}
	return ""
}

type vdfLexer struct {
	s   string
	pos int
}

func (l *vdfLexer) next() (tok string, quoted bool, ok bool) {
	for l.pos < len(l.s) {
		c := l.s[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			l.pos++
		case c == '/' && l.pos+1 < len(l.s) && l.s[l.pos+1] == '/':
			for l.pos < len(l.s) && l.s[l.pos] != '\n' {
				l.pos++
			}
		case c == '{' || c == '}':
			l.pos++
			return string(c), false, true
		case c == '"':
			l.pos++
			var sb strings.Builder
			for l.pos < len(l.s) && l.s[l.pos] != '"' {
				if l.s[l.pos] == '\\' && l.pos+1 < len(l.s) {
					l.pos++
					switch l.s[l.pos] {
					case 'n':
						sb.WriteByte('\n')
					case 't':
						sb.WriteByte('\t')
					default:
						sb.WriteByte(l.s[l.pos])
					}
				} else {
					sb.WriteByte(l.s[l.pos])
				}
				l.pos++
			}
			l.pos++
			return sb.String(), true, true
		default:
			start := l.pos
			for l.pos < len(l.s) && !strings.ContainsRune(" \t\r\n{}\"", rune(l.s[l.pos])) {
				l.pos++
			}
			return l.s[start:l.pos], false, true
		}
	}
	return "", false, false
}

func parseVDF(data []byte) (*vdfNode, error) {
	l := &vdfLexer{s: string(data)}
	root := &vdfNode{children: []*vdfNode{}}
	stack := []*vdfNode{root}
	var pendingKey *string
	for {
		tok, quoted, ok := l.next()
		if !ok {
			break
		}
		cur := stack[len(stack)-1]
		switch {
		case tok == "{" && !quoted:
			if pendingKey == nil {
				return nil, errors.New("vdf: block without a name")
			}
			n := &vdfNode{key: *pendingKey, children: []*vdfNode{}}
			cur.children = append(cur.children, n)
			stack = append(stack, n)
			pendingKey = nil
		case tok == "}" && !quoted:
			if len(stack) == 1 {
				return nil, errors.New("vdf: unbalanced braces")
			}
			stack = stack[:len(stack)-1]
		case pendingKey == nil:
			k := tok
			pendingKey = &k
		default:
			cur.children = append(cur.children, &vdfNode{key: *pendingKey, value: tok})
			pendingKey = nil
		}
	}
	return root, nil
}

// tokenize splits a config line into words, honouring quotes and comments.
func tokenize(line string) []string {
	var out []string
	i := 0
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			return out
		case c == '"':
			j := strings.IndexByte(line[i+1:], '"')
			if j < 0 {
				out = append(out, line[i+1:])
				return out
			}
			out = append(out, line[i+1:i+1+j])
			i += j + 2
		default:
			j := i
			for j < len(line) && line[j] != ' ' && line[j] != '\t' && line[j] != '"' && line[j] != '\r' {
				j++
			}
			out = append(out, line[i:j])
			i = j
		}
	}
	return out
}
