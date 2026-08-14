// Package conformance provides reusable storage driver contract tests.
package conformance

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/containerpak/storage/pkg/driver"
)

// Harness supplies one isolated driver and its assigned runtime root.
type Harness struct {
	New  func(*testing.T) driver.Handler
	Root func(*testing.T) string
	Seed func(*testing.T, string)
}

// Run checks the protocol behavior required by cpak.
func Run(t *testing.T, harness Harness) {
	t.Helper()
	t.Run("probe", func(t *testing.T) {
		info, err := harness.New(t).Probe(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if info.Name == "" || info.Version == "" || info.Protocol != driver.ProtocolVersion {
			t.Fatalf("driver info = %+v", info)
		}
	})
	t.Run("prepare", func(t *testing.T) {
		handler := harness.New(t)
		harness.Seed(t, "base")
		harness.Seed(t, "top")
		result, err := handler.Prepare(context.Background(), driver.PrepareRequest{
			Layers: []string{"base", "top"}, ClearPrivilegedBits: true, OverlayWhiteouts: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.LowerDirs) != 2 {
			t.Fatalf("lower dirs = %v", result.LowerDirs)
		}
		for _, root := range result.LowerDirs {
			if _, err := driver.ValidateDriverPath(harness.Root(t), root); err != nil {
				t.Fatal(err)
			}
		}
		if filepath.Base(filepath.Dir(result.LowerDirs[0])) != "top" && filepath.Base(result.LowerDirs[0]) != "top" {
			t.Fatalf("highest-priority layer is not first: %v", result.LowerDirs)
		}
		cached, err := handler.Prepare(context.Background(), driver.PrepareRequest{Layers: []string{"base", "top"}, ExistingOnly: true, ClearPrivilegedBits: true, OverlayWhiteouts: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(cached.LowerDirs) != len(result.LowerDirs) {
			t.Fatalf("cached lower dirs = %v", cached.LowerDirs)
		}
	})
	t.Run("invalid-layer", func(t *testing.T) {
		_, err := harness.New(t).Prepare(context.Background(), driver.PrepareRequest{Layers: []string{"../escape"}})
		if err == nil {
			t.Fatal("driver accepted an invalid layer id")
		}
	})
}
