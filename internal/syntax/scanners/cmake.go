package scanners

import ts "github.com/odvcencio/gotreesitter"

// NoneOpen makes the scanner of gotreesitter for CMake one that begins with no bracket open. As in C,
// what it knows at the start of a text is the same as after a [[, and a mistake allows any token.
// So it took all that is below the first one for what is in brackets.
func NoneOpen(cmake ts.ExternalScanner) ts.ExternalScanner {
	if s, ok := cmake.(*noneOpen); ok {
		return s
	}
	return &noneOpen{cmake}
}

type noneOpen struct{ ts.ExternalScanner }

// afterClose is its state after a ]]: how many = there are between those, and the number of that token.
var afterClose = []byte{0, 0, 0, 0, 2, 0, 0, 0}

func (s *noneOpen) Deserialize(state any, buf []byte) {
	if len(buf) == 0 {
		buf = afterClose
	}
	s.ExternalScanner.Deserialize(state, buf)
}
