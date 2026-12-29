//go:build !windows && (!linux || (!usb && !bluetooth))

package main

import "fmt"

func main() {
	fmt.Println("Enhanced PS5 DualSense Haptics Bridge")
	fmt.Println("Build with -tags usb (USB + ALSA haptics) or -tags bluetooth (Bluetooth).")
	fmt.Println("On Linux use Source/scripts/build_linux.sh or the repository install_linux.sh.")
}
