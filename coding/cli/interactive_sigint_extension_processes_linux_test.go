//go:build linux

package cli

import ()

// quitShutdownHolds is a Node extension that holds a timer from the moment it is loaded and whose session_shutdown handler writes the file @STARTED@ and never settles.
const quitShutdownHolds = `import { writeFileSync } from "node:fs";
export default function (pi) {
  setInterval(() => {}, 1 << 30);
  pi.on("session_shutdown", () => { writeFileSync("@STARTED@", "started"); return new Promise(() => {}); });
}
`
