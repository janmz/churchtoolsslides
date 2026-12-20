//go:build !windows

package webui

// roots lists the starting points of the file system.
func roots() []string { return []string{"/"} }
