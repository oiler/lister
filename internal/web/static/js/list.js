// @ts-check
// The list page: renders a ListSync and turns input into edits.
import { ListSync } from "./sync.js";
import { send } from "./api.js";

const POLL_MS = 3000;
const LEAVE_WAIT_MS = 3000;

/** @template {HTMLElement} T @param {string} id @returns {T} */
function $(id) {
	const el = document.getElementById(id);
	if (!el) throw new Error(`missing #${id}`);
	return /** @type {T} */ (el);
}

const main = $("list");
const listId = main.dataset.listId ?? "";
const apiPath = `/api/lists/${encodeURIComponent(listId)}`;
/** @type {HTMLInputElement} */
const title = $("title");
/** @type {HTMLUListElement} */
const unchecked = $("unchecked");
/** @type {HTMLUListElement} */
const checked = $("checked");
/** @type {HTMLTextAreaElement} */
const add = $("add");
const status = $("status");
/** @type {HTMLDialogElement} */
const confirmDelete = $("confirm-delete");

/** @type {Record<string, string>} */
const statusText = {
	saved: "Saved",
	saving: "Saving…",
	offline: "Not saved yet",
	error: "Some changes weren't saved. Reload to see the latest.",
	signedout: "You're signed out. Sign in again to keep saving.",
	loadfailed: "Couldn't load this list. Reload to try again.",
};

/** @param {string} s */
function showStatus(s) {
	status.textContent = statusText[s];
	status.dataset.state = s;
}

const sync = new ListSync({ listId, send, onChange: render, onStatus: showStatus });

/** @type {Map<string, HTMLLIElement>} */
const rows = new Map();

// Control characters can't be saved, and Enter makes a new item instead of
// a new line, so pasted line breaks become spaces.
/** @param {string} s */
const clean = (s) => s.replace(/[\u0000-\u001f\u007f]+/g, " ");

/**
 * A random version 4 UUID. crypto.randomUUID needs HTTPS or localhost, and
 * the dev server is reached from a phone over plain HTTP.
 */
function uuid() {
	const b = crypto.getRandomValues(new Uint8Array(16));
	b[6] = (b[6] & 0x0f) | 0x40;
	b[8] = (b[8] & 0x3f) | 0x80;
	const h = [...b].map((x) => x.toString(16).padStart(2, "0")).join("");
	return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

/** @param {HTMLTextAreaElement} el */
function grow(el) {
	el.style.height = "auto";
	el.style.height = `${el.scrollHeight}px`;
}

/** Sets a field's value, keeping the cursor where it was. @param {HTMLTextAreaElement | HTMLInputElement} el @param {string} value */
function setValue(el, value) {
	if (el.value === value) return false;
	if (document.activeElement === el) {
		const start = Math.min(el.selectionStart ?? value.length, value.length);
		const end = Math.min(el.selectionEnd ?? value.length, value.length);
		el.value = value;
		el.setSelectionRange(start, end);
	} else {
		el.value = value;
	}
	return true;
}

// Enter in a text area arrives as a line-break input. Listening for that,
// instead of the Enter key, works on every keyboard: keyboards that compose
// words report other input types while composing, and some Android
// keyboards don't report the Enter key at all.
/** @param {InputEvent} e */
const isEnter = (e) => e.inputType === "insertLineBreak" || e.inputType === "insertParagraph";

// iOS Safari ends composition before the Enter that confirms it, so also
// check the 229 key code it reports for that Enter.
/** @param {KeyboardEvent} e */
const composing = (e) => e.isComposing || e.keyCode === 229;

/** @param {string} id */
function makeRow(id) {
	const li = document.createElement("li");
	li.className = "item";
	li.dataset.id = id;

	const box = document.createElement("input");
	box.type = "checkbox";
	box.className = "item__check";
	box.setAttribute("aria-label", "Done");
	box.addEventListener("change", () => sync.setChecked(id, box.checked));

	const text = document.createElement("textarea");
	text.className = "item__text";
	text.rows = 1;
	text.maxLength = 1000;
	text.setAttribute("aria-label", "Item");
	text.setAttribute("enterkeyhint", "enter");
	text.addEventListener("input", () => {
		const v = clean(text.value);
		if (v !== text.value) setValue(text, v);
		grow(text);
		sync.setText(id, v);
	});
	text.addEventListener("beforeinput", (e) => {
		if (!isEnter(e)) return;
		e.preventDefault();
		add.focus();
	});
	text.addEventListener("keydown", (e) => {
		if (composing(e)) return;
		if (e.key === "Backspace" && text.value === "") {
			e.preventDefault();
			const prev = /** @type {HTMLLIElement | null} */ (li.previousElementSibling);
			sync.deleteItem(id);
			focusEnd(prev?.querySelector("textarea") ?? add);
		}
	});

	const del = document.createElement("button");
	del.type = "button";
	del.className = "item__delete";
	del.setAttribute("aria-label", "Delete item");
	del.textContent = "×";
	del.addEventListener("click", () => sync.deleteItem(id));

	li.append(box, text, del);
	return li;
}

/** @param {HTMLTextAreaElement | HTMLInputElement} el */
function focusEnd(el) {
	el.focus();
	el.setSelectionRange(el.value.length, el.value.length);
}

function render() {
	// A focused field still takes remote changes, unless it has its own unsent edit.
	if (document.activeElement !== title || !sync.isPending("list", "name")) setValue(title, sync.name);

	const seen = new Set();
	/** @type {HTMLLIElement[]} */
	const open = [];
	/** @type {HTMLLIElement[]} */
	const done = [];
	for (const item of sync.list()) {
		seen.add(item.id);
		let li = rows.get(item.id);
		const fresh = !li;
		if (!li) {
			li = makeRow(item.id);
			rows.set(item.id, li);
		}
		const box = /** @type {HTMLInputElement} */ (li.querySelector(".item__check"));
		const text = /** @type {HTMLTextAreaElement} */ (li.querySelector(".item__text"));
		box.checked = item.checked;
		const changed = (document.activeElement !== text || !sync.isPending(item.id, "text")) && setValue(text, item.text);
		(item.checked ? done : open).push(li);
		if (fresh || changed) requestAnimationFrame(() => grow(text));
	}
	for (const [id, li] of rows) {
		if (!seen.has(id)) {
			li.remove();
			rows.delete(id);
		}
	}
	place(unchecked, open);
	place(checked, done);
	$("checked-section").hidden = done.length === 0;
	$("checked-count").textContent = `(${done.length})`;
}

/**
 * Puts rows in order. Rows that don't belong come out first, so the rows
 * that stay mostly don't move; moving a focused field would close the
 * phone keyboard.
 * @param {HTMLUListElement} ul @param {HTMLLIElement[]} want
 */
function place(ul, want) {
	const keep = new Set(want);
	for (const child of [...ul.children]) if (!keep.has(/** @type {HTMLLIElement} */ (child))) child.remove();
	want.forEach((li, i) => {
		if (ul.children[i] !== li) ul.insertBefore(li, ul.children[i] ?? null);
	});
}

title.addEventListener("input", () => sync.setName(clean(title.value)));
title.addEventListener("keydown", (e) => {
	if (e.key === "Enter" && !composing(e)) {
		e.preventDefault();
		add.focus();
	}
});

// Typing stays in the add row; Enter or leaving the row adds the item. That
// keeps phone keyboards, which compose words as you type, undisturbed.
function addFromRow() {
	const text = clean(add.value).trim();
	if (text === "") return;
	setValue(add, "");
	grow(add);
	sync.addItem(uuid(), text);
}
add.addEventListener("beforeinput", (e) => {
	if (!isEnter(e)) return;
	e.preventDefault();
	addFromRow();
});
add.addEventListener("input", () => grow(add));
add.addEventListener("blur", addFromRow);

/** Leaves the page once queued edits land, or after a short wait. */
async function leave() {
	addFromRow();
	sync.flushAll();
	await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	location.assign("/");
}

$("back").addEventListener("click", (e) => {
	e.preventDefault();
	leave();
});
// A tab that closes can't wait for the queue, so send what's left at once.
addEventListener("pagehide", () => sync.sendAllNow());

$("delete-list").addEventListener("click", () => confirmDelete.showModal());
confirmDelete.addEventListener("close", async () => {
	if (confirmDelete.returnValue !== "delete") return;
	// Polling keeps running while the delete waits, so a session restored in
	// another tab lets it go through.
	deleting = true;
	await sync.deleteList();
	location.assign("/");
});

addEventListener("online", () => {
	sync.retryNow();
	poll();
});
addEventListener("resize", () => {
	for (const li of rows.values()) grow(/** @type {HTMLTextAreaElement} */ (li.querySelector(".item__text")));
});

function showMissing() {
	main.querySelectorAll(":scope > :not(#missing)").forEach((el) => el.setAttribute("hidden", ""));
	$("missing").hidden = false;
	$("delete-list").hidden = true;
	stopped = true;
}

let polling = false;
let stopped = false;
let deleting = false;

async function poll() {
	if (polling || stopped) return;
	polling = true;
	try {
		const res = await fetch(apiPath, { headers: { "If-None-Match": `"v${sync.seen}"` } });
		if (res.status === 200 || res.status === 304) {
			// Either answer means the session works again, so resume saving.
			if (res.status === 200) sync.merge(await res.json());
			if (sync.signedOut) sync.retryNow();
			showStatus(sync.status);
		} else if (res.status === 404 && sync.seen > 0 && !deleting) {
			showMissing();
		} else if (res.status === 401) {
			showStatus("signedout");
		}
	} catch {
		// Offline; the next poll tries again.
	} finally {
		polling = false;
	}
}

async function start() {
	let res;
	try {
		res = await fetch(apiPath);
	} catch {
		showStatus("loadfailed");
		return;
	}
	if (res.status === 200) {
		sync.load(await res.json());
	} else if (res.status === 404) {
		sync.load(null);
	} else if (res.status === 401) {
		location.assign("/signin");
		return;
	} else if (res.status === 400) {
		showMissing();
		return;
	} else {
		showStatus("loadfailed");
		return;
	}
	// Edits wait for the first load, so typing early can't overwrite the list.
	title.disabled = false;
	add.disabled = false;
	/** @type {HTMLButtonElement} */ ($("delete-list")).disabled = false;
	if (res.status === 404) add.focus();

	setInterval(() => {
		if (document.visibilityState === "visible") poll();
	}, POLL_MS);
	document.addEventListener("visibilitychange", () => {
		if (document.visibilityState === "visible") poll();
	});
}

start();
