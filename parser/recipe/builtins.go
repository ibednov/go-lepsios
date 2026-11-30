package recipe

// Builtin returns no hard-coded shop recipes. Concrete hosts/selectors live in
// caller config (DB / MCP), not in this library.
func Builtin() []Config {
	return nil
}
