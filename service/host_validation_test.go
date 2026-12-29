package service

import "testing"

func TestSSHEndpointValidation(t *testing.T) {
	for _, name := range []string{"localhost", "db-1.lan.", "server_name", "127.0.0.1", "::1", "[::1]", "fe80::1%en0"} {
		if err := validateEndpoint(name, 65535); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"", "ftp://host", "a b", "db:22", "u@host", "host\n", "host/path", "[host]", "..", "bad..name", "256.0.0.1", "-host", "[::1]:2222"} {
		if err := validateEndpoint(name, 22); err == nil {
			t.Errorf("invalid address %q accepted", name)
		}
	}
	for _, port := range []int{-1, 0, 65536} {
		if err := validateEndpoint("localhost", port); err == nil {
			t.Errorf("invalid port %d accepted", port)
		}
	}
}
