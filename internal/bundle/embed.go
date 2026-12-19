//go:build bundle

package bundle

import _ "embed"

// Built with -tags bundle after scripts/bundle.sh has put the payload here.

//go:embed payload.tar.gz
var payload []byte

//go:embed manifest.txt
var manifest string
