// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { indexPath } from "../../internal/web/static/js/back.js";

test("keeps the index's filters", () => {
	assert.equal(indexPath("?view=all&tag=Home&q=gifts&sort=name"), "/?view=all&tag=Home&q=gifts&sort=name");
	assert.equal(indexPath("?tag=Caf%C3%A9+list"), "/?tag=Caf%C3%A9+list");
});

test("drops everything else, and empty values", () => {
	assert.equal(indexPath("?next=https://evil.example&view=archived&sort="), "/?view=archived");
	assert.equal(indexPath(""), "/");
	assert.equal(indexPath(null), "/");
});

import { rememberIndex, indexURL } from "../../internal/web/static/js/back.js";

/** Runs fn with a fake sessionStorage and location.search. @param {any} storage @param {string} search @param {() => void} fn */
function withPage(storage, search, fn) {
	const g = /** @type {any} */ (globalThis);
	const had = { storage: g.sessionStorage, location: g.location };
	Object.defineProperty(g, "sessionStorage", { value: storage, configurable: true, writable: true });
	Object.defineProperty(g, "location", { value: { search }, configurable: true, writable: true });
	try {
		fn();
	} finally {
		Object.defineProperty(g, "sessionStorage", { value: had.storage, configurable: true, writable: true });
		Object.defineProperty(g, "location", { value: had.location, configurable: true, writable: true });
	}
}

test("the index saves its filters and a list page reads them back", () => {
	/** @type {Map<string, string>} */
	const m = new Map();
	const storage = { getItem: (/** @type {string} */ k) => m.get(k) ?? null, setItem: (/** @type {string} */ k, /** @type {string} */ v) => void m.set(k, v) };
	withPage(storage, "?view=all&tag=Home", () => rememberIndex());
	withPage(storage, "", () => assert.equal(indexURL(), "/?view=all&tag=Home"));
});

test("with nothing saved, or storage blocked, back goes to the plain index", () => {
	withPage({ getItem: () => null, setItem: () => {} }, "", () => assert.equal(indexURL(), "/"));
	const blocked = { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } };
	withPage(blocked, "?view=all", () => {
		assert.doesNotThrow(() => rememberIndex());
		assert.equal(indexURL(), "/");
	});
});
