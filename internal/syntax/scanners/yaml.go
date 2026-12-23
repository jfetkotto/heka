package scanners

import (
	"encoding/binary"

	ts "github.com/odvcencio/gotreesitter"
)

// AnyRows makes a scanner of gotreesitter for YAML one that can read texts of any length. It counts
// rows in 16 bits, so that a text of more than 32,767 lines is only read up to there. But it only
// asks whether a place is in the same row as another one, not in which.
func AnyRows(yaml ts.ExternalScanner) ts.ExternalScanner { return &anyRows{yaml} }

type anyRows struct{ ts.ExternalScanner }

// rows is what the numbers are taken down by. They stay far enough apart for those of two places
// near each other to differ, as the parser also tells by them how it got to a place.
const rows = 1024

// Serialize is called after each token, and what it writes is all that is kept until the next.
func (s *anyRows) Serialize(state any, buf []byte) int {
	n := s.ExternalScanner.Serialize(state, buf)
	if n < 6 {
		return n
	}
	// First there is the row, then the column, and then the row in which the last thing began that
	// can be a key, or -1. One that is far behind is as good as none.
	row, key := int16(binary.LittleEndian.Uint16(buf)), int16(binary.LittleEndian.Uint16(buf[4:]))
	if row >= 2*rows {
		less := row - row%rows - rows
		binary.LittleEndian.PutUint16(buf, uint16(row-less))
		binary.LittleEndian.PutUint16(buf[4:], uint16(max(key-less, -1)))
	}
	return n
}
