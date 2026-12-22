package config

import (
	"fmt"
	"strings"
)

// TodoWord is a word that stands out in comments, and the name of its colour.
type TodoWord struct{ Word, Colour string }

// Messages are the colours of what is said of the code. They can be asked for in every theme, as
// there is one for those that lack it.
var Messages = []string{"error", "warning", "info", "hint"}

// Todo reads the words from the settings. One without a colour has that of a mistake or of
// information, by what it is.
func (e *Editor) Todo() ([]TodoWord, error) {
	var out []TodoWord
	for _, v := range e.TodoWords {
		var w TodoWord
		switch v := v.(type) {
		case string:
			w.Word = v
		case []any:
			if len(v) == 1 || len(v) == 2 {
				w.Word, _ = v[0].(string)
			}
			if len(v) == 2 {
				colour, ok := v[1].(string)
				if !ok || colour == "" {
					return nil, fmt.Errorf("editor.todo-words: %q has no name of a colour after it", w.Word)
				}
				w.Colour = colour
			}
		}
		if w.Word == "" || strings.ContainsAny(w.Word, " \t\r\n") {
			return nil, fmt.Errorf("editor.todo-words has %v, and not a word with its colour, as in [\"TODO\", \"info\"]", v)
		}
		if w.Colour == "" {
			w.Colour = "info"
			if w.Word == "FIXME" || w.Word == "XXX" {
				w.Colour = "error"
			}
		}
		out = append(out, w)
	}
	return out, nil
}
