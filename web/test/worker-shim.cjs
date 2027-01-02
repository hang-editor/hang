// Runs a browser worker script in a Node worker thread, as a browser
// would: importScripts, postMessage and onmessage, nested workers, and
// fetch, which reads from the built folder.
const { parentPort, workerData, Worker: NodeWorker } = require("node:worker_threads");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const { dist, script } = workerData;
globalThis.importScripts = (...files) => {
	for (const f of files) vm.runInThisContext(readFileSync(path.join(dist, f), "utf8"), { filename: f });
};
globalThis.postMessage = (msg, transfer) => parentPort.postMessage(msg, transfer);
parentPort.on("message", (data) => globalThis.onmessage && globalThis.onmessage({ data }));
globalThis.fetch = async (url) => new Response(readFileSync(path.join(dist, url)), { headers: { "content-type": "application/wasm" } });
globalThis.Worker = class {
	constructor(file) {
		this.w = new NodeWorker(__filename, { workerData: { dist, script: file } });
		this.w.on("message", (data) => this.onmessage && this.onmessage({ data }));
		this.w.on("error", (e) => (this.onerror ? this.onerror({ message: e.message }) : console.error(e)));
	}
	postMessage(msg, transfer) {
		this.w.postMessage(msg, transfer);
	}
	terminate() {
		this.w.terminate();
	}
};
importScripts(script);
