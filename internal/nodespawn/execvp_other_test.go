//go:build !windows

package nodespawn

import (
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/nodeerrno"
)

// execvpOutcome is what Node's spawnSync reports: the error code of a spawn
// that failed, or the output of the program that ran.
type execvpOutcome struct {
	Code   string `json:"code"`
	Status int    `json:"status"`
	Stdout string `json:"stdout"`
}

func goErrorCode(err error) string {
	if spawnErr, ok := errors.AsType[*Error](err); ok {
		return spawnErr.Code
	}
	if errors.Is(err, exec.ErrNotFound) {
		return "ENOENT"
	}
	return nodeerrno.ErrorCode(err)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// A nil cmd.Env is PiG's environment, and libuv's execvp searches its PATH the
// same way: exec.Command's own lookup reports ENOENT for a name that only
// matches without execute permission.
func TestSetProgramSearchesPiGPathAsExecvpDoes(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("libuv searches the path with posix_spawn on macOS")
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "denied", "pig-denied-command"), "#!/bin/sh\n", 0o644)
	writeFile(t, filepath.Join(root, "plain", "pig-plain-command"), "printf ran", 0o755)
	t.Setenv("PATH", filepath.Join(root, "denied"))
	denied := exec.Command("pig-denied-command")
	SetProgram(denied)
	if _, err := denied.Output(); goErrorCode(err) != "EACCES" {
		t.Errorf("a file without execute permission: error = %v; Node emits EACCES", err)
	}
	t.Setenv("PATH", filepath.Join(root, "plain"))
	plain := exec.Command("pig-plain-command")
	SetProgram(plain)
	if output, err := plain.Output(); err != nil || string(output) != "ran" {
		t.Errorf("a script without #!: %q, %v; Node runs it with /bin/sh", output, err)
	}
}

// elfHeader is an ELF header of the running machine's class, cut to size bytes,
// after edit changes it. It has one program header of the kernel's size.
func elfHeader(typ uint16, size int, edit ...func([]byte)) []byte {
	header := make([]byte, 64)
	copy(header, "\x7fELF")
	header[4], header[5], header[6] = 2, 1, 1
	machines := map[string]uint16{"amd64": 62, "arm64": 183, "riscv64": 243, "ppc64le": 21, "s390x": 22, "loong64": 258}
	binary.NativeEndian.PutUint16(header[16:], typ)
	binary.NativeEndian.PutUint16(header[18:], machines[runtime.GOARCH])
	binary.NativeEndian.PutUint16(header[54:], 56)
	binary.NativeEndian.PutUint16(header[56:], 1)
	for _, f := range edit {
		f(header)
	}
	return header[:size]
}

// elfNativeMachines are the e_machine values of each GOARCH's native ELF
// handler.
var elfNativeMachines = map[string]uint16{"amd64": 62, "386": 3, "arm64": 183, "arm": 40, "riscv64": 243, "ppc64le": 21, "ppc64": 21, "s390x": 22, "loong64": 258, "mips64le": 8}

// elfWithInterpreter is an ELF executable in layout for machine with EI_CLASS
// class and phnum program headers, the first a PT_INTERP whose contents are
// interpreter, which follows the table.
func elfWithInterpreter(layout elfLayout, machine uint16, class byte, phnum int, interpreter string) []byte {
	headerSize := 52
	if layout.word == 8 {
		headerSize = 64
	}
	file := make([]byte, headerSize+phnum*layout.phdrSize)
	copy(file, "\x7fELF")
	file[4], file[5], file[6] = class, 1, 1
	order := binary.NativeEndian
	put := func(b []byte, v uint64) {
		if layout.word == 4 {
			order.PutUint32(b, uint32(v))
		} else {
			order.PutUint64(b, v)
		}
	}
	order.PutUint16(file[16:], elfTypeDyn)
	order.PutUint16(file[18:], machine)
	put(file[layout.phoff:], uint64(headerSize))
	order.PutUint16(file[layout.phentsize:], uint16(layout.phdrSize))
	order.PutUint16(file[layout.phnum:], uint16(phnum))
	phdr := file[headerSize:]
	order.PutUint32(phdr, elfProgramInterpreter)
	put(phdr[layout.pOffset:], uint64(len(file)))
	put(phdr[layout.pFilesz:], uint64(len(interpreter)))
	return append(file, interpreter...)
}

// execve fails with EACCES for a FIFO, and Node's spawnSync emits it; a program
// path must not be read before it starts, because opening a FIFO blocks until
// a writer arrives.
func TestSetProgramDoesNotBlockOnAFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(fifo, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(fifo)
	done := make(chan struct{})
	go func() {
		defer close(done)
		SetProgram(cmd)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		// Release the reader so the test's goroutine ends.
		if writer, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			_ = writer.Close()
		}
		<-done
		t.Fatal("SetProgram blocked on a FIFO")
	}
	if err := cmd.Run(); goErrorCode(err) != "EACCES" {
		t.Errorf("Run error = %v; Node emits EACCES", err)
	}
}
