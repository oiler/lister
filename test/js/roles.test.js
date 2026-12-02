// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { optionsFor } from "../../internal/web/static/js/roles.js";

test("the owner sees settings and every action but Leave", () => {
	assert.deepEqual(optionsFor("owner", false), { owner: true, editor: true, shared: false });
	assert.deepEqual(optionsFor("owner", true), { owner: true, editor: true, shared: false });
});

test("a collab person deletes checked items, views the trash, and leaves", () => {
	assert.deepEqual(optionsFor("shared", true), { owner: false, editor: true, shared: true });
});

test("a person who checks items off can only leave", () => {
	assert.deepEqual(optionsFor("shared", false), { owner: false, editor: false, shared: true });
});
