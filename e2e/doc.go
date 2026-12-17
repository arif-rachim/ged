// Package e2e holds end-to-end tests for ged. They build the real binary,
// run it in a pseudo terminal, feed its output into a virtual terminal
// emulator and drive it with key presses and mouse clicks, checking what
// is on screen and what ends up on disk. See harness_test.go.
//
// To see which code they reach:
//
//	mkdir /tmp/cov && GED_COVERDIR=/tmp/cov go test -count=1 ./e2e
//	go tool covdata textfmt -i=/tmp/cov -o /tmp/cov.txt
//	go tool cover -func=/tmp/cov.txt
package e2e
