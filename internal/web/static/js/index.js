// @ts-check
// The lists page: filters that apply on change, and select mode with its
// actions on several lists (archive, tag, pin, delete).

import { rememberIndex } from "./back.js";

/** @param {string} id */
const $ = (id) => /** @type {any} */ (document.getElementById(id));

// Lists return here with these filters (see back.js), including when the
// browser restores this page from its back-forward cache.
rememberIndex();
addEventListener("pageshow", (e) => e.persisted && rememberIndex());

// Sort and Tags apply as soon as they change. Tags belongs to the search
// form through its form attribute, so one submit carries every filter.
for (const el of document.querySelectorAll("select[data-autosubmit]")) {
	const select = /** @type {HTMLSelectElement} */ (el);
	select.addEventListener("change", () => select.form?.requestSubmit());
}
$("filters-go")?.remove();

/** @type {HTMLElement[]} */
const items = [...document.querySelectorAll(".index-list__item")].map((el) => /** @type {HTMLElement} */ (el));
const bar = $("select-bar");
let selecting = false;

/** @returns {HTMLElement[]} */
function selected() {
	return items.filter((li) => /** @type {HTMLInputElement} */ (li.querySelector(".index-list__select")).checked);
}

/** @param {HTMLElement} li @returns {string[]} */
function tagsOf(li) {
	return (li.dataset.tags ?? "").split("\n").filter(Boolean);
}

function update() {
	const sel = selected();
	$("select-count").textContent = String(sel.length);
	$("select-suffix").hidden = false;
	const allArchived = sel.length > 0 && sel.every((li) => li.hasAttribute("data-archived"));
	$("act-archive").textContent = allArchived ? "Unarchive" : "Archive";
	$("act-pin").textContent = sel.length === 1 && sel[0].hasAttribute("data-pinned") ? "Unpin" : "Pin";
	for (const id of ["act-archive", "act-tag", "act-delete"]) $(id).disabled = sel.length === 0;
	$("act-pin").disabled = sel.length !== 1;
}

/** Shows a failed action in the count's place, without the " selected" after it. @param {string} text */
function showFailure(text) {
	$("select-count").textContent = text;
	$("select-suffix").hidden = true;
}

/** @param {boolean} on */
function setSelecting(on) {
	selecting = on;
	document.body.classList.toggle("selecting", on);
	bar.hidden = !on;
	if (!on) {
		for (const li of items) /** @type {HTMLInputElement} */ (li.querySelector(".index-list__select")).checked = false;
	}
	update();
}

/** How long a press on a phone starts selecting, in milliseconds. Shorter
 * than the usual 500 ms, so it comes before the browser's own long press. */
const LONG_PRESS_MS = 400;

// The hover mark needs this script, so CSS shows it only once it has run.
document.body.classList.add("can-select");

$("select-done").addEventListener("click", () => setSelecting(false));
for (const li of items) {
	const box = /** @type {HTMLInputElement} */ (li.querySelector(".index-list__select"));
	const row = /** @type {HTMLElement} */ (li.querySelector(".index-list__row"));
	// On a desktop, the round check shows on hover; checking it starts select mode.
	box.addEventListener("change", () => {
		if (!selecting && box.checked) setSelecting(true);
		update();
	});

	// On a phone, pressing and holding a row starts select mode with it chosen,
	// as Google Keep does. Moving the finger, as in a scroll, cancels it.
	/** @type {ReturnType<typeof setTimeout> | null} */
	let timer = null;
	let pressed = false;
	let startX = 0;
	let startY = 0;
	const cancel = () => {
		if (timer) clearTimeout(timer);
		timer = null;
	};
	const startSelecting = () => {
		cancel();
		pressed = true;
		setSelecting(true);
		box.checked = true;
		update();
		navigator.vibrate?.(10);
	};
	// A long press that ended with no click must not swallow the next tap.
	const release = () => {
		cancel();
		if (pressed) setTimeout(() => (pressed = false), 0);
	};
	row.addEventListener("pointerdown", (e) => {
		pressed = false;
		if (e.pointerType !== "touch" || selecting) return;
		startX = e.clientX;
		startY = e.clientY;
		timer = setTimeout(startSelecting, LONG_PRESS_MS);
	});
	row.addEventListener("pointermove", (e) => {
		if (timer && Math.hypot(e.clientX - startX, e.clientY - startY) > 10) cancel();
	});
	row.addEventListener("pointerup", release);
	row.addEventListener("pointercancel", release);
	row.addEventListener("contextmenu", (e) => {
		// If the browser's long press comes first, it starts selecting instead.
		if (timer) startSelecting();
		if (pressed) e.preventDefault();
	});

	// In select mode, a tap on the row selects it instead of opening the list.
	row.addEventListener("click", (e) => {
		if (pressed) {
			// The tap that ends a long press doesn't also toggle the row.
			e.preventDefault();
			pressed = false;
			return;
		}
		if (!selecting) return;
		e.preventDefault();
		box.checked = !box.checked;
		update();
	});
}

/**
 * Sends one action for the selected lists.
 * @param {string} action @param {string[]} ids @param {string} [tag]
 * @returns {Promise<{ok: boolean, data?: any, status: number}>}
 */
async function bulk(action, ids, tag = "") {
	const res = await fetch("/api/lists/bulk", {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ ids, action, tag }),
	}).catch(() => null);
	const data = res ? await res.json().catch(() => undefined) : undefined;
	return { ok: !!res?.ok, data, status: res?.status ?? 0 };
}

/** @param {number} status */
function failText(status) {
	if (status === 409) return "That goes past a limit: 10 tags on a list, or 100 tags in all.";
	if (status === 404) return "One of those lists is gone. Reload the page.";
	if (status === 401) return "You were signed out. Reload the page and sign in.";
	return "That didn't work. Try again.";
}

const ids = () => selected().map((li) => /** @type {string} */ (li.dataset.id));

$("act-archive").addEventListener("click", async () => {
	const action = $("act-archive").textContent === "Unarchive" ? "unarchive" : "archive";
	const r = await bulk(action, ids());
	if (r.ok) location.reload();
	else showFailure(failText(r.status));
});

$("act-pin").addEventListener("click", async () => {
	const action = $("act-pin").textContent === "Unpin" ? "unpin" : "pin";
	const r = await bulk(action, ids());
	if (r.ok) location.reload();
	else showFailure(failText(r.status));
});

// Delete: own lists are deleted, shared ones are left (D119).

/** @type {HTMLDialogElement} */
const delDialog = $("delete-dialog");
$("act-delete").addEventListener("click", () => {
	const sel = selected();
	const own = sel.filter((li) => li.dataset.role === "owner").length;
	const shared = sel.length - own;
	const lists = (/** @type {number} */ n) => (n === 1 ? "1 list" : `${n} lists`);
	let text;
	if (shared === 0) text = `Delete ${lists(own)}? You can't undo it.`;
	else if (own === 0) text = `Leave ${shared === 1 ? "1 shared list" : `${shared} shared lists`}? It goes from your lists. The owner can share it with you again.`;
	else text = `Delete ${lists(own)} and leave ${shared === 1 ? "1 shared list" : `${shared} shared lists`}? You can't undo deleting.`;
	$("delete-text").textContent = text;
	$("delete-heading").textContent = own === 0 ? "Leave lists?" : "Delete lists?";
	$("delete-confirm").textContent = own === 0 ? "Leave" : "Delete";
	$("delete-note").textContent = "";
	delDialog.returnValue = "";
	delDialog.showModal();
});
delDialog.addEventListener("close", async () => {
	if (delDialog.returnValue !== "delete") return;
	const r = await bulk("delete", ids());
	if (r.ok) {
		location.reload();
		return;
	}
	$("delete-note").textContent = failText(r.status);
	delDialog.returnValue = "";
	delDialog.showModal();
});

// Tags: each of the person's tags with a box, checked when every selected
// list has it and mixed when some do.

/** @type {HTMLDialogElement} */
const tagDialog = $("tag-dialog");
let tagsChanged = false;

/** All the person's tags, from the server, plus any added on this page. */
function allTags() {
	/** @type {Map<string, string>} */
	const seen = new Map();
	const fromServer = ($("tag-list").dataset.tags ?? "").split("\n").filter(Boolean);
	for (const t of fromServer) seen.set(t.toLowerCase(), t);
	for (const li of items) for (const t of tagsOf(li)) if (!seen.has(t.toLowerCase())) seen.set(t.toLowerCase(), t);
	return [...seen.values()].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()));
}

function renderTags() {
	const list = $("tag-list");
	list.replaceChildren();
	const sel = selected();
	for (const tag of allTags()) {
		const have = sel.filter((li) => tagsOf(li).some((t) => t.toLowerCase() === tag.toLowerCase())).length;
		const li = document.createElement("li");
		const label = document.createElement("label");
		const box = document.createElement("input");
		box.type = "checkbox";
		box.checked = have === sel.length && have > 0;
		box.indeterminate = have > 0 && have < sel.length;
		let mixed = box.indeterminate;
		box.addEventListener("change", async () => {
			const r = await bulk(box.checked ? "tag" : "untag", ids(), tag);
			if (!r.ok) {
				$("tag-note").textContent = failText(r.status);
				box.checked = !box.checked;
				box.indeterminate = mixed;
				return;
			}
			tagsChanged = true;
			mixed = false;
			for (const row of sel) {
				const rest = tagsOf(row).filter((t) => t.toLowerCase() !== tag.toLowerCase());
				row.dataset.tags = (box.checked ? [...rest, tag] : rest).join("\n");
			}
			box.indeterminate = false;
		});
		label.append(box, ` ${tag}`);
		li.append(label);
		list.append(li);
	}
}

$("act-tag").addEventListener("click", () => {
	tagsChanged = false;
	$("tag-note").textContent = "";
	renderTags();
	tagDialog.showModal();
});
$("tag-form").addEventListener("submit", async (/** @type {SubmitEvent} */ e) => {
	e.preventDefault();
	/** @type {HTMLInputElement} */
	const input = $("tag-new");
	const tag = input.value.trim();
	if (!tag) return;
	const r = await bulk("tag", ids(), tag);
	if (!r.ok) {
		$("tag-note").textContent = r.status === 400 ? "A tag is up to 30 characters of plain text." : failText(r.status);
		return;
	}
	tagsChanged = true;
	for (const row of selected()) {
		const have = tagsOf(row);
		if (!have.some((t) => t.toLowerCase() === tag.toLowerCase())) row.dataset.tags = [...have, tag].join("\n");
	}
	input.value = "";
	$("tag-note").textContent = "";
	renderTags();
});
tagDialog.addEventListener("close", () => {
	if (tagsChanged) location.reload();
});

export {};
