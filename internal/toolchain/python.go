package toolchain

// pig additive (D19): PiG runs Python extensions, which Pi does not, and every launch and packed-cell key resolves the interpreter here.
//
// PythonExecutable returns the Python interpreter: python3 when lookPath finds it. When no candidate is found it
// returns the bare candidate name, so the launch reports the missing interpreter.
func PythonExecutable(lookPath func(string) (string, error)) string {
	if path, err := lookPath("python3"); err == nil {
		return path
	}
	return "python3"
}
