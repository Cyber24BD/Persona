//go:build android

package app

// LocalServerSupported reports whether Persona may listen on a local loopback
// HTTP port (health check + MCP endpoint). Android has no other-app isolation
// boundary on 127.0.0.1, so the shared local server stays disabled there.
func LocalServerSupported() bool { return false }
