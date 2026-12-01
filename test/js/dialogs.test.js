// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { outside } from "../../internal/web/static/js/dialogs.js";

const r = { left: 100, right: 300, top: 50, bottom: 250 };

test("a point inside the dialog, edges included, isn't outside", () => {
	for (const [x, y] of [[200, 150], [100, 50], [300, 250]]) assert.equal(outside(x, y, r), false, `${x},${y}`);
});

test("a point past any edge is outside", () => {
	for (const [x, y] of [[99, 150], [301, 150], [200, 49], [200, 251]]) assert.equal(outside(x, y, r), true, `${x},${y}`);
});
