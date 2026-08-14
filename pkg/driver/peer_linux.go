//go:build linux

package driver

import (
	"errors"
	"net"
	"os"
	"syscall"
)

func authorizePeer(connection *net.UnixConn) error {
	raw, err := connection.SyscallConn()
	if err != nil {
		return err
	}
	var credentials *syscall.Ucred
	var socketErr error
	if err := raw.Control(func(fd uintptr) {
		credentials, socketErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return err
	}
	if socketErr != nil {
		return socketErr
	}
	if credentials == nil || int(credentials.Uid) != os.Getuid() {
		return errors.New("storage: peer uid does not match driver owner")
	}
	return nil
}
