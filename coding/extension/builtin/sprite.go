package builtin

import "github.com/Pi-in-Go/PiG/coding/piglogin"

// spriteEntries is the /sprite registry row. It is not a strip ID: the sprite
// command is core, so it always registers.
func spriteEntries() []Extension {
	return []Extension{{Name: piglogin.Name, Replaceable: true, Factory: piglogin.Extension}}
}
