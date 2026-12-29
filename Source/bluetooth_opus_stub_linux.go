//go:build linux && !bluetooth

package main

import "fmt"

// USB-only Linux build stub: the Bluetooth controller-speaker Opus encoder is
// not compiled in. Mirrors bluetooth_opus_ffmpeg_stub_windows.go.

const btOpusPacketSize = 200
const btSpeakerSourceTickMono = 512

type bluetoothOpusStreamEncoder struct{}

func newBluetoothOpusStreamEncoder(_ string) (*bluetoothOpusStreamEncoder, string, error) {
	return nil, "", fmt.Errorf("Bluetooth Opus encoder is not part of this build")
}

func (*bluetoothOpusStreamEncoder) EncodeSourceTick(_ []float32) ([]byte, error) {
	return nil, fmt.Errorf("Bluetooth Opus encoder is not part of this build")
}

func (*bluetoothOpusStreamEncoder) Close() {}

func encodeBluetoothOpusCollisionPCM(_ []float32, _ string) ([][]byte, string, error) {
	return nil, "", fmt.Errorf("Bluetooth Opus encoder is not part of this build")
}
