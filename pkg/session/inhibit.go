package session

import (
	"errors"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	login1Dest    = "org.freedesktop.login1"
	login1Path    = "/org/freedesktop/login1"
	login1Manager = "org.freedesktop.login1.Manager"

	operationInProgress = "org.freedesktop.login1.OperationInProgress"
	inhibitTries        = 30
	inhibitRetryDelay   = time.Second
)

var inhibitTypes = []string{"sleep", "handle-lid-switch"}

// InhibitSuspend holds the locks it managed to take and reports the first failure.
func InhibitSuspend() (func(), error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, err
	}

	var fds []dbus.UnixFD
	var firstErr error
	call := func(what string) (dbus.UnixFD, error) {
		var fd dbus.UnixFD
		err := conn.Object(login1Dest, login1Path).
			Call(login1Manager+".Inhibit", 0, what, "uupd", "System update in progress", "block").
			Store(&fd)
		return fd, err
	}
	for _, what := range inhibitTypes {
		fd, err := inhibit(call, what, inhibitRetryDelay)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		fds = append(fds, fd)
	}
	if len(fds) == 0 {
		return nil, firstErr
	}

	return releaseInhibitors(fds), firstErr
}

func inhibit(call func(string) (dbus.UnixFD, error), what string, delay time.Duration) (dbus.UnixFD, error) {
	var fd dbus.UnixFD
	var err error
	for range inhibitTries {
		fd, err = call(what)
		var dbusErr dbus.Error
		if !errors.As(err, &dbusErr) || dbusErr.Name != operationInProgress {
			break
		}
		time.Sleep(delay)
	}
	return fd, err
}

func releaseInhibitors(fds []dbus.UnixFD) func() {
	return func() {
		for _, fd := range fds {
			_ = syscall.Close(int(fd))
		}
	}
}
