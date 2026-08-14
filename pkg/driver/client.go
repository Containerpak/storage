package driver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

const maxFrameSize = 1 << 20

// Client calls a storage driver over a Unix socket.
type Client struct {
	SocketPath string
	Timeout    time.Duration
	counter    atomic.Uint64
}

// Call sends one typed request and decodes its result.
func (c *Client) Call(ctx context.Context, method string, input, output any) error {
	if c.SocketPath == "" {
		return errors.New("storage: socket path is required")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	connection, err := dialer.DialContext(ctx, "unix", c.SocketPath)
	if err != nil {
		return err
	}
	defer connection.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := connection.SetDeadline(deadline); err != nil {
			return err
		}
	} else if err := connection.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}

	payload, err := json.Marshal(input)
	if err != nil {
		return err
	}
	id := strconv.Itoa(os.Getpid()) + ":" + strconv.FormatUint(c.counter.Add(1), 10)
	request := Request{Version: ProtocolVersion, ID: id, Method: method, Payload: payload}
	if err := json.NewEncoder(connection).Encode(request); err != nil {
		return err
	}
	frame, err := readFrame(connection)
	if err != nil {
		return err
	}
	var response Response
	decoder := json.NewDecoder(bytes.NewReader(frame))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return err
	}
	if response.Version != ProtocolVersion {
		return ErrUnsupportedVersion
	}
	if response.ID != id {
		return errors.New("storage: response id does not match request")
	}
	if response.Error != nil {
		return response.Error
	}
	if output == nil || len(response.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(response.Result, output); err != nil {
		return fmt.Errorf("storage: decode %s result: %w", method, err)
	}
	return nil
}

// Probe returns the driver identity and supported protocol version.
func (c *Client) Probe(ctx context.Context) (Info, error) {
	var result Info
	err := c.Call(ctx, MethodProbe, struct{}{}, &result)
	return result, err
}

// Prepare asks the driver for persistent native layer paths.
func (c *Client) Prepare(ctx context.Context, request PrepareRequest) (PrepareResult, error) {
	var result PrepareResult
	err := c.Call(ctx, MethodPrepare, request, &result)
	return result, err
}

// Remove removes derived layer data.
func (c *Client) Remove(ctx context.Context, request RemoveRequest) (RemoveResult, error) {
	var result RemoveResult
	err := c.Call(ctx, MethodRemove, request, &result)
	return result, err
}

// GC finds or removes unreferenced derived data.
func (c *Client) GC(ctx context.Context, request GCRequest) (GCResult, error) {
	var result GCResult
	err := c.Call(ctx, MethodGC, request, &result)
	return result, err
}

// Verify checks prepared layer data.
func (c *Client) Verify(ctx context.Context, request VerifyRequest) (VerifyResult, error) {
	var result VerifyResult
	err := c.Call(ctx, MethodVerify, request, &result)
	return result, err
}

// Shutdown asks a local driver service to exit.
func (c *Client) Shutdown(ctx context.Context) error {
	return c.Call(ctx, MethodShutdown, struct{}{}, nil)
}
