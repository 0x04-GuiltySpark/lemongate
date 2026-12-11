package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var errSetupCancelled = errors.New("setup cancelled; configuration was not saved")

// terminalPrompter owns input while setup runs. Readiness polling allows signal
// cancellation without leaving a blocked reader behind or changing fd flags.
type terminalPrompter struct {
	input  *os.File
	output io.Writer
}

func terminalState(input *os.File) (syscall.Termios, error) {
	var state syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, input.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&state)))
	if errno != 0 {
		return state, errno
	}
	return state, nil
}
func setTerminalState(input *os.File, state *syscall.Termios) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, input.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(state)))
	if errno != 0 {
		return errno
	}
	return nil
}
func isTerminal(input *os.File) bool { _, err := terminalState(input); return err == nil }
func (p *terminalPrompter) line(ctx context.Context, prompt string, secret bool) (result string, resultErr error) {
	if ctx.Err() != nil {
		return "", errSetupCancelled
	}
	original, err := terminalState(p.input)
	if err != nil {
		return "", errors.New("interactive setup requires a terminal; use podman run --rm -it")
	}
	if secret {
		hidden := original
		hidden.Lflag &^= syscall.ECHO | syscall.ECHONL
		if err = setTerminalState(p.input, &hidden); err != nil {
			return "", errors.New("cannot disable terminal echo")
		}
		defer func() {
			if err := setTerminalState(p.input, &original); err != nil {
				result = ""
				resultErr = errors.Join(resultErr, errors.New("cannot restore setup terminal settings"))
			}
			if _, err := fmt.Fprintln(p.output); err != nil {
				result = ""
				resultErr = errors.Join(resultErr, errors.New("cannot write setup terminal"))
			}
		}()
	}
	// The prompt is emitted only after echo is disabled for secret input.
	if _, err = fmt.Fprint(p.output, prompt); err != nil {
		return "", err
	}
	fd := int(p.input.Fd())
	var fds syscall.FdSet
	if fd < 0 || fd >= len(fds.Bits)*64 {
		return "", errors.New("terminal descriptor is outside supported range")
	}
	var value []byte
	for {
		if ctx.Err() != nil {
			return "", errSetupCancelled
		}
		fds = syscall.FdSet{}
		fds.Bits[fd/64] |= 1 << uint(fd%64)
		timeout := syscall.Timeval{Usec: 100000}
		n, err := syscall.Select(fd+1, &fds, nil, nil, &timeout)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return "", errors.New("cannot read setup terminal")
		}
		if n == 0 {
			continue
		}
		var b [1]byte
		n, err = syscall.Read(fd, b[:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return "", errors.New("cannot read setup terminal")
		}
		if n == 0 {
			return "", io.EOF
		}
		if b[0] == '\n' {
			return strings.TrimSuffix(string(value), "\r"), nil
		}
		if len(value) >= 4096 {
			return "", errors.New("setup input is too long")
		}
		value = append(value, b[0])
	}
}

type cappedOutput struct{ data []byte }

func (b *cappedOutput) Write(p []byte) (int, error) {
	if len(b.data)+len(p) > 256 {
		return 0, errors.New("password hash output is too long")
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

var bcryptHash = regexp.MustCompile(`^\$2[aby]\$14\$[./A-Za-z0-9]{53}$`)

func hashBrowserPassword(ctx context.Context, executable, password string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "hash-password", "--algorithm", "bcrypt", "--bcrypt-cost", "14")
	cmd.Env = []string{}
	cmd.Stdin = strings.NewReader(password + "\n")
	var output cappedOutput
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("password hashing cancelled or timed out")
		}
		return "", errors.New("cannot hash browser password with bundled AuthCrunch")
	}
	hash := strings.TrimSpace(string(output.data))
	if !bcryptHash.MatchString(hash) {
		return "", errors.New("bundled AuthCrunch returned an invalid password hash")
	}
	return "bcrypt:14:" + hash, nil
}
