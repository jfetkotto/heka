package lsp

import (
	"cmp"
	"encoding/json"
	"strings"
	"unicode/utf16"
)

// TextEdit puts a text in the place of another.
type TextEdit struct {
	Range Range  `json:"range"`
	Text  string `json:"newText"`
}

// Completion is something that what is being typed can become.
type Completion struct {
	Label   string
	Kind    string
	Detail  string // such as its type
	Doc     Hover
	Filter  string // what typed text is compared with
	Sort    string // the server's order
	Text    string // what to put in
	Snippet bool   // whether Text is one
	// Range is what Text takes the place of, or nil if that is the word.
	Range *Range
	// Edits are to be made elsewhere, such as to import a package.
	Edits []TextEdit
	// Preselect is set for what the server would choose.
	Preselect bool
	// Raw is all of it, to ask the server for more.
	Raw json.RawMessage
}

var completionKinds = []string{"", "text", "method", "function", "constructor", "field", "variable", "class", "interface", "module",
	"property", "unit", "value", "enum", "keyword", "snippet", "color", "file", "reference", "folder", "enum member", "constant",
	"struct", "event", "operator", "type parameter"}

// ParseCompletions reads the reply to a completion. If the list is incomplete
// there can be others for a text that is longer.
func ParseCompletions(data json.RawMessage) (items []Completion, incomplete bool, err error) {
	var list struct {
		Incomplete bool              `json:"isIncomplete"`
		Items      []json.RawMessage `json:"items"`
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		err = json.Unmarshal(data, &list.Items)
	} else if len(data) > 0 {
		err = json.Unmarshal(data, &list)
	}
	if err != nil {
		return nil, false, err
	}
	for _, raw := range list.Items {
		c, err := ParseCompletion(raw)
		if err != nil {
			return nil, false, err
		}
		items = append(items, c)
	}
	return items, list.Incomplete, nil
}

// ParseCompletion reads one of them, as completionItem/resolve replies with.
func ParseCompletion(data json.RawMessage) (Completion, error) {
	var p struct {
		Label     string          `json:"label"`
		Kind      int             `json:"kind"`
		Detail    string          `json:"detail"`
		Doc       json.RawMessage `json:"documentation"`
		Filter    string          `json:"filterText"`
		Sort      string          `json:"sortText"`
		Insert    string          `json:"insertText"`
		Format    int             `json:"insertTextFormat"`
		Preselect bool            `json:"preselect"`
		Edit      *struct {
			Text   string `json:"newText"`
			Range  Range  `json:"range"`
			Insert *Range `json:"insert"` // in place of range, if there are two to choose from
		} `json:"textEdit"`
		Edits []TextEdit `json:"additionalTextEdits"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Completion{}, err
	}
	c := Completion{Label: oneLine(p.Label), Detail: oneLine(p.Detail), Doc: parseDoc(p.Doc), Text: cmp.Or(p.Insert, p.Label), Snippet: p.Format == 2, Edits: p.Edits, Preselect: p.Preselect, Raw: data}
	c.Filter, c.Sort = cmp.Or(p.Filter, p.Label), cmp.Or(p.Sort, p.Label)
	if p.Kind > 0 && p.Kind < len(completionKinds) {
		c.Kind = completionKinds[p.Kind]
	}
	if p.Edit != nil {
		c.Text, c.Range = p.Edit.Text, &p.Edit.Range
		if p.Edit.Insert != nil {
			c.Range = p.Edit.Insert
		}
	}
	return c, nil
}

// parseDoc reads documentation, which is plain if it is only a string.
func parseDoc(data json.RawMessage) Hover {
	var s string
	if json.Unmarshal(data, &s) == nil {
		return Hover{s, true}
	}
	var m struct{ Kind, Value string }
	_ = json.Unmarshal(data, &m) // without it there is just less to show
	return Hover{strings.ReplaceAll(m.Value, "\r\n", "\n"), m.Kind == "plaintext"}
}

// Signature is how to call the function that the arguments being typed are for.
type Signature struct {
	Label string
	// From and To are where the parameter is in Label that is being typed. They
	// are equal if there is none.
	From, To int
	Index    int // which of them it is, counting from 0
	All      int // how many there are, of functions with one name
}

// ParseSignature reads the reply to signatureHelp. It returns nil if there is
// nothing being called.
func ParseSignature(data json.RawMessage) (*Signature, error) {
	var p struct {
		Signatures []struct {
			Label      string `json:"label"`
			Parameters []struct {
				Label json.RawMessage `json:"label"`
			} `json:"parameters"`
			Active *int `json:"activeParameter"`
		} `json:"signatures"`
		Active    int  `json:"activeSignature"`
		Parameter *int `json:"activeParameter"`
	}
	if err := json.Unmarshal(data, &p); err != nil || len(p.Signatures) == 0 {
		return nil, err
	}
	if p.Active < 0 || p.Active >= len(p.Signatures) {
		p.Active = 0
	}
	sig := p.Signatures[p.Active]
	out := &Signature{Label: sig.Label, Index: p.Active, All: len(p.Signatures)}
	active := 0
	if n := cmp.Or(sig.Active, p.Parameter); n != nil {
		active = *n
	}
	end := strings.IndexByte(sig.Label, '(') + 1
	for i, param := range sig.Parameters {
		var name string
		var at [2]int
		from, to := -1, -1
		if json.Unmarshal(param.Label, &name) == nil {
			// One can be in the name of another, so each is looked for after those
			// before it.
			if n := strings.Index(sig.Label[end:], name); n >= 0 {
				from, to = end+n, end+n+len(name)
				end = to
			}
		} else if json.Unmarshal(param.Label, &at) == nil {
			from, to = fromUTF16(sig.Label, at[0]), fromUTF16(sig.Label, at[1])
		}
		if i == active && from >= 0 && from < to {
			out.From, out.To = from, to
		}
	}
	return out, nil
}

func fromUTF16(s string, n int) int {
	for i, c := range s {
		if n <= 0 {
			return i
		}
		n -= utf16.RuneLen(c)
	}
	return len(s)
}
