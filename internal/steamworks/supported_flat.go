//go:build ((windows || linux) && amd64) || darwin

package steamworks

// Supported: this build talks to the Steam client (64-bit Windows and Linux, and macOS).
const Supported = true
