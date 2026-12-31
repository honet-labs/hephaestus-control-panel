package repository

import "testing"

// A stale client or an empty field must not store a value the UI has no way to
// render, so unknown protocols and device types fall back to the defaults.
func TestNormalizeRemoteAccessFields(t *testing.T) {
	protocols := map[string]string{
		"ssh": "ssh", "RDP": "rdp", " VNC ": "vnc", "telnet": "telnet",
		"": "ssh", "smtp": "ssh",
	}
	for in, want := range protocols {
		if got := normalizeRemoteProtocol(in); got != want {
			t.Errorf("normalizeRemoteProtocol(%q) = %q, want %q", in, got, want)
		}
	}

	deviceTypes := map[string]string{
		"vm-linux": "vm-linux", "VM-Windows": "vm-windows", "router": "router", "switch": "switch",
		"": "vm-linux", "printer": "vm-linux",
	}
	for in, want := range deviceTypes {
		if got := normalizeRemoteDeviceType(in); got != want {
			t.Errorf("normalizeRemoteDeviceType(%q) = %q, want %q", in, got, want)
		}
	}
}
