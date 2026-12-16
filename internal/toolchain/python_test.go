package toolchain

import (
	"errors"
	"testing"
)

func lookPathTable(found map[string]string) func(string) (string, error) {
	return func(name string) (string, error) {
		if path, ok := found[name]; ok {
			return path, nil
		}
		return "", errors.New("not found")
	}
}

func TestPythonExecutable(t *testing.T) {
	const path = "/usr/bin/python3"
	if got := PythonExecutable(lookPathTable(map[string]string{"python3": path})); got != path {
		t.Fatalf("PythonExecutable = %q, want %q", got, path)
	}
	if got := PythonExecutable(lookPathTable(map[string]string{})); got != "python3" {
		t.Fatalf("PythonExecutable without python3 = %q, want the bare python3", got)
	}
}
