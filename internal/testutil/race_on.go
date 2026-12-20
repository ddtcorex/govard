//go:build race

package testutil

// RaceDetectorEnabled reports whether the binary was built with the race
// detector. It is a build tag rather than a runtime check because Go exposes no
// runtime API for it -- the `race` tag is set automatically by `-race`.
const RaceDetectorEnabled = true
