package codingagent

import ()

// processEssentialEnv names the variables the OS needs to resolve temp and system directories. Windows falls back to C:\\WINDOWS for t.TempDir
// when TEMP, TMP, USERPROFILE and SystemRoot are empty, and the write is then denied. Names are compared upper-cased (Windows names are case-insensitive).
var processEssentialEnv = map[string]bool{
	"PATH": true, "HOME": true, "TMPDIR": true, "TEMP": true, "TMP": true, "USERPROFILE": true, "SYSTEMROOT": true, "WINDIR": true,
}
