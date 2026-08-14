package driver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
)

// Server exposes one storage driver on a private Unix socket.
type Server struct {
	SocketPath string
	Handler    Handler

	listener *net.UnixListener
	ctx      context.Context
	stop     context.CancelFunc
	once     sync.Once
}

// Serve accepts requests until the context is cancelled or Shutdown is called.
func (s *Server) Serve(ctx context.Context) error {
	if s.SocketPath == "" || s.Handler == nil {
		return errors.New("storage: server socket and handler are required")
	}
	if err := os.MkdirAll(filepath.Dir(s.SocketPath), 0o700); err != nil {
		return err
	}
	if err := removeSocket(s.SocketPath); err != nil {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.SocketPath, Net: "unix"})
	if err != nil {
		return err
	}
	s.listener = listener
	defer func() {
		listener.Close()
		os.Remove(s.SocketPath)
	}()
	if err := os.Chmod(s.SocketPath, 0o600); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	s.ctx = ctx
	s.stop = cancel
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	for {
		connection, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.serveConnection(connection)
	}
}

func (s *Server) serveConnection(connection *net.UnixConn) {
	defer connection.Close()
	if err := authorizePeer(connection); err != nil {
		return
	}
	frame, err := readFrame(connection)
	if err != nil {
		s.writeResponse(connection, Response{Version: ProtocolVersion, Error: protocolError("invalid_request", err)})
		return
	}
	var request Request
	if err := decodeJSON(frame, &request); err != nil {
		s.writeResponse(connection, Response{Version: ProtocolVersion, Error: protocolError("invalid_request", err)})
		return
	}
	response := s.handle(s.ctx, request)
	s.writeResponse(connection, response)
}

func (s *Server) handle(ctx context.Context, request Request) Response {
	response := Response{Version: ProtocolVersion, ID: request.ID}
	if request.Version != ProtocolVersion {
		response.Error = protocolError("unsupported_version", ErrUnsupportedVersion)
		return response
	}
	if request.ID == "" || request.Method == "" {
		response.Error = protocolError("invalid_request", ErrInvalidRequest)
		return response
	}
	var result any
	var err error
	switch request.Method {
	case MethodProbe:
		result, err = s.Handler.Probe(ctx)
	case MethodPrepare:
		var value PrepareRequest
		err = decodePayload(request.Payload, &value)
		if err == nil {
			result, err = s.Handler.Prepare(ctx, value)
		}
	case MethodRemove:
		var value RemoveRequest
		err = decodePayload(request.Payload, &value)
		if err == nil {
			result, err = s.Handler.Remove(ctx, value)
		}
	case MethodGC:
		var value GCRequest
		err = decodePayload(request.Payload, &value)
		if err == nil {
			result, err = s.Handler.GC(ctx, value)
		}
	case MethodVerify:
		var value VerifyRequest
		err = decodePayload(request.Payload, &value)
		if err == nil {
			result, err = s.Handler.Verify(ctx, value)
		}
	case MethodShutdown:
		result = struct{}{}
		go s.Stop()
	default:
		err = ErrUnsupportedMethod
	}
	if err != nil {
		code := "driver_error"
		if errors.Is(err, ErrInvalidRequest) {
			code = "invalid_request"
		} else if errors.Is(err, ErrUnsupportedMethod) {
			code = "unsupported_method"
		}
		response.Error = protocolError(code, err)
		return response
	}
	response.Result, err = json.Marshal(result)
	if err != nil {
		response.Error = protocolError("driver_error", err)
	}
	return response
}

// Stop stops a running server.
func (s *Server) Stop() {
	s.once.Do(func() {
		if s.stop != nil {
			s.stop()
		}
		if s.listener != nil {
			s.listener.Close()
		}
	})
}

func (s *Server) writeResponse(connection net.Conn, response Response) {
	_ = json.NewEncoder(connection).Encode(response)
}

func decodePayload(data json.RawMessage, value any) error {
	if len(data) == 0 {
		data = []byte("{}")
	}
	if err := decodeJSON(data, value); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	return nil
}

func decodeJSON(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("storage: protocol contains more than one JSON value")
		}
		return err
	}
	return nil
}

func protocolError(code string, err error) *Error {
	return &Error{Code: code, Message: err.Error()}
}

func removeSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return errors.New("storage: socket path is occupied by a non-socket file")
	}
	connection, err := net.Dial("unix", path)
	if err == nil {
		connection.Close()
		return errors.New("storage: socket is already active")
	}
	return os.Remove(path)
}
