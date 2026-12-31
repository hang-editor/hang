// project.js: the Zirric project the in-browser hang starts with, until
// the page has a saved one.
(function (global) {
	"use strict";

	const files = {
		"Cavefile": `// The project's manifest: its name, and what it depends on.
mod playground

import cave

@cave.Package()
data Playground {}
`,
		"main.zirr": `mod playground

import fmt
import os
import greeting

// Welcome to hang, running in your browser, with Zirric's language
// server beside it: hover a name with space k, go to its definition
// with g d, and see errors as you type.
//
// space f opens another file of the project, and :w writes this one.
// Your changes stay in this browser.

const names = ["browser", "hang", "Zirric"]

for name <- names {
	fmt.fprintln(os.stdout(), greeting.hello(name))
}
`,
		"greeting/greeting.zirr": `mod playground.greeting

// A greeting for name.
fn hello(name: String) -> String {
	return "Hello, " + name + "!"
}
`,
		"_t/greeting_t.zirr": `mod playground._t.greeting_t

import tests
import tests.assert
import greeting

@tests.Test()
fn testHello() -> Result {
	return assert.equal("Hello, you!", greeting.hello("you"))
}
`,
	};

	const encoder = new TextEncoder();
	global.HangProject = {
		// The file hang opens first.
		open: "main.zirr",
		// The project's files under root, as memfs.js loads them.
		files(root) {
			const dirs = new Set();
			const list = [];
			for (const [path, text] of Object.entries(files)) {
				const full = root + "/" + path;
				dirs.add(full.slice(0, full.lastIndexOf("/")));
				list.push({ path: full, mode: 0o100644, data: encoder.encode(text) });
			}
			return { dirs: [...dirs], files: list };
		},
	};
})(globalThis);
