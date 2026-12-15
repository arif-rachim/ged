//go:build !unix

package fileio

import "io/fs"

func linkCount(fs.FileInfo) uint64 { return 1 }
