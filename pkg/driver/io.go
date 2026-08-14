package driver

import (
	"bufio"
	"errors"
	"io"
)

func readFrame(reader io.Reader) ([]byte, error) {
	buffer := bufio.NewReaderSize(reader, maxFrameSize+1)
	frame, err := buffer.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) || len(frame) > maxFrameSize {
		return nil, errorsFrameTooLarge
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return frame, nil
}

var errorsFrameTooLarge = &frameSizeError{}

type frameSizeError struct{}

func (*frameSizeError) Error() string { return "storage: protocol frame is too large" }
