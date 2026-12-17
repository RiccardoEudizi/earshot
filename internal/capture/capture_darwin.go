//go:build darwin

package capture

import "errors"

// Open will tap Core Audio's process mix. Until that backend lands, the
// error points at the supported paths.
func Open(kind Kind) (*Stream, error) {
	return nil, errors.New("capture: the Core Audio tap backend is not built yet; use a macOS build with the loopback entitlement or pick a BlackHole input")
}
