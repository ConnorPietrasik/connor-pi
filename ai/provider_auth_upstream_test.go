package ai

import "slices"

func providerTestAuthContext(env map[string]string, files ...string) AuthContext {
	return AuthContext{Env: func(name string) (string, bool) { value, ok := env[name]; return value, ok }, FileExists: func(path string) bool { return slices.Contains(files, path) }}
}
