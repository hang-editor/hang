// hang in the browser, as the page runs it: hang in a worker, Zirric's
// language server, debugger and programs in workers of their own.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Page, fileText } from "./page.mjs";

// withPage runs f with a started page, and closes it after.
async function withPage(start, f) {
	const page = await Page.open(start);
	try {
		await f(page);
	} finally {
		await page.close();
	}
}

const statusLine = (page) => page.lines().find((l) => /^ ?(NOR|INS|SEL) /.test(l.trimStart())) ?? "";

test("starts with the sample project", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		assert.match(statusLine(page), /main\.zirr/);
	}));

test("Zirric's language server answers from its worker", () =>
	withPage({}, async (page) => {
		// Its inlay hints name fprintln's parameters.
		await page.untilScreen("writer:", 30000);
		await page.press("1 7 G f h");
		await page.press("g d");
		await page.until("the jump to greeting.hello", () => statusLine(page).includes("greeting/greeting.zirr"), 30000);
	}));

test(":w saves the project for the page to keep", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		await page.press("g g O");
		await page.type("// edited");
		await page.press("esc");
		await page.command("w");
		await page.until("a save with the edit", () => {
			const saved = page.last("save");
			return saved && fileText(saved.files, "/project/main.zirr")?.startsWith("// edited\n");
		});
	}));

test("a project the page kept is the one that opens", () =>
	withPage({ files: { dirs: ["/project"], files: [{ path: "/project/main.zirr", mode: 0o644, data: new TextEncoder().encode("// kept\n") }] } }, async (page) => {
		await page.untilScreen("// kept");
	}));

test(":run runs a Zirric program", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		await page.command("run zirric run main.zirr");
		await page.untilScreen("Hello, Zirric!", 30000);
		await page.untilScreen("[done in");
	}));

test("the debugger stops at a breakpoint", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		await page.press("1 7 G space G b");
		await page.command("debug-start");
		await page.untilScreen("stopped (breakpoint)", 30000);
		await page.untilScreen('name = "browser"');
	}));

test("space y copies to the browser's clipboard", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		await page.press("x space y");
		await page.until("a copy", () => page.last("copy")?.text === "mod playground\n");
	}));

test("space p pastes from the browser's clipboard, else what hang copied", () =>
	withPage({}, async (page) => {
		await page.untilScreen("mod playground");
		page.clipboard = "from the browser ";
		await page.press("g g space P");
		await page.untilScreen("from the browser mod playground");
		// A browser that does not let the page read it: what hang copied.
		page.clipboard = null;
		await page.press("u w space y g g space P");
		await page.untilScreen("mod mod playground");
	}));

test("the config opens, Zirric's tools find its API, and the page keeps it", () =>
	withPage({ openConfig: true }, async (page) => {
		await page.untilScreen("fn configure(config: hang.Config)");
		assert.match(statusLine(page), /config\.zirr/);
		// The language server reads hang's API: its hover over apply.
		await page.press("/ a p p l y enter space k");
		await page.untilScreen("Config", 30000);
		await page.press("esc");
		await page.command("config-reload");
		await page.command("w");
		await page.until("the config saved", () => fileText(page.last("save-config")?.files ?? { files: [] }, "/home/you/.config/hang/config.zirr")?.includes("fn configure"));
		assert.doesNotMatch(page.screen(), /config:.*error/);
	}));

test("a config the page gives is the one that opens", () =>
	withPage({ openConfig: true, configText: "mod user.config\n\nimport hang\n\n// given\nfn configure(config: hang.Config) -> hang.Config {\n\treturn config\n}\n" }, async (page) => {
		await page.untilScreen("// given");
	}));
