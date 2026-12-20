package main

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
)

// scopes are what Helix themes call things that other editors have other names
// for. The longest name that a capture starts with counts.
var scopes = map[string]string{
	"boolean": "constant.builtin.boolean", "number": "constant.numeric", "float": "constant.numeric.float", "number.float": "constant.numeric.float",
	"character": "constant.character", "character.special": "constant.character.escape", "escape": "constant.character.escape", "string.escape": "constant.character.escape",
	"conditional": "keyword.control.conditional", "keyword.conditional": "keyword.control.conditional", "repeat": "keyword.control.repeat", "keyword.repeat": "keyword.control.repeat",
	"include": "keyword.control.import", "import": "keyword.control.import", "keyword.import": "keyword.control.import", "keyword.return": "keyword.control.return",
	"exception": "keyword.control.exception", "keyword.exception": "keyword.control.exception", "keyword.coroutine": "keyword.control", "keyword.type": "keyword.storage.type",
	"keyword.modifier": "keyword.storage.modifier", "storageclass": "keyword.storage.modifier", "type.qualifier": "keyword.storage.modifier",
	"preproc": "keyword.directive", "define": "keyword.directive", "parameter": "variable.parameter", "field": "variable.other.member", "property": "variable.other.member",
	"variable.member": "variable.other.member", "method": "function.method", "function.call": "function", "function.method.call": "function.method", "method.call": "function.method",
	"module": "namespace", "symbol": "string.special.symbol", "string.regex": "string.regexp", "text.uri": "markup.link.url", "string.special.url": "markup.link.url",
	"text.title": "markup.heading", "text.strong": "markup.bold", "markup.strong": "markup.bold", "text.emphasis": "markup.italic", "text.literal": "markup.raw",
	"text.reference": "markup.link.text", "markup.link.label": "markup.link.label", "delimiter": "punctuation.delimiter", "comment.documentation": "comment.block.documentation",
	"tag.attribute": "attribute", "tag.delimiter": "punctuation.bracket", "type.definition": "type", "embedded": "embedded",
}

// known are the first parts of the names that Helix themes have.
var known = strings.Fields("attribute type constructor constant string comment variable label punctuation keyword operator function tag namespace special markup diff embedded")

var capture = regexp.MustCompile(`@[a-zA-Z_][a-zA-Z0-9_.-]*`)
var anyNode = regexp.MustCompile(`^\(\w+\) @\S+$`)

// translated returns the patterns of a grammar's own query with the names that
// Helix themes have, those for any node of a kind first, as the last one counts.
func translated(src string, lang *ts.Language) []string {
	var out []string
	for _, p := range patterns(src) {
		if p = mend(p, lang); p == "" {
			continue
		}
		p = outsideStrings(p, func(s string) string {
			return capture.ReplaceAllStringFunc(s, func(c string) string { return "@" + scope(c[1:]) })
		})
		if strings.Contains(p, "@") {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		switch x, y := anyNode.MatchString(a), anyNode.MatchString(b); {
		case x == y:
			return 0
		case x:
			return -1
		}
		return 1
	})
	return out
}

func scope(name string) string {
	if name[0] == '_' {
		return name
	}
	for part := name; part != ""; {
		if to := scopes[part]; to != "" {
			return to
		}
		i := strings.LastIndexByte(part, '.')
		part = part[:max(i, 0)]
	}
	if first, _, _ := strings.Cut(name, "."); !slices.Contains(known, first) {
		return "_" + name // not drawn
	}
	return name
}

func outsideStrings(s string, change func(string) string) string {
	var sb strings.Builder
	from := 0
	for i := 0; i < len(s); {
		if s[i] != '"' {
			i++
			continue
		}
		sb.WriteString(change(s[from:i]))
		from = skip(s, i)
		sb.WriteString(s[i:from])
		i = from
	}
	return sb.String() + change(s[from:])
}
