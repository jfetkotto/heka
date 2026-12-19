package lsp

import "encoding/json"

// Progress is how far a server is with something that takes time.
type Progress struct {
	Token   string // tells it apart from others
	Kind    string // begin, report or end
	Title   string // only at the beginning
	Message string
	Percent *int
}

// ParseProgress reads what $/progress comes with. ok is false if it is of another
// kind, such as a part of an answer.
func ParseProgress(data json.RawMessage) (p Progress, ok bool) {
	var m struct {
		Token json.RawMessage `json:"token"`
		Value struct {
			Kind    string   `json:"kind"`
			Title   string   `json:"title"`
			Message string   `json:"message"`
			Percent *float64 `json:"percentage"`
		} `json:"value"`
	}
	if json.Unmarshal(data, &m) != nil || m.Value.Kind == "" {
		return Progress{}, false
	}
	p = Progress{Token: string(m.Token), Kind: m.Value.Kind, Title: oneLine(m.Value.Title), Message: oneLine(m.Value.Message)}
	if m.Value.Percent != nil {
		n := int(*m.Value.Percent)
		p.Percent = &n
	}
	return p, true
}

// Message is something that a server has to say to the user.
type Message struct {
	Severity Severity
	Text     string
	// Actions are the answers to choose from, if it is a question.
	Actions []json.RawMessage
	Titles  []string
}

// ParseMessage reads window/showMessage and window/showMessageRequest.
func ParseMessage(data json.RawMessage) (Message, error) {
	var p struct {
		Type    Severity          `json:"type"` // the numbers are the same
		Message string            `json:"message"`
		Actions []json.RawMessage `json:"actions"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Message{}, err
	}
	m := Message{Severity: min(max(p.Type, Error), Hint), Text: oneLine(p.Message)}
	for _, a := range p.Actions {
		var t struct {
			Title string `json:"title"`
		}
		if json.Unmarshal(a, &t) == nil && t.Title != "" {
			m.Actions, m.Titles = append(m.Actions, a), append(m.Titles, oneLine(t.Title))
		}
	}
	return m, nil
}

// Show is a document that a server wants the user to see.
type Show struct {
	URI       string
	External  bool // in another program, such as a browser
	Selection *Range
}

// ParseShow reads window/showDocument.
func ParseShow(data json.RawMessage) (Show, error) {
	var p struct {
		URI       string `json:"uri"`
		External  bool   `json:"external"`
		Selection *Range `json:"selection"`
	}
	err := json.Unmarshal(data, &p)
	return Show(p), err
}
