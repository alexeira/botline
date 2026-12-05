package clipwatch

import (
	"bufio"
	"encoding/json"
	"strings"
)

func Parse(line []byte) (string, bool) {
	var c struct {
		Text      *string `json:"text"`
		Concealed bool    `json:"concealed"`
	}
	if json.Unmarshal(line, &c) != nil || c.Concealed || c.Text == nil || strings.TrimSpace(*c.Text) == "" {
		return "", false
	}
	return *c.Text, true
}

const maxLine = 8 << 20

// readLine returns the next line, or nil for a line over max: a huge copy is
// skipped and the watcher keeps going, where a Scanner would stop for good.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var line []byte
	over := false
	for {
		frag, err := r.ReadSlice('\n')
		if !over {
			if len(line)+len(frag) > max {
				over, line = true, nil
			} else {
				line = append(line, frag...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return line, err
	}
}
