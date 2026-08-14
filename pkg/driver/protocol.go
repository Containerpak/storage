// Package driver defines the cpak storage driver protocol.
package driver

import (
	"context"
	"encoding/json"
	"errors"
)

const (
	// ProtocolVersion is the current storage driver protocol version.
	ProtocolVersion = 1

	MethodProbe    = "probe"
	MethodPrepare  = "prepare"
	MethodRemove   = "remove"
	MethodGC       = "gc"
	MethodVerify   = "verify"
	MethodShutdown = "shutdown"
)

var (
	ErrInvalidRequest     = errors.New("storage: invalid request")
	ErrUnsupportedVersion = errors.New("storage: unsupported protocol version")
	ErrUnsupportedMethod  = errors.New("storage: unsupported method")
)

// Request is one framed storage driver request.
type Request struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Response is one framed storage driver response.
type Response struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is a protocol error returned by a storage driver.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// Info describes one storage driver implementation.
type Info struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Protocol     int      `json:"protocol"`
	Capabilities []string `json:"capabilities"`
}

// PrepareRequest asks a driver to prepare persistent native checkouts.
type PrepareRequest struct {
	Layers              []string `json:"layers"`
	ExistingOnly        bool     `json:"existing_only,omitempty"`
	ClearPrivilegedBits bool     `json:"clear_privileged_bits,omitempty"`
	OverlayWhiteouts    bool     `json:"overlay_whiteouts,omitempty"`
	PruneLooseBlocks    bool     `json:"prune_loose_blocks,omitempty"`
}

// PrepareResult returns lower directories in OverlayFS priority order.
type PrepareResult struct {
	LowerDirs []string `json:"lower_dirs"`
}

// RemoveRequest asks a driver to remove derived data for layers.
type RemoveRequest struct {
	Layers []string `json:"layers"`
}

// RemoveResult reports how many layer checkouts were removed.
type RemoveResult struct {
	Removed int `json:"removed"`
}

// GCRequest asks a driver to find or remove unreferenced derived data.
type GCRequest struct {
	LiveLayers []string `json:"live_layers"`
	Apply      bool     `json:"apply,omitempty"`
}

// GCResult reports data found by a driver garbage collection pass.
type GCResult struct {
	Layers []string `json:"layers"`
	Bytes  int64    `json:"bytes"`
}

// VerifyRequest asks a driver to verify prepared layer checkouts.
type VerifyRequest struct {
	Layers []string `json:"layers"`
	Repair bool     `json:"repair,omitempty"`
}

// VerifyResult reports the number of verified layer checkouts.
type VerifyResult struct {
	Verified int `json:"verified"`
	Repaired int `json:"repaired,omitempty"`
}

// Handler implements one storage driver.
type Handler interface {
	Probe(context.Context) (Info, error)
	Prepare(context.Context, PrepareRequest) (PrepareResult, error)
	Remove(context.Context, RemoveRequest) (RemoveResult, error)
	GC(context.Context, GCRequest) (GCResult, error)
	Verify(context.Context, VerifyRequest) (VerifyResult, error)
}
