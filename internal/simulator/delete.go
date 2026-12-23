package simulator

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// udidPattern matches a simulator UDID: an uppercase UUID and nothing else.
// simctl also accepts keywords such as "all" and "unavailable", which must
// never reach it from this package.
var udidPattern = regexp.MustCompile(`^[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}$`)

// validateUDID returns an error unless udid is a single simulator UDID.
func validateUDID(udid string) error {
	if !udidPattern.MatchString(udid) {
		return fmt.Errorf("refusing to delete %q: not a simulator UDID", udid)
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
	out, err := exec.CommandContext(ctx, "xcrun", "simctl", "delete", udid).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("simctl delete %s: %w: %s", udid, err, msg)
		}
		return fmt.Errorf("simctl delete %s: %w", udid, err)
	}
	return nil
}
