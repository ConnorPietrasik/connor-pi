// fatal-replace-native.mjs is the second member of the pair that fatal_exit_extension_processes_linux_test.go runs, next to
// fatal-replace.mjs: every Session start appends "native <reason> <pid>" to PIG_TEST_REPLACE_LOG, and the process takes a long
// time to end once its input closes, as an extension with a slow exit handler does. A pig that exits without ending its
// extension processes leaves it running for that time.
import { appendFileSync } from "node:fs";

export default function fatalReplaceNative(pi) {
  process.on("exit", () => {
    const end = Date.now() + 1500;
    while (Date.now() < end);
  });
  pi.on("session_start", (event) => {
    appendFileSync(process.env.PIG_TEST_REPLACE_LOG, `native ${event.reason} ${process.pid}\n`);
  });
}
