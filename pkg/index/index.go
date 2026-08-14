// Package index stores prepared storage driver paths for daemon-free launches.
package index

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/containerpak/storage/pkg/driver"
)

const Format = 1

// Index maps immutable layer identifiers to prepared native directories.
type Index struct {
	Format int               `json:"format"`
	Driver string            `json:"driver"`
	Layers map[string]string `json:"layers"`
}

// New creates an empty runtime index for a driver.
func New(name string) Index {
	return Index{Format: Format, Driver: name, Layers: make(map[string]string)}
}

// Load reads and validates a runtime index.
func Load(path string) (Index, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Index{}, err
	}
	var index Index
	if err := json.Unmarshal(data, &index); err != nil {
		return Index{}, err
	}
	if index.Format != Format || index.Driver == "" || index.Layers == nil {
		return Index{}, errors.New("storage: invalid runtime index")
	}
	return index, nil
}

// Set records a prepared result. Input layers use image order and lower dirs use OverlayFS order.
func (i *Index) Set(root string, layers []string, result driver.PrepareResult) error {
	if err := driver.ValidateLayerIDs(layers); err != nil {
		return err
	}
	if len(layers) != len(result.LowerDirs) {
		return errors.New("storage: driver returned an unexpected number of lower directories")
	}
	if i.Layers == nil {
		i.Layers = make(map[string]string)
	}
	for index, path := range result.LowerDirs {
		path, err := driver.ValidateDriverPath(root, path)
		if err != nil {
			return err
		}
		layer := layers[len(layers)-1-index]
		i.Layers[layer] = path
	}
	return nil
}

// Resolve returns prepared directories in OverlayFS priority order.
func (i Index) Resolve(root string, layers []string) ([]string, error) {
	if err := driver.ValidateLayerIDs(layers); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(layers))
	for index := len(layers) - 1; index >= 0; index-- {
		path, exists := i.Layers[layers[index]]
		if !exists {
			return nil, driver.ErrInvalidRequest
		}
		path, err := driver.ValidateDriverPath(root, path)
		if err != nil {
			return nil, err
		}
		result = append(result, path)
	}
	return result, nil
}

// Remove deletes layer entries from the index.
func (i *Index) Remove(layers []string) {
	for _, layer := range layers {
		delete(i.Layers, layer)
	}
}

// Write atomically replaces a runtime index.
func Write(path string, index Index) error {
	if index.Format != Format || index.Driver == "" || index.Layers == nil {
		return errors.New("storage: invalid runtime index")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".index.partial-")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	syncErr := parent.Sync()
	closeErr := parent.Close()
	return errors.Join(syncErr, closeErr)
}
