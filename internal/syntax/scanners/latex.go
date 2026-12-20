// The scanner of latex, a port of src/scanner.c of https://github.com/latex-lsp/tree-sitter-latex.
// Copyright (c) 2021 Patrick Förster, MIT License.

package scanners

func init() { known["latex"] = func() scanner { return &latexScanner{} } }

// latexEnds is what ends each of the tokens, by its number. The C has the
// last one too, but never gets to it.
var latexEnds = [...]string{
	`\fi`,
	`\end{comment}`,
	`\end{verbatim}`,
	`\end{lstlisting}`,
	`\end{minted}`,
	`\end{pycode}`,
}

type latexScanner struct{ stateless }

func (*latexScanner) scan(l *lexer, valid []bool) (int, bool) {
	token := -1
	for i := range latexEnds {
		if valid[i] {
			if token >= 0 {
				return 0, false
			}
			token = i
		}
	}
	if token < 0 {
		return 0, false
	}
	return token, latexVerbatim(l, latexEnds[token], token == 0)
}

// latexVerbatim reads up to end, and reports whether there is anything before
// it. If end is the name of a command, a longer name does not count.
func latexVerbatim(l *lexer, end string, isCommand bool) bool {
	marked := false
	for !l.eof() {
		advanced, failed := false, false
		for _, c := range end {
			if l.eof() {
				return marked
			}
			if l.next() != c {
				failed = true
				break
			}
			l.advance()
			advanced = true
		}
		if failed && !advanced {
			l.advance()
			l.markEnd()
			marked = true
			continue
		}
		if !failed {
			if isCommand {
				if l.eof() {
					return marked
				}
				c := byte(l.next())
				if c == ':' || c == '_' || c == '@' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' {
					l.markEnd()
					marked = true
					continue
				}
			}
			return marked
		}
	}
	return marked
}
