package syntax

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
)

// Fold is a part of a text that can be folded, if it is in more than one line.
type Fold struct{ From, To int }

// foldedObjects are the text objects that are worth folding. A parameter is not, as
// what they are all in has brackets.
var foldedObjects = []string{"function", "class", "block", "instance", "entry", "test"}

// Folds returns what belongs together in the text: what is between brackets, the text
// objects, the comments on lines that follow each other, and what else the folds.scm of
// the language has. They are in no order, and can be there twice. single says of a comment that
// it does not belong with those on the lines around it, and can be nil.
func (t *Tree) Folds(single func(comment string) bool) (out []Fold) {
	defer func() {
		if recover() != nil {
			out = nil // as for parse
		}
	}()
	add := func(from, to int) {
		if from, to = t.trim(from, to); bytes.IndexByte(t.src[from:to], '\n') >= 0 {
			out = append(out, Fold{from, to})
		}
	}
	t.bracketed(t.tree.RootNode(), add)

	var comments []Fold
	for _, q := range []*ts.Query{t.gram.objects, t.gram.folds} {
		if q == nil {
			continue
		}
		cur := t.exec(q, objectsDepth)
		for {
			m, ok := cur.NextMatch()
			if !ok {
				break
			}
			for _, c := range m.Captures {
				kind, around := strings.CutSuffix(c.Name, ".around")
				a, b := c.ByteRange()
				from, to := int(a), int(b)
				switch {
				case c.Name == "fold":
					add(from, to)
				case !around:
				case kind == "comment":
					comments = append(comments, Fold{from, to})
				case slices.Contains(foldedObjects, kind):
					add(from, to)
				}
			}
		}
	}
	slices.SortFunc(comments, func(a, b Fold) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(b.To, a.To)) })
	isSingle := func(c Fold) bool { return single != nil && single(string(t.src[c.From:c.To])) }
	for i := 0; i < len(comments); {
		run := comments[i]
		// One after code is about that, and so not the start of more.
		alone := strings.TrimSpace(string(t.src[bytes.LastIndexByte(t.src[:run.From], '\n')+1:run.From])) == "" && !isSingle(run)
		for i++; i < len(comments) && (comments[i].From < run.To || alone && t.nextLine(run.To, comments[i].From) && !isSingle(comments[i])); i++ {
			run.To = max(run.To, comments[i].To)
		}
		add(run.From, run.To)
	}
	for _, l := range t.inner {
		for _, f := range l.tree.Folds(single) {
			out = append(out, Fold{f.From + l.from, f.To + l.from})
		}
	}
	return out
}

// nextLine reports whether there is nothing but a line end and spaces between two
// comments. Those that end with their line have that in them already.
func (t *Tree) nextLine(from, to int) bool {
	gap := string(t.src[from:to])
	n := strings.Count(gap, "\n")
	if from > 0 && t.src[from-1] == '\n' {
		n++
	}
	return strings.TrimSpace(gap) == "" && n == 1
}

// bracketed calls f with what is between brackets, with those. It goes through the nodes as walk
// does, and for the same reason.
func (t *Tree) bracketed(root *ts.Node, f func(from, to int)) {
	closing := map[string]string{"{": "}", "(": ")", "[": "]"}
	type open struct {
		at     int
		closes string
	}
	type level struct {
		n    *ts.Node
		next int // the child to go on with
		open []open
	}
	levels := []level{{n: root}}
	for len(levels) > 0 {
		l := &levels[len(levels)-1]
		if l.next == l.n.ChildCount() {
			levels = levels[:len(levels)-1]
			continue
		}
		c := l.n.Child(l.next)
		l.next++
		if c.ChildCount() > 0 {
			if c.StartPoint().Row != c.EndPoint().Row { // or there is nothing in it to fold
				levels = append(levels, level{n: c})
			}
			continue
		}
		if c.EndByte()-c.StartByte() != 1 {
			continue
		}
		s := string(t.src[c.StartByte():c.EndByte()])
		if by := closing[s]; by != "" {
			l.open = append(l.open, open{int(c.StartByte()), by})
		} else if k := len(l.open) - 1; k >= 0 && l.open[k].closes == s {
			f(l.open[k].at, int(c.EndByte()))
			l.open = l.open[:k]
		}
	}
}
