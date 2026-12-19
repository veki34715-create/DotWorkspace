//go:build !windows

package main

import "os"

func samePath(a, b string) bool                  { return a == b }
func unsafeNode(_ string, info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
