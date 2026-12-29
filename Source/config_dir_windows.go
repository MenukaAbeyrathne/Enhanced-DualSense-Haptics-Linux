//go:build windows

package main

// platformConfigDir is empty on Windows: the original exe-relative Config
// folder behavior is preserved.
func platformConfigDir() string { return "" }
