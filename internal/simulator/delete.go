package simulator

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// ErrNoXcode is returned when xcrun is not installed, i.e. there are no
// Xcode command line tools on this machine.
var ErrNoXcode = errors.New("xcrun not found: Xcode command line tools are not installed")

// uuidPattern matches a simulator device UDID or runtime identifier: an
// uppercase UUID and nothing else. simctl also accepts keywords such as "all"
// and "unavailable", which must never reach it from this package.
var uuidPattern = regexp.MustCompile(`^[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}$`)

// validateUDID returns an error unless id is a single uppercase UUID.
func validateUDID(id string) error {
	if !uuidPattern.MatchString(id) {
		return fmt.Errorf("refusing to delete %q: not a simulator identifier", id)
	}
	return nil
}

// Delete removes one simulator device with `xcrun simctl delete <udid>`, which
// also unregisters it from CoreSimulator. Removing the folder directly would
// leave Xcode with a stale device. It acts on the default device set only.
func Delete(ctx context.Context, udid string) error {
	if err := validateUDID(udid); err != nil {
		return err
	}
	_, err := xcrun(ctx, "simctl", "delete", udid)
	return err
}

// xcrun runs xcrun with args and returns its standard output. On failure the
// error includes what xcrun printed to standard error.
func xcrun(ctx context.Context, args ...string) ([]byte, error) {
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "xcrun", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrNoXcode
	}
	if err != nil {
		name := strings.Join(args, " ")
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("xcrun %s: %w: %s", name, err, msg)
		}
		return nil, fmt.Errorf("xcrun %s: %w", name, err)
	}
	return out, nil
}
