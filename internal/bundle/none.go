//go:build !bundle

package bundle

// A plain build carries no runtimes.
var (
	payload  []byte
	manifest string
)
