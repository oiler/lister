// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { ListSync, beforeFor, between } from "../../internal/web/static/js/sync.js";

const L = "00000000-0000-4000-8000-000000000001";
/** @param {number} n */
const id = (n) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

/** A synced list with items 1 to n at positions 1 to n, and every request recorded. */
function setup(n = 3, checkedLast = false) {
	/** @type {any[]} */
	const sent = [];
	const sync = new ListSync({ listId: L, send: (op) => (sent.push(structuredClone(op)), new Promise(() => {})), setTimer: () => 0, clearTimer: () => {} });
	const items = Array.from({ length: n }, (_, i) => ({ id: id(i + 1), text: `t${i + 1}`, checked: false, position: i + 1 }));
	sync.load({ id: L, name: "", version: 1, items, options: { hideSharedChecks: false, hideOwnerChecks: false, checkedLast } });
	return { sync, sent };
}

/** @param {ListSync} sync */
const shown = (sync) => sync.list().map((i) => Number(i.id.slice(-2)));

test("between halves gaps and reports when nothing fits", () => {
	assert.equal(between([], 0), 1);
	assert.equal(between([1, 2], 2), 3);
	assert.equal(between([1, 2], 0), 0);
	assert.equal(between([1, 2], 1), 1.5);
	assert.equal(between([1, 1 + Number.EPSILON], 1), null);
	assert.equal(between([Number.MAX_VALUE], 1), null);
});

test("beforeFor anchors on the next item in the same group", () => {
	const order = [
		{ id: "a", checked: false },
		{ id: "b", checked: false },
		{ id: "c", checked: true },
	];
	assert.equal(beforeFor(order, "a", false), "b");
	assert.equal(beforeFor(order, "b", false), "c");
	assert.equal(beforeFor(order, "b", true), "");
	assert.equal(beforeFor(order, "c", true), "");
});

test("inserting below an item places it there and sends its anchor", () => {
	const { sync, sent } = setup();
	sync.insertItem(id(9), "", id(1));
	assert.deepEqual(shown(sync), [1, 9, 2, 3]);
	assert.deepEqual(sent[0].body, { text: "", create: true, before: id(2), restore: true });
});

test("inserting below the last item anchors on the end", () => {
	const { sync, sent } = setup();
	sync.insertItem(id(9), "x", id(3));
	assert.deepEqual(shown(sync), [1, 2, 3, 9]);
	assert.equal(sent[0].body.before, "");
});

test("a shared person's insert doesn't ask to restore", () => {
	const { sync, sent } = setup();
	sync.role = "shared";
	sync.insertItem(id(9), "", id(1));
	assert.equal(sent[0].body.restore, undefined);
});

test("moving sends the new anchor and shows the new order at once", () => {
	const { sync, sent } = setup(4);
	assert.equal(sync.moveTo(id(4), 0), true);
	assert.deepEqual(shown(sync), [4, 1, 2, 3]);
	assert.deepEqual(sent[0].body, { before: id(1) });
	assert.equal(sync.moveTo(id(1), 3), true);
	assert.deepEqual(shown(sync), [4, 2, 3, 1]);
	assert.deepEqual(sync.queue.at(-1)?.body, { before: "" });
});

test("a move out of range or onto itself does nothing", () => {
	const { sync, sent } = setup();
	assert.equal(sync.moveTo(id(1), -1), false);
	assert.equal(sync.moveTo(id(3), 3), false);
	assert.equal(sync.moveTo(id(2), 1), false);
	assert.equal(sent.length, 0);
});

test("with checked items last, a move can't leave its group", () => {
	const { sync, sent } = setup(4, true);
	sync.items.get(id(1)).checked = true; // shown order: 2 3 4 1
	assert.deepEqual(shown(sync), [2, 3, 4, 1]);
	assert.equal(sync.moveTo(id(4), 3), false, "unchecked can't go below checked");
	assert.equal(sync.moveTo(id(4), 0), true);
	assert.deepEqual(shown(sync), [4, 2, 3, 1]);
	// The last unchecked item anchors on the end, not on the checked item.
	assert.equal(sync.moveTo(id(2), 2), true);
	assert.deepEqual(shown(sync), [4, 3, 2, 1]);
	assert.equal(sync.queue.findLast((op) => op.key === id(2))?.body?.before, "");
	assert.ok(sent.length > 0);
});

test("a poll keeps the local position of a move that hasn't landed", () => {
	const { sync } = setup();
	sync.moveTo(id(3), 0);
	sync.merge({ id: L, name: "", version: 2, items: [1, 2, 3].map((n) => ({ id: id(n), text: "", checked: false, position: n })) });
	assert.deepEqual(shown(sync), [3, 1, 2]);
});

test("moving back and forth renumbers when no position fits", () => {
	const { sync } = setup();
	for (let i = 0; i < 80; i++) sync.moveTo(i % 2 ? id(2) : id(3), 1);
	assert.deepEqual(shown(sync), [1, 2, 3]);
	const pos = sync.list().map((i) => i.position);
	assert.ok(pos[0] < pos[1] && pos[1] < pos[2], `positions ${pos}`);
});

test("inserting above an item places it there", () => {
	const { sync, sent } = setup();
	sync.insertItem(id(9), "", id(2), true);
	assert.deepEqual(shown(sync), [1, 9, 2, 3]);
	assert.equal(sent[0].body.before, id(2));
});

test("a new item next to a checked one takes its check and stays in its group", () => {
	const { sync, sent } = setup(4, true);
	sync.items.get(id(3)).checked = true;
	sync.items.get(id(4)).checked = true; // shown: 1 2 | 3 4
	sync.insertItem(id(9), "tail", id(3));
	assert.deepEqual(shown(sync), [1, 2, 3, 9, 4]);
	assert.equal(sent[0].body.checked, true);
	assert.equal(sent[0].body.before, id(4));
});

test("moveBefore to the place it already has does nothing", () => {
	const { sync, sent } = setup();
	assert.equal(sync.moveBefore(id(1), id(2)), false);
	assert.equal(sync.moveBefore(id(3), ""), false);
	assert.equal(sync.moveBefore(id(1), id(1)), false);
	assert.equal(sent.length, 0);
	assert.equal(sync.moveBefore(id(1), ""), true);
	assert.deepEqual(shown(sync), [2, 3, 1]);
});

test("a poll during a renumbering move keeps the local order", () => {
	const { sync } = setup();
	const tight = [1, 1 + Number.EPSILON, 1 + 2 * Number.EPSILON];
	sync.merge({ id: L, name: "", version: 2, items: [1, 2, 3].map((n, i) => ({ id: id(n), text: "", checked: false, position: tight[i] })) });
	assert.equal(sync.moveTo(id(3), 1), true); // renumbers: 1, 1.5, 2
	assert.deepEqual(shown(sync), [1, 3, 2]);
	sync.merge({ id: L, name: "", version: 3, items: [1, 2, 3].map((n, i) => ({ id: id(n), text: "", checked: false, position: tight[i] })) });
	assert.deepEqual(shown(sync), [1, 3, 2]);
});

test("with checked items last, a held item keeps its place until it's let go", () => {
	const { sync } = setup(3, true);
	sync.setChecked(id(1), true);
	assert.deepEqual(shown(sync), [2, 3, 1]);
	sync.held.add(id(1));
	assert.deepEqual(shown(sync), [1, 2, 3]);
	// A move while it's held works from the order on screen.
	sync.moveTo(id(2), 0);
	assert.deepEqual(shown(sync), [2, 1, 3]);
	sync.held.delete(id(1));
	assert.deepEqual(shown(sync), [2, 3, 1]);
});
