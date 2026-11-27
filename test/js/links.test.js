// @ts-check
import { test } from "node:test";
import assert from "node:assert/strict";
import { firstLink } from "../../internal/web/static/js/links.js";

test("finds the address after the item's description", () => {
	assert.equal(
		firstLink("arc'teryx gamma mx jacket mens - small, black https://arcteryx.com/us/en/shop/mens/gamma-mx-jacket-8486"),
		"https://arcteryx.com/us/en/shop/mens/gamma-mx-jacket-8486",
	);
});

test("no address, no link", () => {
	assert.equal(firstLink("milk"), "");
	assert.equal(firstLink("see arcteryx.com"), "");
});

test("only http and https", () => {
	assert.equal(firstLink("javascript:alert(1)"), "");
	assert.equal(firstLink("ftp://example.com/x"), "");
	assert.equal(firstLink("xhttps://example.com"), "");
});

test("drops sentence punctuation after the address", () => {
	assert.equal(firstLink("this one: https://example.com/a."), "https://example.com/a");
	assert.equal(firstLink("(https://example.com/a)"), "https://example.com/a");
	assert.equal(firstLink("https://en.wikipedia.org/wiki/Gamma_(band)"), "https://en.wikipedia.org/wiki/Gamma_(band)");
});

test("uses the first of several addresses", () => {
	assert.equal(firstLink("https://a.example/1 or https://b.example/2"), "https://a.example/1");
});

test("curly quotes and other trailing punctuation end the address", () => {
	assert.equal(firstLink("see “https://x.com/a”"), "https://x.com/a");
	assert.equal(firstLink("it’s https://x.com/a’"), "https://x.com/a");
	assert.equal(firstLink("this https://x.com/a…"), "https://x.com/a");
	assert.equal(firstLink("«https://x.com/a»"), "https://x.com/a");
});

test("brackets stay only when they close one in the address", () => {
	assert.equal(firstLink("[https://x.com/a]"), "https://x.com/a");
	assert.equal(firstLink("https://x.com/[a]"), "https://x.com/[a]");
	assert.equal(firstLink("https://en.wikipedia.org/wiki/Gamma_(band))."), "https://en.wikipedia.org/wiki/Gamma_(band)");
});

test("long punctuation runs stay fast", () => {
	const text = "https://a/" + ".".repeat(494) + "a" + ".".repeat(494);
	const start = performance.now();
	for (let i = 0; i < 100; i++) firstLink(text);
	assert.ok(performance.now() - start < 100, "100 calls took over 100 ms");
});
