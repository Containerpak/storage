//go:build !linux

package driver

import "net"

func authorizePeer(*net.UnixConn) error { return nil }
