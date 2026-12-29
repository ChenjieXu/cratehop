//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris && !windows

package config

import "os"

// Other targets retain the preexisting optimistic snapshot check.
func tryLock(*os.File, bool) error { return nil }
