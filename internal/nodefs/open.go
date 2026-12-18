package nodefs

import "os"

// OpenFile is fs.open(path, flags, mode): os.OpenFile.
func OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}

// ReadFile is fs.readFile(path): os.ReadFile.
func ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name)
}
