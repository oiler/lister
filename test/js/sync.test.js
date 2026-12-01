// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { ListSync } from "../../internal/web/static/js/sync.js";

const L = "00000000-0000-4000-8000-000000000001";
const A = "00000000-0000-4000-8000-00000000000a";
const B = "00000000-0000-4000-8000-00000000000b";

/** A fake server and clock that the test drives by hand. */
function harness() {
	/** @type {{op: any, resolve: (r: any) => void}[]} */
	const inflight = [];
	/** @type {any[]} */
	const sent = [];
	/** @type {Map<number, () => void>} */
	const timers = new Map();
	let next = 1;
	/** @type {string[]} */
	const statuses = [];
	const sync = new ListSync({
		listId: L,
		send: (op) => {
			sent.push(structuredClone({ method: op.method, path: op.path, body: op.body }));
			return new Promise((resolve) => inflight.push({ op, resolve }));
		},
		onStatus: (s) => statuses.push(s),
		setTimer: (fn) => {
			timers.set(next, fn);
			return next++;
		},
		clearTimer: (t) => timers.delete(t),
	});
	return {
		sync,
		sent,
		statuses,
		/** Answers the oldest request. */
		async reply(/** @type {any} */ res) {
			const r = inflight.shift();
			assert.ok(r, "no request in flight");
			r.resolve(res);
			await new Promise((ok) => setImmediate(ok));
		},
		/** Fires every pending timer. */
		async tick() {
			const fns = [...timers.values()];
			timers.clear();
			fns.forEach((fn) => fn());
			await new Promise((ok) => setImmediate(ok));
		},
		inflightCount: () => inflight.length,
	};
}

const ok = (version) => ({ ok: true, status: 200, data: { version } });

test("typing waits for a pause and sends one request with the last text", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "", checked: false, position: 1 }] });
	h.sync.setText(A, "m");
	h.sync.setText(A, "mi");
	h.sync.setText(A, "milk");
	assert.equal(h.sent.length, 0);
	await h.tick();
	assert.deepEqual(h.sent, [{ method: "PUT", path: `/api/lists/${L}/items/${A}`, body: { text: "milk" } }]);
});

test("a new list is created before its first item", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.addItem(A, "milk");
	assert.deepEqual(h.sent[0], { method: "PUT", path: `/api/lists/${L}`, body: { name: "", create: true } });
	assert.equal(h.inflightCount(), 1, "one request at a time");
	await h.reply(ok(1));
	assert.deepEqual(h.sent[1], { method: "PUT", path: `/api/lists/${L}/items/${A}`, body: { text: "milk", create: true, restore: true } });
});

test("checking an item sends its unsent text first", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "", checked: false, position: 1 }] });
	h.sync.setText(A, "eggs");
	h.sync.setChecked(A, true);
	// The text goes first; the check follows once it lands.
	assert.deepEqual(h.sent, [{ method: "PUT", path: `/api/lists/${L}/items/${A}`, body: { text: "eggs" } }]);
	await h.reply(ok(2));
	assert.deepEqual(h.sent[1].body, { checked: true });
});

test("a failed send retries and reports offline until it lands", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply({ ok: false, status: 0 });
	assert.equal(h.sync.status, "offline");
	await h.tick(); // backoff timer
	assert.equal(h.sent.length, 2, "retried");
	await h.reply(ok(2));
	assert.equal(h.sync.status, "saved");
	assert.equal(h.sync.written, 2);
});

test("a rejected change is dropped and reported as an error", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply({ ok: false, status: 400 });
	assert.equal(h.sync.queue.length, 0);
	assert.equal(h.sync.status, "error");
});

test("a poll keeps fields with unsent changes and takes the rest", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "milk", checked: false, position: 1 }] });
	h.sync.setText(A, "oat milk"); // still waiting for a pause
	h.sync.merge({ id: L, name: "Groceries", version: 2, items: [{ id: A, text: "milk", checked: true, position: 1 }] });
	const a = h.sync.items.get(A);
	assert.equal(a?.text, "oat milk");
	assert.equal(a?.checked, true);
	assert.equal(h.sync.name, "Groceries");
});

test("a poll older than a confirmed write is ignored", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply(ok(2));
	h.sync.merge({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	assert.equal(h.sync.items.get(A)?.checked, true);
});

test("an item deleted here isn't brought back by a poll", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.deleteItem(A);
	h.sync.merge({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	assert.equal(h.sync.items.has(A), false);
});

test("an item deleted on another device disappears after a poll", async () => {
	const h = harness();
	h.sync.load({
		id: L, name: "", version: 1, items: [
			{ id: A, text: "a", checked: false, position: 1 },
			{ id: B, text: "b", checked: false, position: 2 },
		],
	});
	h.sync.merge({ id: L, name: "", version: 2, items: [{ id: B, text: "b", checked: false, position: 2 }] });
	assert.deepEqual([...h.sync.items.keys()], [B]);
});

test("an item added here survives a poll that doesn't have it yet", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [] });
	h.sync.addItem(A, "new");
	h.sync.merge({ id: L, name: "", version: 1, items: [] });
	assert.equal(h.sync.items.get(A)?.text, "new");
});

test("deleting an unsaved new list sends nothing", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.setName("Trip");
	h.sync.deleteList();
	await h.tick();
	assert.equal(h.sent.length, 0);
});

test("polls ask for the last merged version, not this device's last write", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 5, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply(ok(7)); // another device wrote version 6 meanwhile
	assert.equal(h.sync.seen, 5);
	h.sync.merge({ id: L, name: "From the phone", version: 7, items: [{ id: A, text: "a", checked: true, position: 1 }] });
	assert.equal(h.sync.name, "From the phone");
	assert.equal(h.sync.seen, 7);
});

test("creates are marked as creates, and edits aren't", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.addItem(A, "milk");
	assert.deepEqual(h.sent[0].body, { name: "", create: true });
	await h.reply(ok(1));
	assert.deepEqual(h.sent[1].body, { text: "milk", create: true, restore: true });
	await h.reply(ok(2));
	h.sync.setChecked(A, true);
	assert.deepEqual(h.sent[2].body, { checked: true });
});

test("a DELETE that already landed counts as saved", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.deleteItem(A);
	await h.reply({ ok: false, status: 404 });
	assert.equal(h.sync.status, "saved");
});

test("an edit to something deleted elsewhere is dropped quietly", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply({ ok: false, status: 404 });
	assert.equal(h.sync.status, "saved");
	assert.equal(h.sync.queue.length, 0);
});

test("deleting a list resolves once the DELETE lands", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [] });
	let done = false;
	h.sync.deleteList().then(() => (done = true));
	await new Promise((ok) => setImmediate(ok));
	assert.equal(done, false);
	assert.equal(h.sent.at(-1).method, "DELETE");
	await h.reply({ ok: true, status: 204 });
	assert.equal(done, true);
});

test("deleting a list still finishes after an earlier error", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: false, position: 1 }] });
	h.sync.setChecked(A, true);
	await h.reply({ ok: false, status: 400 });
	let done = false;
	h.sync.deleteList().then(() => (done = true));
	await h.reply({ ok: true, status: 204 });
	assert.equal(done, true);
});

test("deleting a new list whose create failed offline still deletes it", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.addItem(A, "milk");
	await h.reply({ ok: false, status: 0 }); // the create may have reached the server
	h.sync.deleteList();
	await h.tick();
	assert.equal(h.sent.at(-1).method, "DELETE");
	assert.equal(h.sent.at(-1).path, `/api/lists/${L}`);
});

test("changes made while offline wait for the one retry timer", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [
		{ id: A, text: "a", checked: false, position: 1 },
		{ id: B, text: "b", checked: false, position: 2 },
	] });
	h.sync.setChecked(A, true);
	await h.reply({ ok: false, status: 0 });
	h.sync.setChecked(B, true);
	h.sync.deleteItem(A);
	assert.equal(h.sent.length, 1, "no sends during backoff");
	await h.tick();
	assert.equal(h.sent.length, 2, "one retry");
	assert.equal(h.inflightCount(), 1);
});

test("whenIdle waits until queued edits land", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "", checked: false, position: 1 }] });
	h.sync.setText(A, "milk");
	h.sync.setChecked(A, true);
	let idle = false;
	h.sync.whenIdle().then(() => (idle = true));
	await h.reply(ok(2));
	assert.equal(idle, false);
	await h.reply(ok(3));
	assert.equal(idle, true);
});

test("isPending reports a field with an unsent change", () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "", checked: false, position: 1 }] });
	assert.equal(h.sync.isPending(A, "text"), false);
	h.sync.setText(A, "m");
	assert.equal(h.sync.isPending(A, "text"), true);
});

test("closing the tab drops an item that was added and deleted but never sent", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: B, text: "b", checked: false, position: 1 }] });
	h.sync.setChecked(B, true); // in flight
	h.sync.addItem(A, "x");
	h.sync.deleteItem(A);
	h.sync.sendAllNow();
	assert.deepEqual(h.sent.map((s) => s.path), [`/api/lists/${L}/items/${B}`]);
});

test("closing the tab before the list is confirmed sends no item creates", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.addItem(A, "x"); // the list create is in flight
	h.sync.sendAllNow();
	assert.equal(h.sent.length, 1);
	assert.equal(h.sent[0].path, `/api/lists/${L}`);
});

test("closing the tab sends one merged request per item", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [
		{ id: A, text: "a", checked: false, position: 1 },
		{ id: B, text: "b", checked: false, position: 2 },
	] });
	h.sync.setChecked(B, true); // in flight
	h.sync.setChecked(A, true);
	h.sync.setText(A, "aa");
	h.sync.sendAllNow();
	assert.deepEqual(h.sent.slice(1), [{ method: "PUT", path: `/api/lists/${L}/items/${A}`, body: { checked: true, text: "aa" } }]);
});

test("a create that gets 404 reports that the list is gone", async () => {
	const h = harness();
	let gone = false;
	h.sync.onGone = () => (gone = true);
	h.sync.load(null);
	h.sync.addItem(A, "x");
	await h.reply({ ok: false, status: 404 }); // the list exists but isn't the caller's
	assert.equal(gone, true);
	assert.notEqual(h.sync.status, "error");
});

test("the server's copy sets the caller's role and the owner", () => {
	const h = harness();
	assert.equal(h.sync.role, "owner");
	h.sync.load({ id: L, name: "", version: 1, items: [], role: "shared", owner: "ana@example.com" });
	assert.equal(h.sync.role, "shared");
	assert.equal(h.sync.owner, "ana@example.com");
});

test("after the list turns out to be gone, nothing else is sent", async () => {
	const h = harness();
	h.sync.load(null);
	h.sync.addItem(A, "milk");
	h.sync.setText(A, "milk2"); // waiting for a pause
	await h.reply({ ok: false, status: 404 });
	await h.tick();
	h.sync.setChecked(A, true);
	assert.equal(h.sent.length, 1);
	assert.equal(h.sync.gone, true);
});

test("with checkedLast, checked items sort below the others", () => {
	const h = harness();
	const items = [
		{ id: A, text: "a", checked: true, position: 1 },
		{ id: B, text: "b", checked: false, position: 2 },
	];
	h.sync.load({ id: L, name: "", version: 1, items, options: { hideSharedChecks: false, hideOwnerChecks: false, checkedLast: false } });
	assert.deepEqual(h.sync.list().map((i) => i.id), [A, B]);
	h.sync.merge({ id: L, name: "", version: 2, items, options: { hideSharedChecks: false, hideOwnerChecks: false, checkedLast: true } });
	assert.deepEqual(h.sync.list().map((i) => i.id), [B, A]);
	assert.equal(h.sync.options.checkedLast, true);
});

test("a list forgotten by the server is saved again as new on the next edit", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 3, items: [] });
	h.sync.markUnsaved();
	assert.equal(h.sync.seen, 0);
	h.sync.addItem(A, "milk");
	assert.deepEqual(h.sent[0], { method: "PUT", path: `/api/lists/${L}`, body: { name: "", create: true } });
});

test("a shared person's new item doesn't ask to restore a missing list", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [], role: "shared", owner: "ana@example.com", options: { hideSharedChecks: false, hideOwnerChecks: false, checkedLast: false, collab: true } });
	h.sync.addItem(A, "milk");
	assert.deepEqual(h.sent[0].body, { text: "milk", create: true });
});

test("a text edit to an item removed elsewhere is reported, not dropped quietly", async () => {
	const h = harness();
	h.sync.load({ id: L, name: "", version: 1, items: [{ id: A, text: "bread", checked: false, position: 1 }] });
	h.sync.setText(A, "bread, whole wheat");
	await h.tick();
	await h.reply({ ok: false, status: 404 });
	assert.equal(h.sync.status, "error");
});

const C = "00000000-0000-4000-8000-00000000000c";

/** A loaded list: A checked, B not, C checked. */
function threeItems() {
	const h = harness();
	h.sync.load({
		id: L,
		name: "",
		version: 1,
		items: [
			{ id: A, text: "a", checked: true, position: 1 },
			{ id: B, text: "b", checked: false, position: 2 },
			{ id: C, text: "c", checked: true, position: 3 },
		],
	});
	return h;
}

test("deleting checked items sends their IDs in one request", async () => {
	const h = threeItems();
	const gone = h.sync.deleteChecked();
	assert.deepEqual(gone.map((i) => i.id), [A, C]);
	assert.deepEqual([...h.sync.items.keys()], [B]);
	assert.deepEqual(h.sent, [{ method: "POST", path: `/api/lists/${L}/delete-checked`, body: { ids: [A, C] } }]);
});

test("a poll while delete-checked waits doesn't bring the items back", async () => {
	const h = threeItems();
	h.sync.deleteChecked();
	h.sync.merge({ id: L, name: "", version: 1, items: [{ id: A, text: "a", checked: true, position: 1 }, { id: B, text: "b", checked: false, position: 2 }] });
	assert.deepEqual([...h.sync.items.keys()], [B]);
});

test("undo before the delete is sent drops it, and nothing reaches the server", async () => {
	const h = threeItems();
	h.sync.setChecked(B, true); // keeps the queue busy, so the delete waits
	const item = h.sync.items.get(A);
	h.sync.deleteItem(A);
	assert.ok(item);
	h.sync.restore([item]);
	assert.equal(h.sync.items.get(A)?.text, "a");
	await h.reply(ok(2));
	assert.equal(h.sent.length, 1, "only the check was sent");
	assert.ok(h.sync.idle());
});

test("undo of a sent delete restores the items, and a poll in between keeps them", async () => {
	const h = threeItems();
	const gone = h.sync.deleteChecked();
	h.sync.restore(gone);
	assert.deepEqual(h.sync.list().map((i) => i.id), [A, B, C], "back in place at once");
	h.sync.merge({ id: L, name: "", version: 1, items: [{ id: B, text: "b", checked: false, position: 2 }] });
	assert.deepEqual(h.sync.list().map((i) => i.id), [A, B, C], "a poll from before the restore keeps them");
	await h.reply({ ok: true, status: 200, data: { version: 2, ids: [A, C] } });
	assert.deepEqual(h.sent[1], { method: "POST", path: `/api/lists/${L}/trash/restore`, body: { ids: [A, C] } });
	await h.reply(ok(3));
	assert.ok(h.sync.idle());
});

test("undo of an unsent delete-checked trims it to what's still deleted", async () => {
	const h = threeItems();
	h.sync.setText(B, "bb");
	h.sync.flushAll(); // in flight, so the delete waits
	const gone = h.sync.deleteChecked();
	h.sync.restore(gone.filter((i) => i.id === A));
	await h.reply(ok(2));
	assert.deepEqual(h.sent[1], { method: "POST", path: `/api/lists/${L}/delete-checked`, body: { ids: [C] } });
});

test("closing the tab after delete-checked doesn't race the edits it depends on", async () => {
	const h = threeItems();
	h.sync.setText(B, "bb");
	h.sync.flushAll(); // in flight, so the rest waits
	const D = "00000000-0000-4000-8000-00000000000d";
	h.sync.addItem(D, "new"); // never sent
	h.sync.setChecked(D, true);
	h.sync.setChecked(C, false);
	h.sync.setChecked(C, true); // an unsent check the server needs before delete-checked
	h.sync.deleteChecked();
	h.sync.sendAllNow();
	// D is never created; C goes as its own delete; A stays in the batch.
	assert.deepEqual(h.sent.slice(1), [
		{ method: "DELETE", path: `/api/lists/${L}/items/${C}`, body: undefined },
		{ method: "POST", path: `/api/lists/${L}/delete-checked`, body: { ids: [A] } },
	]);
});

test("a restore refused for the item limit reports it and doesn't mark the page failed", async () => {
	const h = threeItems();
	let refused = 0;
	h.sync.onRestoreRefused = () => refused++;
	const gone = h.sync.deleteChecked();
	await h.reply(ok(2));
	h.sync.restore(gone);
	await h.reply({ ok: false, status: 409 });
	assert.equal(refused, 1);
	assert.equal(h.sync.status, "saved");
});
