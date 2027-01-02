// hang-worker.js runs hang (hang.wasm) in a web worker. It keeps the
// project's files in memory (memfs.js) and runs the zirric programs hang
// starts, the language server and the debugger, each in a worker of its
// own (zirric-worker.js), whose files it keeps in step.
//
// The page sends { type: "start", columns, rows, files, config, open,
// openConfig, configText }, files and config being what the worker last
// saved of the project and the config, or null; then
// { type: "input", data } and { type: "resize", columns, rows }. The
// worker sends { type: "output", data }, { type: "ready" },
// { type: "exited", code }, { type: "save", files } when the project
// changed, { type: "save-config", files } when the config did,
// { type: "copy", text }, { type: "open", url } and
// { type: "paste-request", id }, which the page answers with
// { type: "paste", id, text }: the clipboard's text, or null when the
// browser does not let it read the clipboard.
importScripts("memfs.js", "project.js");

const PROJECT = "/project";
const CONFIG = "/home/you/.config/hang";
const decoder = new TextDecoder();
const children = new Set();
// The folders the page keeps, and the message that saves each.
const kept = { [PROJECT]: "save", [CONFIG]: "save-config" };
const saveTimers = {};

const { fs, process } = MemFS.create({
	stdout: (b) => console.log(decoder.decode(b)),
	stderr: (b) => console.warn(decoder.decode(b)),
	onChange: (change) => {
		for (const child of children) child.postMessage({ type: "fs", change });
		for (const root of Object.keys(kept)) {
			if (change.path.startsWith(root + "/") || (change.to || "").startsWith(root + "/")) {
				clearTimeout(saveTimers[root]);
				saveTimers[root] = setTimeout(() => save(root), 500);
			}
		}
	},
});
globalThis.fs = fs;
globalThis.process = process;
importScripts("wasm_exec.js");

function save(root) {
	const { dirs, files } = fs.snapshot(root);
	postMessage({ type: kept[root], files: { dirs, files } });
}

// Called by hang (internal/proc): the programs this page can run.
const basename = (path) => path.slice(path.lastIndexOf("/") + 1);
globalThis.hangCanRun = (name) => basename(name) === "zirric";

let zirricModule;
globalThis.hangSpawn = (argv, dir, env, handlers) => {
	const name = basename(argv[0]);
	if (name !== "zirric") throw new Error(`${name} is not available in the browser`);
	zirricModule = zirricModule || WebAssembly.compileStreaming(fetch("zirric.wasm"));
	const worker = new Worker("zirric-worker.js");
	children.add(worker);
	let exited = false;
	const exit = (code) => {
		if (exited) return;
		exited = true;
		children.delete(worker);
		worker.terminate();
		handlers.exit(code);
	};
	worker.onmessage = (event) => {
		const msg = event.data;
		switch (msg.type) {
		case "stdout": handlers.stdout(msg.data); break;
		case "stderr": handlers.stderr(msg.data); break;
		case "exit": exit(msg.code); break;
		case "fs":
			// A change the program made, as zirric fmt does: hang's files
			// follow, and so do the other programs'.
			fs.apply(msg.change);
			for (const child of children) if (child !== worker) child.postMessage({ type: "fs", change: msg.change });
			break;
		}
	};
	worker.onerror = (event) => {
		handlers.stderr(new TextEncoder().encode(`${name}: ${event.message}\n`));
		exit(1);
	};
	const environment = {};
	for (const entry of env) {
		const i = entry.indexOf("=");
		if (i > 0) environment[entry.slice(0, i)] = entry.slice(i + 1);
	}
	const files = fs.snapshot("/");
	zirricModule.then(
		(module) => worker.postMessage({ type: "start", module, argv: ["zirric", ...argv.slice(1)], env: environment, cwd: dir || process.cwd(), files }),
		(err) => {
			handlers.stderr(new TextEncoder().encode(`loading zirric.wasm: ${err}\n`));
			exit(1);
		},
	);
	return {
		write: (data) => worker.postMessage({ type: "stdin", data }),
		closeStdin: () => worker.postMessage({ type: "stdin-end" }),
		kill: () => exit(-1),
	};
};

// Called by hang (cmd/hang-wasm).
globalThis.hangOutput = (data) => postMessage({ type: "output", data }, [data.buffer]);
globalThis.hangReady = () => postMessage({ type: "ready" });
globalThis.hangExited = (code) => postMessage({ type: "exited", code });
globalThis.hangCopy = (text) => postMessage({ type: "copy", text });
globalThis.hangOpenURL = (url) => postMessage({ type: "open", url });
const pastes = new Map();
let pasteId = 0;
globalThis.hangPaste = () => new Promise((resolve) => {
	const id = ++pasteId;
	pastes.set(id, resolve);
	postMessage({ type: "paste-request", id });
});

onmessage = async (event) => {
	const msg = event.data;
	switch (msg.type) {
	case "input":
		if (globalThis.hang) globalThis.hang.input(msg.data);
		break;
	case "resize":
		if (globalThis.hang) globalThis.hang.resize(msg.columns, msg.rows);
		break;
	case "paste": {
		const resolve = pastes.get(msg.id);
		pastes.delete(msg.id);
		if (resolve) resolve(typeof msg.text === "string" ? msg.text : null);
		break;
	}
	case "start":
		start(msg);
		break;
	}
};

const saved = (snapshot) => snapshot && snapshot.files && snapshot.files.length;

async function start({ columns, rows, files, config, open, openConfig, configText }) {
	fs.load({ dirs: ["/home/you", "/tmp", PROJECT] });
	fs.load(saved(files) ? files : HangProject.files(PROJECT));
	if (saved(config)) fs.load(config);
	process.chdir(PROJECT);
	const go = new Go();
	go.argv = ["hang"];
	go.env = {
		HOME: "/home/you",
		PATH: "/usr/local/bin:/usr/bin",
		TMPDIR: "/tmp",
		HANG_PROJECT: PROJECT,
		HANG_OPEN: open === undefined ? HangProject.open : open,
		HANG_OPEN_CONFIG: openConfig ? "1" : "",
		HANG_CONFIG_TEXT: configText || "",
		HANG_COLUMNS: String(columns),
		HANG_ROWS: String(rows),
	};
	go.exit = (code) => postMessage({ type: "exited", code });
	try {
		const { instance } = await WebAssembly.instantiateStreaming(fetch("hang.wasm"), go.importObject);
		await go.run(instance);
	} catch (err) {
		const text = `hang could not start: ${err && err.message || err}\r\n`;
		postMessage({ type: "output", data: new TextEncoder().encode(text) });
	}
}
