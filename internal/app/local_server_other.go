//go:build !android

package app

// LocalServerSupported reports whether Persona may listen on a local loopback
// HTTP port (health check + MCP endpoint). Desktop platforms support it.
func LocalServerSupported() bool { return true }
