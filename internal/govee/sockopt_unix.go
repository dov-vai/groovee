//go:build unix

package govee

import "syscall"

// setSocketOptions enables broadcast sends and address reuse on the raw socket.
func setSocketOptions(fd int) error {
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1); err != nil {
		return err
	}
	return syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
}
