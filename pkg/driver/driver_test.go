package driver

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testHandler struct {
	root string
}

func (h *testHandler) Probe(context.Context) (Info, error) {
	return Info{Name: "test", Version: "1", Protocol: ProtocolVersion, Capabilities: []string{MethodPrepare}}, nil
}

func (h *testHandler) Prepare(_ context.Context, request PrepareRequest) (PrepareResult, error) {
	if err := ValidateLayerIDs(request.Layers); err != nil {
		return PrepareResult{}, err
	}
	result := PrepareResult{LowerDirs: make([]string, 0, len(request.Layers))}
	for index := len(request.Layers) - 1; index >= 0; index-- {
		root := filepath.Join(h.root, request.Layers[index])
		if err := os.MkdirAll(root, 0o755); err != nil {
			return PrepareResult{}, err
		}
		result.LowerDirs = append(result.LowerDirs, root)
	}
	return result, nil
}

func (h *testHandler) Remove(_ context.Context, request RemoveRequest) (RemoveResult, error) {
	return RemoveResult{Removed: len(request.Layers)}, nil
}

func (h *testHandler) GC(_ context.Context, request GCRequest) (GCResult, error) {
	return GCResult{Layers: request.LiveLayers}, nil
}

func (h *testHandler) Verify(_ context.Context, request VerifyRequest) (VerifyResult, error) {
	return VerifyResult{Verified: len(request.Layers)}, nil
}

func TestClientServerProtocol(t *testing.T) {
	root := t.TempDir()
	socket := filepath.Join(root, "driver.sock")
	server := &Server{SocketPath: socket, Handler: &testHandler{root: filepath.Join(root, "layers")}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx) }()
	waitForSocket(t, socket)

	client := Client{SocketPath: socket, Timeout: time.Second}
	info, err := client.Probe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "test" || info.Protocol != ProtocolVersion {
		t.Fatalf("probe = %+v", info)
	}
	prepared, err := client.Prepare(context.Background(), PrepareRequest{Layers: []string{"base", "top"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.LowerDirs) != 2 || filepath.Base(prepared.LowerDirs[0]) != "top" {
		t.Fatalf("prepared = %+v", prepared)
	}
	if err := client.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not stop")
	}
}

func TestServerRejectsUnknownPayloadFields(t *testing.T) {
	server := &Server{Handler: &testHandler{root: t.TempDir()}}
	response := server.handle(context.Background(), Request{
		Version: ProtocolVersion,
		ID:      "1",
		Method:  MethodPrepare,
		Payload: []byte(`{"layers":["base"],"root":"/tmp"}`),
	})
	if response.Error == nil || response.Error.Code != "invalid_request" {
		t.Fatalf("response = %+v", response)
	}
}

func TestServerRejectsTrailingPayloadValues(t *testing.T) {
	server := &Server{Handler: &testHandler{root: t.TempDir()}}
	response := server.handle(context.Background(), Request{
		Version: ProtocolVersion,
		ID:      "1",
		Method:  MethodPrepare,
		Payload: []byte(`{"layers":["base"]}{}`),
	})
	if response.Error == nil || response.Error.Code != "invalid_request" {
		t.Fatalf("response = %+v", response)
	}
}

func TestValidateDriverPath(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "layers", "one")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateDriverPath(root, inside); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if _, err := ValidateDriverPath(root, outside); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("outside path error = %v", err)
	}
	escape := filepath.Join(root, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateDriverPath(root, escape); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("symlink escape error = %v", err)
	}
}

func TestValidateLayerIDs(t *testing.T) {
	for _, ids := range [][]string{{"../escape"}, {"same", "same"}, {"name/child"}, {""}} {
		if err := ValidateLayerIDs(ids); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("ids %q error = %v", ids, err)
		}
	}
	if err := ValidateLayerIDs([]string{"sha256:0123", "runtime-1"}); err != nil {
		t.Fatal(err)
	}
}

func waitForSocket(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("socket did not become ready")
}
