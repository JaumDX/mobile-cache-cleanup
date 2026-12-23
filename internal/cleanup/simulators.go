package cleanup

import (
	"context"
	"errors"
	"io/fs"

	"mobile-cache-cleanup/internal/simulator"
)

// Simulators is the Source for Xcode simulator devices. Devices are deleted
// with `xcrun simctl delete` (see ADR 0003), not by removing their folders.
type Simulators struct {
	dir string
}

// NewSimulators returns the Source for the simulator devices in dir.
func NewSimulators(dir string) *Simulators {
	return &Simulators{dir: dir}
}

// Name implements Source.
func (s *Simulators) Name() string { return "Simulators" }

// Path implements Source.
func (s *Simulators) Path() string { return s.dir }

// Scan implements Source.
func (s *Simulators) Scan(ctx context.Context) ([]Item, error) {
	devices, err := simulator.Scan(ctx, s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(devices))
	for _, d := range devices {
		it := Item{
			ID:     d.UDID,
			Name:   d.Name,
			Detail: d.Runtime,
			Path:   d.Path,
			Size:   d.Size,
			Err:    d.Err,
		}
		if it.Name == "" {
			it.Name = "(unknown device)"
		}
		if d.Booted {
			it.Warning = "running"
		}
		items = append(items, it)
	}
	return items, nil
}

// Delete implements Source.
func (s *Simulators) Delete(ctx context.Context, it Item) error {
	return simulator.Delete(ctx, it.ID)
}
