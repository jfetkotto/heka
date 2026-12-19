package term

import (
	"bytes"
	"os"
	"strconv"
)

// compatTerminal is the terminal the renderer writes to, with the control
// sequences that some terminals ignore swapped for ones they all know. See
// docs/quirks/old-tmux.md.
//
// It is used whatever the terminal is: TERM does not say which version of a
// terminal is listening, and the replacements do the same job everywhere.
//
// It has every method of uv.File, so that ultraviolet still sees a terminal,
// and no others: embedding the *os.File would let io.WriteString reach its
// WriteString and pass the translation by.
type compatTerminal struct{ f *os.File }

func (t compatTerminal) Read(p []byte) (int, error) { return t.f.Read(p) }
func (t compatTerminal) Close() error               { return t.f.Close() }
func (t compatTerminal) Fd() uintptr                { return t.f.Fd() }
func (t compatTerminal) Name() string               { return t.f.Name() }

// Write translates p, which holds whole sequences: Terminal writes each
// frame in one call.
func (t compatTerminal) Write(p []byte) (int, error) {
	if _, err := t.f.Write(compatSequences(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// compatSequences rewrites three sequences:
//
//   - HPA, CSI n `, becomes CHA, CSI n G: both move to column n.
//
//   - SD, CSI n T, becomes n of RI, ESC M. RI scrolls only with the cursor on
//     the top line of the scroll region, which is where the renderer puts it
//     before an SD, and is what the renderer sends itself when it believes a
//     terminal lacks SD.
//
//   - SGR, CSI ... m, has plain underline before any other kind, and the colour
//     of the line written with colons. See compatSGR.
//
// Everything else, p itself if there is none of them, is returned unchanged.
func compatSequences(p []byte) []byte {
	var out []byte
	done := 0 // how much of p is in out
	for i := 0; ; {
		k := bytes.Index(p[i:], []byte("\x1b["))
		if k < 0 {
			break
		}
		start := i + k
		end := start + 2
		for end < len(p) && p[end] >= '0' && p[end] <= '9' {
			end++
		}
		i = end
		if last := sgrEnd(p, end); last >= 0 {
			if params := compatSGR(p[start+2 : last]); params != nil {
				out = append(append(out, p[done:start+2]...), params...)
				done = last
			}
			i = last + 1
			continue
		}
		if end == len(p) || p[end] != '`' && p[end] != 'T' {
			continue
		}
		param := p[start+2 : end]
		if p[end] == '`' {
			out = append(append(out, p[done:start+2]...), param...)
			out = append(out, 'G')
		} else {
			n := 1 // as with no number, or 0
			if len(param) > 0 {
				v, err := strconv.Atoi(string(param))
				if err != nil || v > 0xffff {
					continue // no screen is that tall: leave it be
				}
				n = max(v, 1)
			}
			out = append(out, p[done:start]...)
			out = append(out, bytes.Repeat([]byte("\x1bM"), n)...)
		}
		done = end + 1
		i = done
	}
	if done == 0 {
		return p
	}
	return append(out, p[done:]...)
}

// sgrEnd returns the offset of the m that ends a sequence whose parameters go on
// at i, or -1 if it ends in something else.
func sgrEnd(p []byte, i int) int {
	for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';' || p[i] == ':') {
		i++
	}
	if i < len(p) && p[i] == 'm' {
		return i
	}
	return -1
}

// compatSGR rewrites the parameters of an SGR, or returns nil if there is no
// need to. A terminal that does not know 4:3, a curly underline, has none at all
// but for a 4 before it. One that does not know 58;2;r;g;b, the colour of the
// line, takes what follows the 58 for attributes, such as blinking. With colons
// it is one parameter, which it ignores.
func compatSGR(p []byte) []byte {
	if !bytes.Contains(p, []byte("58;")) && !bytes.Contains(p, []byte("4:")) {
		return nil
	}
	in := bytes.Split(p, []byte{';'})
	var out [][]byte
	for i := 0; i < len(in); i++ {
		rest := in[i:]
		n := 1 // how many belong together
		switch s := string(rest[0]); {
		case s == "38" || s == "48" || s == "58":
			if len(rest) >= 5 && string(rest[1]) == "2" {
				n = 5
			} else if len(rest) >= 3 && string(rest[1]) == "5" {
				n = 3
			}
			if s == "58" && n == 5 {
				rest = [][]byte{bytes.Join([][]byte{rest[0], rest[1], nil, rest[2], rest[3], rest[4]}, []byte{':'})}
			} else if s == "58" && n == 3 {
				rest = [][]byte{bytes.Join(rest[:3], []byte{':'})}
			}
		case len(s) == 3 && s[:2] == "4:" && s[2] > '1':
			out = append(out, []byte("4"))
		}
		out = append(out, rest[:min(n, len(rest))]...)
		i += n - 1
	}
	return bytes.Join(out, []byte{';'})
}
