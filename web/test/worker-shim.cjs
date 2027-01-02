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

// The workers this one started. Node can crash terminating a worker
// whose own workers still run WebAssembly, so a shutdown ends them
// first, innermost first, and then says so.
const children = new Set();
async function shutdown() {
	await Promise.all([...children].map((child) => child.shutdown()));
	parentPort.postMessage({ type: "shim-shutdown" });
}
parentPort.on("message", (data) => {
	if (data && data.type === "shim-shutdown") shutdown();
	else if (globalThis.onmessage) globalThis.onmessage({ data });
});
globalThis.fetch = async (url) => new Response(readFileSync(path.join(dist, url)), { headers: { "content-type": "application/wasm" } });
globalThis.Worker = class {
	constructor(file) {
		this.w = new NodeWorker(__filename, { workerData: { dist, script: file } });
		children.add(this);
		this.w.on("message", (data) => {
			if (data && data.type === "shim-shutdown") this.shutDown?.();
			else if (this.onmessage) this.onmessage({ data });
		});
		this.w.on("error", (e) => (this.onerror ? this.onerror({ message: e.message }) : console.error(e)));
	}
	postMessage(msg, transfer) {
		this.w.postMessage(msg, transfer);
	}
	terminate() {
		children.delete(this);
		return this.w.terminate();
	}
	// shutdown ends this worker's workers, then this worker.
	async shutdown() {
		await new Promise((resolve) => {
			this.shutDown = resolve;
			this.w.postMessage({ type: "shim-shutdown" });
			setTimeout(resolve, 2000);
		});
		await this.terminate();
	}
};
importScripts(script);
