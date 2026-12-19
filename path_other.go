//go:build !windows

package main

import "os"

func redirectedNode(path string, info os.FileInfo) bool { return unsafeNode(path, info) }
func unsafeNode(_ string, info os.FileInfo) bool        { return info.Mode()&os.ModeSymlink != 0 }
