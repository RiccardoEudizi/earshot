//go:build windows

package capture

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/gen2brain/malgo"
)

// Open starts WASAPI loopback (system audio) or the default microphone.
func Open(kind Kind) (*Stream, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("wasapi: %w", err)
	}
	cfg := malgo.DefaultDeviceConfig(malgo.Loopback)
	if kind == Mic {
		cfg = malgo.DefaultDeviceConfig(malgo.Capture)
	}
	// miniaudio converts the endpoint's mix format to the 16 kHz mono the
	// pipeline uses, with a stateful resampler, so blocks are small enough
	// for the meter to move smoothly.
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = 1
	cfg.SampleRate = 16000
	cfg.PeriodSizeInMilliseconds = 20
	cfg.Resampling.Algorithm = malgo.ResampleAlgorithmLinear
	cfg.Resampling.Linear.LpfOrder = 4

	// Loopback is attached to a render endpoint; capture to the default
	// input endpoint.
	devices, derr := ctx.Devices(malgo.Playback)
	if kind == Mic {
		devices, derr = ctx.Devices(malgo.Capture)
	}
	if derr == nil && len(devices) > 0 {
		var pick *malgo.DeviceInfo
		for i := range devices {
			if devices[i].IsDefault != 0 {
				pick = &devices[i]
				break
			}
		}
		if pick == nil {
			pick = &devices[0]
		}
		cfg.Capture.DeviceID = unsafe.Pointer(&pick.ID)
	}

	ch := make(chan []float32, 64)
	var once sync.Once
	var device *malgo.Device

	onData := func(_, in []byte, frames uint32) {
		if len(in) == 0 {
			return
		}
		inter := unsafe.Slice((*float32)(unsafe.Pointer(&in[0])), len(in)/4)
		mono := make([]float32, len(inter))
		copy(mono, inter)
		push(ch, mono)
	}

	device, err = malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{Data: onData})
	if err != nil {
		ctx.Uninit()
		ctx.Free()
		return nil, fmt.Errorf("wasapi: %w", err)
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	name := "System audio"
	if kind == Mic {
		name = "Microphone"
	}
	stop := func() {
		once.Do(func() {
			device.Stop()
			device.Uninit()
			ctx.Uninit()
			ctx.Free()
			close(ch)
		})
	}
	return &Stream{Name: name, Frames: ch, closer: stop}, nil
}
