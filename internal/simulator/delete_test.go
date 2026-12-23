package simulator

import "testing"

// These tests exercise validateUDID only. They must never call Delete,
// which runs `xcrun simctl delete` against the real simulators.

func TestValidateUDID(t *testing.T) {
	valid := []string{
		"3C1DA1FF-D80A-41E7-A44C-9372C5E65A92",
		"00000000-0000-0000-0000-000000000000",
	}
	for _, udid := range valid {
		if err := validateUDID(udid); err != nil {
			t.Errorf("validateUDID(%q) = %v, want nil", udid, err)
		}
	}

	invalid := []string{
		"",
		"all",
		"unavailable",
		"booted",
		"../etc",
		"3c1da1ff-d80a-41e7-a44c-9372c5e65a92", // lowercase
		"3C1DA1FF-D80A-41E7-A44C-9372C5E65A92 all", // trailing keyword
		"3C1DA1FF-D80A-41E7-A44C-9372C5E65A9",      // too short
		"-3C1DA1FF-D80A-41E7-A44C-9372C5E65A92",    // looks like a flag
	}
	for _, udid := range invalid {
		if err := validateUDID(udid); err == nil {
			t.Errorf("validateUDID(%q) = nil, want error", udid)
		}
	}
}
