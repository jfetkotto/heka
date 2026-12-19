package editor

import (
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

// maxLinePairs is the most pairs of lines to compare. Past that it is not worth the
// wait to keep a few more cursors where they are.
const maxLinePairs = 4_000_000

// differenceByLine returns the changes from a to b line by line, so that marks,
// cursors and what was found in the lines that stay are kept, where difference
// has one change for all from the first to the last.
func differenceByLine(a, b string) []edit.Change {
	was, now := strings.SplitAfter(a, "\n"), strings.SplitAfter(b, "\n")
	at := 0 // in a
	for len(was) > 0 && len(now) > 0 && was[0] == now[0] {
		at += len(was[0])
		was, now = was[1:], now[1:]
	}
	for len(was) > 0 && len(now) > 0 && was[len(was)-1] == now[len(now)-1] {
		was, now = was[:len(was)-1], now[:len(now)-1]
	}
	n, m := len(was), len(now)
	if n == 0 || m == 0 || n*m > maxLinePairs {
		return shifted(at, difference(strings.Join(was, ""), strings.Join(now, "")))
	}
	// same[i][j] is how many lines was[i:] and now[j:] have in common.
	same := make([]int32, (n+1)*(m+1))
	row := m + 1
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if was[i] == now[j] {
				same[i*row+j] = same[(i+1)*row+j+1] + 1
			} else {
				same[i*row+j] = max(same[(i+1)*row+j], same[i*row+j+1])
			}
		}
	}
	var out []edit.Change
	i0, j0 := 0, 0 // where the lines begin that are not the same
	flush := func(i, j int) {
		if i-i0 == j-j0 { // most likely the same lines, laid out in another way
			for k := range i - i0 {
				out = append(out, shifted(at, difference(was[i0+k], now[j0+k]))...)
				at += len(was[i0+k])
			}
			return
		}
		old := strings.Join(was[i0:i], "")
		out = append(out, shifted(at, difference(old, strings.Join(now[j0:j], "")))...)
		at += len(old)
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case was[i] == now[j]:
			flush(i, j)
			at += len(was[i])
			i, j = i+1, j+1
			i0, j0 = i, j
		case same[(i+1)*row+j] >= same[i*row+j+1]:
			i++
		default:
			j++
		}
	}
	flush(n, m)
	return out
}

func shifted(by int, changes []edit.Change) []edit.Change {
	for i := range changes {
		changes[i].From += by
		changes[i].To += by
	}
	return changes
}
