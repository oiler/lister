// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { describeDates, describeDeleted } from "../../internal/web/static/js/dates.js";

const opts = { locale: "en-US", timeZone: "UTC" };
const at = (/** @type {string} */ iso) => Date.parse(iso) / 1000;
const now = new Date("2026-11-27T20:00:00Z");

test("created and edited today", () => {
	assert.equal(describeDates(at("2026-11-27T09:00:00Z"), at("2026-11-27T15:40:00Z"), now, opts), "Created today · Edited today at 3:40 PM");
});

test("earlier this year", () => {
	assert.equal(describeDates(at("2026-03-02T09:00:00Z"), at("2026-11-20T08:05:00Z"), now, opts), "Created Mar 2 · Edited Nov 20");
});

test("another year shows the year", () => {
	assert.equal(describeDates(at("2025-12-24T09:00:00Z"), at("2026-01-02T09:00:00Z"), now, opts), "Created Dec 24, 2025 · Edited Jan 2");
});

test("never edited after creation shows only the creation", () => {
	assert.equal(describeDates(at("2026-11-27T09:00:00Z"), at("2026-11-27T09:00:00Z"), now, opts), "Created today");
});

test("days follow the time zone", () => {
	// 02:00 UTC on Nov 27 is still Nov 26 in New York.
	assert.equal(
		describeDates(at("2026-11-27T02:00:00Z"), at("2026-11-27T02:00:00Z"), now, { locale: "en-US", timeZone: "America/New_York" }),
		"Created Nov 26",
	);
});

test("no dates yet, no line", () => {
	assert.equal(describeDates(0, 0, now, opts), "");
});

test("when a trashed item was deleted", () => {
	assert.equal(describeDeleted(at("2026-11-27T15:40:00Z"), now, opts), "Deleted today at 3:40 PM");
	assert.equal(describeDeleted(at("2026-11-20T08:05:00Z"), now, opts), "Deleted Nov 20");
});
