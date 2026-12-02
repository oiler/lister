// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { penVariant, PEN_VARIANTS } from "../../internal/web/static/js/pen.js";

test("the same ID always gets the same stroke", () => {
	const id = "3f2b8c1e-9d4a-4c5b-8e7f-1a2b3c4d5e6f";
	assert.equal(penVariant(id), penVariant(id));
	// Pinned, so a change to the hash shows up as a change in how saved lists look.
	assert.equal(penVariant(id), 3);
	assert.equal(penVariant("milk"), 2);
	assert.equal(penVariant("a"), 0);
});

test("every stroke is in range, and every one gets used", () => {
	const seen = new Set();
	for (let i = 0; i < 200; i++) {
		const v = penVariant(`item-${i}`);
		assert.ok(Number.isInteger(v) && v >= 0 && v < PEN_VARIANTS);
		seen.add(v);
	}
	assert.equal(seen.size, PEN_VARIANTS);
});
