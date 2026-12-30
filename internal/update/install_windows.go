package update

import (
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Windows permits renaming the running image. MoveFile (syscall.Rename)
// never overwrites a destination, so a recovery copy also excludes another
// simultaneous installer. Keep the old dashboard running until the new
// process has identified itself.
func (h *handler) replace(staged, tag string) error {
	backup := h.exe + ".previous"
	if err := syscall.Rename(h.exe, backup); err != nil {
		return errors.New("cannot move Oracle. Check folder permissions and move any .previous backup aside before retrying")
	}
	restore := func() error {
		if err := syscall.Rename(backup, h.exe); err != nil {
			return fmt.Errorf("close Oracle and restore %s manually by removing the .previous suffix", backup)
		}
		return errors.New("update could not start. The original executable was restored")
	}
	info, err := os.Stat(backup)
	if err != nil || !os.SameFile(info, h.original) {
		return restore()
	}
	if err := syscall.Rename(staged, h.exe); err != nil {
		return restore()
	}
	if err := h.launch(tag); err != nil {
		fmt.Fprintln(os.Stderr, "Oracle update:", err)
		syscall.Rename(h.exe, staged)
		return restore()
	}
	return nil
}

const restartEnv = "WIZORACLE_RESTART"

func (h *handler) launch(tag string) error {
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	handle := syscall.Handle(writer.Fd())
	if err := syscall.SetHandleInformation(handle, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); err != nil {
		return err
	}
	cmd := exec.Command(h.exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d,%s", restartEnv, handle, h.addr))
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{handle}}
	if err := cmd.Start(); err != nil {
		return err
	}
	writer.Close()
	ready := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(io.LimitReader(reader, 128))
		ready <- string(data)
	}()
	select {
	case version := <-ready:
		if version == tag {
			cmd.Process.Release()
			return nil
		}
	case <-time.After(15 * time.Second):
	}
	cmd.Process.Kill()
	cmd.Wait()
	return errors.New("replacement did not report the expected release version")
}

// Resume runs before opening logs or attaching to the game. The inherited
// pipe lets the previous process verify this build before giving up its port.
func Resume() (string, error) {
	value := os.Getenv(restartEnv)
	if value == "" {
		return "", nil
	}
	os.Unsetenv(restartEnv)
	rawHandle, addr, _ := strings.Cut(value, ",")
	listener, err := netip.ParseAddrPort(addr)
	if err != nil || !listener.Addr().IsLoopback() {
		return "", errors.New("invalid dashboard restart address")
	}
	handle, err := strconv.ParseUint(rawHandle, 10, 64)
	if err != nil {
		return "", err
	}
	kind, err := syscall.GetFileType(syscall.Handle(handle))
	if err != nil || kind != syscall.FILE_TYPE_PIPE {
		return "", errors.New("missing update pipe")
	}
	pipe := os.NewFile(uintptr(handle), "update")
	defer pipe.Close()
	parent, err := os.FindProcess(os.Getppid())
	if err != nil {
		return "", err
	}
	if _, err := pipe.WriteString(Version); err != nil {
		parent.Release()
		return "", err
	}
	pipe.Close()
	if _, err := parent.Wait(); err != nil {
		return "", err
	}
	return addr, nil
}
