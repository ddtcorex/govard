//go:build !race

package testutil

// RaceDetectorEnabled reports whether the binary was built with the race
// detector. See race_on.go for why this is a build tag.
const RaceDetectorEnabled = false
