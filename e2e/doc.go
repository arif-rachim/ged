// Package e2e holds end-to-end tests for ged. They build the real binary,
// run it in a pseudo terminal, feed its output into a virtual terminal
// emulator and drive it with key presses and mouse clicks, checking what
// is on screen and what ends up on disk. See harness_test.go.
package e2e
