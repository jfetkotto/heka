package lsp

import (
	"cmp"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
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
	Label  string
	Kind   string
	Detail string // such as its type
	// Signature goes right after the label, and Origin is where it is from, such as
	// a package. Few servers have them.
	Signature, Origin string
	Doc               Hover
	Filter            string // what typed text is compared with
	Sort              string // the server's order
	Text              string // what to put in
	Snippet           bool   // whether Text is one
	AsIs              bool   // whether its lines are not to be indented as those around it
	// Range is what Text takes the place of, or nil if that is the word. Replace is
	// that with what comes after the cursor and would go too, if it differs.
	Range, Replace *Range
	// Commit has the characters that put it in and are then typed, or nil if those
	// of the server are meant.
	Commit []string
	// Command is for the server to do once it is put in, or nil.
	Command *Command
	// Deprecated is set if it is better not to be used.
	Deprecated bool
	// Edits are to be made elsewhere, such as to import a package.
	Edits []TextEdit
	// Preselect is set for what the server would choose.
	Preselect bool
	// Raw is all of it, to ask the server for more.
	Raw json.RawMessage
}

// afterName matches what can stand right after a name: parameters, also those that are
// types. []T and <-chan T are types themselves.
var afterName = regexp.MustCompile(`^($|[(?!]|<[^-]|\[\pL)`)

var completionKinds = []string{"", "text", "method", "function", "constructor", "field", "variable", "class", "interface", "module",
	"property", "unit", "value", "enum", "keyword", "snippet", "color", "file", "reference", "folder", "enum member", "constant",
	"struct", "event", "operator", "type parameter"}

// completionRange is one range, or two to choose from.
type completionRange struct {
	Range
	Insert, Replace *Range
}

func (r completionRange) set(c *Completion) {
	c.Range = &r.Range
	if r.Insert != nil {
		c.Range, c.Replace = r.Insert, r.Replace
	}
}

// completionDefaults is what is so for all items of a list that do not say.
type completionDefaults struct {
	Commit []string         `json:"commitCharacters"`
	Range  *completionRange `json:"editRange"`
	Format int              `json:"insertTextFormat"`
	Mode   int              `json:"insertTextMode"`
	Data   json.RawMessage  `json:"data"`
}

// merged is how an item's own goes with the default: both count.
const merged = 2

// ParseCompletions reads the reply to a completion. If the list is incomplete
// there can be others for a text that is longer.
func ParseCompletions(data json.RawMessage) (items []Completion, incomplete bool, err error) {
	var list struct {
		Incomplete bool               `json:"isIncomplete"`
		Defaults   completionDefaults `json:"itemDefaults"`
		Apply      struct {
			Commit int `json:"commitCharacters"`
			Data   int `json:"data"`
		} `json:"applyKind"`
		Items []json.RawMessage `json:"items"`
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
		if string(raw) == "null" {
			continue // there is nothing to put in, nor to add the data of the list to
		}
		c, err := parseCompletion(raw, list.Defaults)
		if err != nil {
			return nil, false, err
		}
		if c.Commit == nil {
			c.Commit = list.Defaults.Commit
		} else if list.Apply.Commit == merged {
			c.Commit = append(c.Commit, list.Defaults.Commit...)
		}
		if len(list.Defaults.Data) > 0 {
			c.Raw = withData(raw, list.Defaults.Data, list.Apply.Data == merged)
		}
		items = append(items, c)
	}
	return items, list.Incomplete, nil
}

// withData gives an item the data of the list, as the server wants it back when it
// is asked for more.
func withData(item, data json.RawMessage, merge bool) json.RawMessage {
	var all map[string]json.RawMessage
	if json.Unmarshal(item, &all) != nil {
		return item
	}
	if own, ok := all["data"]; ok {
		var a, b map[string]json.RawMessage
		if !merge || json.Unmarshal(data, &a) != nil || json.Unmarshal(own, &b) != nil || a == nil {
			return item
		}
		maps.Copy(a, b)
		both, err := json.Marshal(a)
		if err != nil {
			return item
		}
		data = both
	}
	all["data"] = data
	out, err := json.Marshal(all)
	if err != nil {
		return item
	}
	return out
}

// ParseCompletion reads one of them, as completionItem/resolve replies with.
func ParseCompletion(data json.RawMessage) (Completion, error) {
	return parseCompletion(data, completionDefaults{})
}

func parseCompletion(data json.RawMessage, defaults completionDefaults) (Completion, error) {
	var p struct {
		Label   string `json:"label"`
		Details struct {
			Detail      string `json:"detail"`
			Description string `json:"description"`
		} `json:"labelDetails"`
		Kind       int             `json:"kind"`
		Tags       []int           `json:"tags"`
		Deprecated bool            `json:"deprecated"`
		Detail     string          `json:"detail"`
		Doc        json.RawMessage `json:"documentation"`
		Filter     string          `json:"filterText"`
		Sort       string          `json:"sortText"`
		Insert     string          `json:"insertText"`
		Format     int             `json:"insertTextFormat"`
		Mode       int             `json:"insertTextMode"`
		Preselect  bool            `json:"preselect"`
		Edit       *struct {
			Text    string `json:"newText"`
			Range   Range  `json:"range"`
			Insert  *Range `json:"insert"` // in place of range, if there are two
			Replace *Range `json:"replace"`
		} `json:"textEdit"`
		EditText *string    `json:"textEditText"` // with the range of the list
		Edits    []TextEdit `json:"additionalTextEdits"`
		Commit   []string   `json:"commitCharacters"`
		Command  *Command   `json:"command"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Completion{}, err
	}
	const snippet, asIs, deprecated = 2, 1, 1
	c := Completion{
		Label: oneLine(p.Label), Detail: oneLine(p.Detail), Doc: parseDoc(p.Doc), Signature: oneLine(p.Details.Detail), Origin: oneLine(p.Details.Description),
		Text: cmp.Or(p.Insert, p.Label), Filter: cmp.Or(p.Filter, p.Label), Sort: cmp.Or(p.Sort, p.Label),
		Snippet: cmp.Or(p.Format, defaults.Format) == snippet, AsIs: cmp.Or(p.Mode, defaults.Mode) == asIs,
		Edits: p.Edits, Commit: p.Commit, Command: p.Command, Preselect: p.Preselect,
		Deprecated: p.Deprecated || slices.Contains(p.Tags, deprecated), Raw: data,
	}
	if !afterName.MatchString(c.Signature) {
		// A type, as gopls has it there, is easier to read in a column.
		c.Signature, c.Origin = "", strings.TrimSpace(c.Signature+" "+c.Origin)
	} else if c.Signature != "" && strings.HasPrefix(p.Details.Detail, " ") {
		c.Signature = " " + c.Signature // the server's way to keep it off the name
	}
	if p.Kind > 0 && p.Kind < len(completionKinds) {
		c.Kind = completionKinds[p.Kind]
	}
	if p.Edit != nil {
		c.Text = p.Edit.Text
		completionRange{p.Edit.Range, p.Edit.Insert, p.Edit.Replace}.set(&c)
	} else if defaults.Range != nil {
		c.Text = p.Label // and not what it would have without a range
		if p.EditText != nil {
			c.Text = *p.EditText
		}
		defaults.Range.set(&c)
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
