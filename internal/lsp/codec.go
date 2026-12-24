package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sourcegraph/jsonrpc2"
)

// codec writes and reads messages, before each of which there are lines that say how long it is.
// That of jsonrpc2 reads all that a server says up to the next \r in one piece, however much that
// is, and gives up at a line that is anything else.
type codec struct {
	jsonrpc2.VSCodeObjectCodec
	// noise is called with each line that is no part of a message.
	noise func(line string)
}

// maxNoise is how many such lines there can be in a row. Some servers, and scripts that run one,
// say things to the user where the messages go. What says nothing else is no server.
const maxNoise = 1000

func (c codec) ReadObject(r *bufio.Reader, v any) error {
	length := 0
	for range maxNoise {
		line, err := r.ReadSlice('\n') // or as much as there is room for, which is far more than such a line has
		s := strings.TrimSpace(string(line))
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			if s != "" {
				c.noise(s)
			}
			return err
		}
		name, value, _ := strings.Cut(s, ":")
		switch {
		case s == "" && length > 0:
			body := io.LimitReader(r, int64(length))
			if err := json.NewDecoder(body).Decode(v); err != nil {
				return err
			}
			_, err := io.Copy(io.Discard, body) // such as a line end that is counted too
			return err
		case s == "" || strings.EqualFold(name, "Content-Type"):
		case strings.EqualFold(name, "Content-Length"):
			if length, err = strconv.Atoi(strings.TrimSpace(value)); err != nil {
				return fmt.Errorf("a message is %s long", strings.TrimSpace(value))
			}
		default:
			c.noise(s)
		}
	}
	return errors.New("what it says is not the protocol")
}
