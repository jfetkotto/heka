package editor

import "github.com/jfetkotto/heka/internal/text"

// GuideKey is a key in the guide of the explorer. X and Y are from its first row of keys, and
// Doc begins at DocX.
type GuideKey struct {
	Hint
	X, Y, DocX int
}

// guideKeys are the keys in the guide by column: those to look around, and those to change
// something. The words are short, as the explorer is narrow. What hides
// the explorer is below the second, as it is longer, and next to a short one of the first.
var guideKeys = [2][]Hint{
	{{"ret", "open"}, {"C-s", "split"}, {"C-v", "vsplit"}, {".", "show all"}, {"l", "expand"}, {"h", "collapse"}},
	{{"a", "create"}, {"r", "rename"}, {"d", "delete"}, {"s", "stage"}, {"u", "unstage"}},
}

var guideHide = Hint{"space e", "hide"}

// minTree is how many rows the tree is to have for there to be a guide.
const minTree = 8

// guideFor returns the keys to show at the bottom of an explorer of a size, and how many rows
// they take with the line above them. There are none if they do not fit.
func (e *Editor) guideFor(w, h int) (keys []GuideKey, rows int) {
	if !e.options.ExplorerKeys {
		return nil, 0
	}
	const second = 16 // where the second column begins, after the longest words of the first
	last := len(guideKeys[0])
	if rows = last + 1; h-1-rows < minTree {
		return nil, 0
	}
	for i, x := range []int{1, second} {
		width := 0
		for _, k := range guideKeys[i] {
			width = max(width, text.Width(k.Keys)+1)
		}
		for y, k := range guideKeys[i] {
			if k.Keys == "." && e.explorer.all {
				k.Doc = "show less"
			}
			keys = append(keys, GuideKey{k, x, y, x + width})
		}
	}
	x := min(second, w-text.Width(guideHide.Keys+" "+guideHide.Doc))
	keys = append(keys, GuideKey{guideHide, x, last - 1, x + text.Width(guideHide.Keys) + 1})
	for _, k := range keys {
		// One of the first column has to end before the one beside it.
		if k.DocX+text.Width(k.Doc) > w || k.X == 1 && k.Y == last-1 && k.DocX+text.Width(k.Doc) >= x {
			return nil, 0
		}
	}
	return keys, rows
}

// Guide returns the keys that the explorer shows below the tree, and how many rows of the view
// they take, above its status line. Other views have none.
func (e *Editor) Guide(v *View) (keys []GuideKey, rows int) {
	if v != e.side {
		return nil, 0
	}
	return e.guideFor(v.W, v.H)
}

// Rows returns how many rows of the view are for text.
func (v *View) Rows() int { return v.height }
