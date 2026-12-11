// SPDX-License-Identifier: MIT

package nodepath

import (
	"math/rand"
	"strings"
)

func randomPathRows(count int) []pathRow {
	random := rand.New(rand.NewSource(9))
	pieces := []string{
		"", ".", "..", "/", "\\", "//", "\\\\", "a", "b", "a/b", "a\\b", "C:", "C:\\", "C:/", "C:a", "c:\\x", "D:..", "//server/share", "\\\\server\\share",
		"\\\\?\\C:\\x", "\\\\.\\pipe\\x", "\\\\?\\UNC\\s\\h", "a:b", ":", "...", "é", " ", "a.txt", ".bashrc", "a.", "..a", "x.tar.gz", "\\\\?\\", "\\\\.\\", "//?/c:/",
		"C:\\a\\..", "\x00", "CON\u00e9", "CON\U0001F600", "CON:", "com1:", "NUL:x", "LPT\u00b9:", "\u00b2", "\\\\?\\COM1:", "\\\\.\\con:", "CON", "CONx", "COM\u00b9:a",
		"prn", "AUX:", "\\\\?\\a\\b", "\\\\.\\NUL:x",
	}
	build := func() string {
		var b strings.Builder
		for range random.Intn(4) + 1 {
			b.WriteString(pieces[random.Intn(len(pieces))])
		}
		text := []rune(b.String())
		if random.Intn(4) == 0 && len(text) > 0 {
			at := random.Intn(len(text))
			return string(text[:at]) + string("/\\:. aZ"[random.Intn(7)]) + string(text[at:])
		}
		return string(text)
	}
	rows := make([]pathRow, count)
	for i := range rows {
		rows[i] = pathRow{build(), build(), build()}
	}
	return rows
}

type pathRow struct{ A, B, C string }
