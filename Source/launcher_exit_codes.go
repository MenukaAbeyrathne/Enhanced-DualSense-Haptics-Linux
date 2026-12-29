package main

// Exit codes used only for coordination with START_BRIDGE.exe.
// They are not user-facing error codes.
const (
	launcherExitControllerDisconnected = 10
	launcherExitTransportNotReady      = 11
	// The bridge was asked for a control socket but could not create it.
	// The hub reports this instead of running a bridge that cannot be controlled.
	launcherExitControlSocketFailed = 12
)
