//go:build linux

package main

// Update guidance on Linux: there is no Windows updater executable. The Linux
// installer rebuilds/updates the Bridge and restages the BeamNG mod ZIP.
const updaterCommandName = "the Linux installer (install_linux.sh)"
