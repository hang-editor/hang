// Page plays web/index.html for the tests: it starts hang-worker.js,
// draws hang's screen in a headless xterm.js and answers the worker's
// messages as the page does, recording them.
import { Worker } from "node:worker_threads";
import { createRequire } from "node:module";
import path from "node:path";

const { Terminal } = createRequire(import.meta.url)("@xterm/headless");

// The built page, from web/build.sh: HANG_WEB_DIST, else web/dist.
export const dist = path.resolve(process.env.HANG_WEB_DIST || new URL("../dist", import.meta.url).pathname);

const keys = { esc: "\x1b", enter: "\r", tab: "\t", space: " ", backspace: "\x7f" };
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

export class Page {
	// open starts hang; start adds to the start message, as the page
	// sends it (files, config, openConfig, configText).
	static async open(start = {}) {
		const page = new Page(start);
		await page.until("hang is ready", () => page.ready, 60000);
		return page;
	}

	constructor(start) {
		this.cols = 100;
		this.rows = 30;
		this.term = new Terminal({ cols: this.cols, rows: this.rows, allowProposedApi: true });
		this.messages = [];
		this.errors = []; // errors the worker threw, which fail what waits
		this.clipboard = null; // what the browser's clipboard holds, or null if the page may not read it
		this.ready = false;
		this.worker = new Worker(new URL("./worker-shim.cjs", import.meta.url), { workerData: { dist, script: "hang-worker.js" } });
		const encoder = new TextEncoder();
		this.send = (s) => this.worker.postMessage({ type: "input", data: encoder.encode(s) });
		this.term.onData((d) => this.send(d)); // the terminal's answers to hang's queries
		this.worker.on("message", (msg) => {
			this.messages.push(msg);
			switch (msg.type) {
			case "output": this.term.write(msg.data); break;
			case "ready": this.ready = true; break;
			case "paste-request": this.worker.postMessage({ type: "paste", id: msg.id, text: this.clipboard }); break;
			}
		});
		// Unheard, a worker's error would end the whole test process.
		this.worker.on("error", (e) => this.errors.push(e));
		this.worker.postMessage({ type: "start", columns: this.cols, rows: this.rows, files: null, config: null, ...start });
	}

	// type types text a character at a time.
	async type(text) {
		for (const ch of text) {
			this.send(ch);
			await sleep(10);
		}
	}

	// press presses keys given as hang writes them, "space p" or "esc".
	async press(sequence) {
		for (const key of sequence.split(" ")) {
			this.send(keys[key] ?? key);
			// An escape followed at once by a key would read as alt+key.
			await sleep(key === "esc" ? 150 : 20);
		}
	}

	// command runs a : command line.
	async command(line) {
		await this.press(":");
		await this.type(line);
		await this.press("enter");
	}

	lines() {
		const buf = this.term.buffer.active;
		const out = [];
		for (let i = 0; i < this.rows; i++) out.push((buf.getLine(buf.viewportY + i)?.translateToString(true) ?? "").trimEnd());
		return out;
	}

	screen() {
		return this.lines().join("\n");
	}

	// until waits for cond, failing with the screen after ms.
	async until(what, cond, ms = 20000) {
		const end = Date.now() + ms;
		while (Date.now() < end) {
			if (this.errors.length) throw new Error(`the worker failed while waiting for ${what}: ${this.errors[0].stack || this.errors[0]}`);
			if (await cond()) return;
			await sleep(50);
		}
		throw new Error(`timed out waiting for ${what}; the screen:\n${this.screen()}`);
	}

	// untilScreen waits for the screen to show text.
	untilScreen(text, ms) {
		return this.until(JSON.stringify(text), () => this.screen().includes(text), ms);
	}

	// last is the latest message of type, or undefined.
	last(type) {
		return this.messages.findLast((m) => m.type === type);
	}

	async close() {
		// The worker's own workers first (worker-shim.cjs).
		await new Promise((resolve) => {
			this.worker.on("message", (msg) => msg.type === "shim-shutdown" && resolve());
			this.worker.postMessage({ type: "shim-shutdown" });
			setTimeout(resolve, 3000);
		});
		await this.worker.terminate();
		if (this.errors.length) throw new Error(`the worker failed: ${this.errors[0].stack || this.errors[0]}`);
	}
}

// fileText is a saved file's text from a save message.
export function fileText(files, path) {
	const f = files.files.find((f) => f.path === path);
	return f && new TextDecoder().decode(f.data);
}
