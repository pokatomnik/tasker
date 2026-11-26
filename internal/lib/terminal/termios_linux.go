//go:build linux

package terminal

import "golang.org/x/sys/unix"

const termiosGetReq = unix.TCGETS
