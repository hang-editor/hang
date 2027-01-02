// In the browser (js/wasm) no program runs as a process of its own.

package app

import "io/fs"

// linkCount is how many names the file has; on Windows hang does not
// look, and saves as for one.
func linkCount(fs.FileInfo) int { return 1 }
