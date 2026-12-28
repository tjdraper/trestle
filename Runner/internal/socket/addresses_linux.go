package socket

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// watchAddresses hears of address changes from the kernel, over netlink.
func watchAddresses(ctx context.Context) (<-chan struct{}, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, unix.NETLINK_ROUTE)
	if err != nil {
		return nil, fmt.Errorf("socket: opening netlink: %w", err)
	}
	groups := &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: unix.RTMGRP_IPV4_IFADDR | unix.RTMGRP_IPV6_IFADDR}
	if err := unix.Bind(fd, groups); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("socket: joining netlink's address groups: %w", err)
	}
	announcements := os.NewFile(uintptr(fd), "netlink")
	stop := context.AfterFunc(ctx, func() { _ = announcements.Close() })
	changes := make(chan struct{}, 1)
	go func() {
		defer close(changes)
		defer func() { _ = announcements.Close() }()
		defer stop()
		// What changed isn't read, so a message cut short is fine.
		buffer := make([]byte, 4096)
		for {
			// ENOBUFS means announcements were dropped, so something changed.
			if _, err := announcements.Read(buffer); err != nil && !errors.Is(err, unix.ENOBUFS) {
				return
			}
			signal(changes)
		}
	}()
	return changes, nil
}
