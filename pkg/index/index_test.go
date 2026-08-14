package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/containerpak/storage/pkg/driver"
)

func TestIndexRoundTripAndPriority(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "layers", "base", "rootfs")
	top := filepath.Join(root, "layers", "top", "rootfs")
	for _, path := range []string{base, top} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	index := New("test")
	if err := index.Set(root, []string{"base", "top"}, driver.PrepareResult{LowerDirs: []string{top, base}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "index.json")
	if err := Write(path, index); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := loaded.Resolve(root, []string{"base", "top"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 2 || resolved[0] != top || resolved[1] != base {
		t.Fatalf("resolved = %v", resolved)
	}
}

func TestIndexRejectsDriverEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	index := New("test")
	err := index.Set(root, []string{"layer"}, driver.PrepareResult{LowerDirs: []string{outside}})
	if err == nil {
		t.Fatal("index accepted a driver path outside its root")
	}
}
