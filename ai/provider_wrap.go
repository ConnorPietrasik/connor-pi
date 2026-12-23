package ai

// WrapBuiltinProvider returns provider unchanged: this fork has no built-in
// per-provider stream wrappers.
func WrapBuiltinProvider(_ string, provider Provider) Provider { return provider }
