package codingagent

import ()

// funcComponent is a tui.Component drawn by a function.
type funcComponent struct{ render func(width int) []string }

func (c funcComponent) Render(width int) []string { return c.render(width) }
func (c funcComponent) Invalidate()               {}

func optionalErrorText(s *string) string {
	if s == nil {
		return "<none>"
	}
	return *s
}

// codemodeSurrogateCutProbes are calls whose arguments the collapsed card cuts at 77 UTF-16 units, at every parity of the cut
// against the emoji (a pair split, a pair kept), at widths that fit and exactly fill the padded row.
