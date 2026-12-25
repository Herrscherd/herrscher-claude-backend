package claude

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/Herrscherd/herrscher-backend-kit/child"
)

type readLine struct {
	data []byte
	err  error
}

const maxStreamLineBytes = 16 << 20

const lineReadBufferBytes = 4 << 10

// ErrStreamLineTooLong matches a stream line that does not end within the size limit.
// The turn is not retried: the CLI may already have acted on the lines before it.
var ErrStreamLineTooLong = errors.New("claude stream line exceeds the size limit")

func readBoundedLine(reader *bufio.Reader) ([]byte, error) {
	line, err := child.ReadLine(reader, maxStreamLineBytes)
	if errors.Is(err, child.ErrLineTooLong) {
		return nil, fmt.Errorf("%w: no line end within %d bytes", ErrStreamLineTooLong, maxStreamLineBytes)
	}
	return line, err
}

func startLineReader(source io.Reader, done <-chan struct{}) chan readLine {
	lines := make(chan readLine)
	go func() {
		defer close(lines)
		reader := bufio.NewReaderSize(source, lineReadBufferBytes)
		for {
			data, err := readBoundedLine(reader)
			select {
			case lines <- readLine{data, err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return lines
}
