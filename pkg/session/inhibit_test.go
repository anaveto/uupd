package session

import (
	"syscall"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestInhibitTypesCoverSleepAndLidSwitch(t *testing.T) {
	for _, want := range []string{"sleep", "handle-lid-switch"} {
		found := false
		for _, got := range inhibitTypes {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("inhibitTypes is missing %q: %v", want, inhibitTypes)
		}
	}
}

func TestReleaseInhibitorsClosesDescriptors(t *testing.T) {
	var first [2]int
	var second [2]int
	if err := syscall.Pipe(first[:]); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Pipe(second[:]); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(first[0]) }()
	defer func() { _ = syscall.Close(second[0]) }()

	fds := []dbus.UnixFD{dbus.UnixFD(first[1]), dbus.UnixFD(second[1])}
	releaseInhibitors(fds)()

	if _, err := syscall.Write(first[1], []byte("x")); err == nil {
		t.Fatal("first inhibitor descriptor was not closed")
	}
	if _, err := syscall.Write(second[1], []byte("x")); err == nil {
		t.Fatal("second inhibitor descriptor was not closed")
	}
}

func TestInhibitRetriesWhileSleepIsInProgress(t *testing.T) {
	calls := 0
	call := func(string) (dbus.UnixFD, error) {
		calls++
		if calls < 3 {
			return 0, dbus.Error{Name: "org.freedesktop.login1.OperationInProgress"}
		}
		return 7, nil
	}
	fd, err := inhibit(call, "sleep", 0)
	if err != nil || fd != 7 || calls != 3 {
		t.Fatalf("got fd %d, err %v after %d calls; want fd 7, no error after 3 calls", fd, err, calls)
	}
}

func TestInhibitGivesUpWhileSleepStaysInProgress(t *testing.T) {
	calls := 0
	call := func(string) (dbus.UnixFD, error) {
		calls++
		return 0, dbus.Error{Name: "org.freedesktop.login1.OperationInProgress"}
	}
	if _, err := inhibit(call, "sleep", 0); err == nil || calls != inhibitTries {
		t.Fatalf("got err %v after %d calls; want an error after %d calls", err, calls, inhibitTries)
	}
}

func TestInhibitDoesNotRetryOtherErrors(t *testing.T) {
	calls := 0
	call := func(string) (dbus.UnixFD, error) {
		calls++
		return 0, dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied"}
	}
	if _, err := inhibit(call, "sleep", 0); err == nil || calls != 1 {
		t.Fatalf("got err %v after %d calls; want an error after 1 call", err, calls)
	}
}
