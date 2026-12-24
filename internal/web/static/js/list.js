// @ts-check
// The list page: renders a ListSync and turns input into edits.
import { ListSync } from "./sync.js";
import { send } from "./api.js";
import { firstLink } from "./links.js";
import { penVariant } from "./pen.js";
import { optionsFor } from "./roles.js";
import { indexURL } from "./back.js";
import "./back-link.js";
import { describeDates, describeDeleted } from "./dates.js";
import { outside } from "./dialogs.js";

const POLL_MS = 3000;
const LEAVE_WAIT_MS = 3000;
const UNDO_MS = 6000;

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
const items = $("items");
/** Checked items, under their heading, when they sort last. @type {HTMLUListElement} */
const checkedItems = $("checked-items");
/** @type {HTMLDialogElement} */
const optionsDialog = $("options-dialog");
/** Items just checked, with their timers, while their stroke draws before they move (with checked items last). @type {Map<string, ReturnType<typeof setTimeout>>} */
const settling = new Map();
/** How long a just-checked item stays in place: the 160 ms stroke, then a moment to see it. */
const SETTLE_MS = 600;

/** Ends an item's hold, or every hold with no ID. @param {string} [id] */
function letGo(id) {
	for (const k of id ? [id] : [...settling.keys()]) {
		clearTimeout(settling.get(k));
		settling.delete(k);
		sync.held.delete(k);
	}
}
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
	const text = document.createElement("span");
	text.className = "status__text";
	text.textContent = statusText[s];
	status.replaceChildren(text);
	status.dataset.state = s;
	// Saved and Saving show as an icon; the text stays for screen readers, and as a tooltip.
	status.title = statusText[s];
}

const sync = new ListSync({
	listId,
	send,
	onChange: render,
	onStatus: showStatus,
	onGone: () => showMissing(),
	onRestoreRefused: () => tellBar("Couldn't restore: the list is full. Delete something first."),
});

/** @type {Map<string, HTMLLIElement>} */
const rows = new Map();

/** Empty items made by Enter, removed if focus leaves them still empty. */
const fresh = new Set();

/** Set while a move rearranges rows, so the blur it can cause isn't a real leave. */
let moving = false;

/**
 * The drag in progress, if any. Rows don't reorder from polls until it ends.
 * @type {{id: string, li: HTMLLIElement, grip: HTMLElement, pointerId: number, grab: number, y: number, shift: number, frame: number} | null}
 */
let drag = null;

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
	box.addEventListener("change", () => {
		// With checked items last, a just-checked item stays in place while its
		// pen stroke draws, then moves to the checked list.
		letGo(id);
		if (box.checked && sync.options.checkedLast) {
			sync.held.add(id);
			settling.set(id, setTimeout(() => {
				letGo(id);
				render();
			}, SETTLE_MS));
		}
		sync.setChecked(id, box.checked);
	});

	// Bullet and number lists show this in place of the checkbox.
	const marker = document.createElement("span");
	marker.className = "item__marker";

	const text = document.createElement("textarea");
	text.className = "item__text";
	text.rows = 1;
	text.maxLength = 1000;
	text.setAttribute("aria-label", "Item");
	text.setAttribute("enterkeyhint", "enter");
	// A shared person can only check items off, unless the list is in collab mode.
	text.readOnly = !canEditItems();
	text.addEventListener("input", () => {
		const v = clean(text.value);
		if (v !== text.value) setValue(text, v);
		// Show or hide the link first: it changes the text's width, and so its height.
		showLink(li, v);
		grow(text);
		sync.setText(id, v);
	});
	text.addEventListener("beforeinput", (e) => {
		if (!isEnter(e)) return;
		e.preventDefault();
		if (!text.readOnly) enterOnItem(id, text);
	});
	text.addEventListener("blur", () => {
		// Switching apps or tabs isn't leaving the item.
		if (moving || !fresh.has(id) || !document.hasFocus()) return;
		fresh.delete(id);
		if (text.value.trim() === "") sync.deleteItem(id);
	});
	text.addEventListener("keydown", (e) => {
		if (composing(e) || text.readOnly) return;
		if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
			e.preventDefault();
			const at = sync.list().findIndex((i) => i.id === id);
			moveItem(id, at + (e.key === "ArrowUp" ? -1 : 1), text);
			return;
		}
		if (e.key === "Backspace" && text.value === "") {
			e.preventDefault();
			const prev = /** @type {HTMLLIElement | null} */ (li.previousElementSibling);
			sync.deleteItem(id);
			focusEnd(prev?.querySelector("textarea") ?? add);
		}
	});

	// Opens the item's web address. The text stays plain and editable, so
	// the address gets its own button.
	const link = document.createElement("a");
	link.className = "item__link";
	link.target = "_blank";
	link.rel = "noopener noreferrer";
	link.textContent = "↗";
	link.hidden = true;

	const del = document.createElement("button");
	del.type = "button";
	del.className = "item__delete";
	del.setAttribute("aria-label", "Delete item");
	del.textContent = "×";
	del.addEventListener("click", () => {
		const gone = sync.deleteItem(id);
		if (gone) offerUndo([gone]);
	});
	del.hidden = !canEditItems();

	const grip = makeGrip();
	grip.hidden = !canEditItems();
	grip.addEventListener("pointerdown", (e) => pressGrip(e, id, li, grip));
	// Once a drag starts, the touch moves the row instead of the page.
	grip.addEventListener("touchmove", (e) => drag && e.cancelable && e.preventDefault(), { passive: false });
	// Android's long press would open a menu during a hold.
	grip.addEventListener("contextmenu", (e) => (hold || drag) && e.preventDefault());

	// The pen stroke through a checked item. A text field can't carry a
	// drawn line, so a copy of its text, wrapped the same way, lies over it
	// with the text itself transparent, and carries one stroke per line.
	li.dataset.pen = String(penVariant(id));
	const body = document.createElement("div");
	body.className = "item__body";
	const copy = document.createElement("div");
	copy.className = "item__pen";
	copy.setAttribute("aria-hidden", "true");
	copy.append(document.createElement("span"));
	body.append(text, copy);

	li.append(grip, box, marker, body, link, del);
	return li;
}

/** Keeps the pen stroke's copy of an item's text in step with it. @param {HTMLLIElement} li @param {string} text */
function pen(li, text) {
	const span = /** @type {HTMLSpanElement} */ (li.querySelector(".item__pen span"));
	if (span.textContent !== text) span.textContent = text;
}

/** The drag handle: six dots, drawn inline. */
function makeGrip() {
	const grip = document.createElement("span");
	grip.className = "item__grip";
	grip.setAttribute("aria-hidden", "true");
	const ns = "http://www.w3.org/2000/svg";
	const svg = document.createElementNS(ns, "svg");
	svg.setAttribute("viewBox", "0 0 10 16");
	svg.setAttribute("width", "10");
	svg.setAttribute("height", "16");
	for (const cx of [2, 8]) {
		for (const cy of [2, 8, 14]) {
			const dot = document.createElementNS(ns, "circle");
			dot.setAttribute("cx", String(cx));
			dot.setAttribute("cy", String(cy));
			dot.setAttribute("r", "1.5");
			svg.append(dot);
		}
	}
	grip.append(svg);
	return grip;
}

/**
 * Enter on an item. At the end of its text, it adds an empty item below; in
 * the middle, the text after the cursor becomes that item. On an empty item,
 * it removes the item and moves to the add row.
 * @param {string} id @param {HTMLTextAreaElement} text
 */
function enterOnItem(id, text) {
	const value = text.value;
	if (value.trim() === "") {
		fresh.delete(id);
		sync.deleteItem(id);
		add.focus();
		return;
	}
	const head = value.slice(0, text.selectionStart).trimEnd();
	const tail = value.slice(text.selectionEnd).trimStart();
	if (head === "" && text.selectionEnd === 0) {
		// At the very start, an empty item goes above, and the cursor stays.
		moving = true;
		sync.insertItem(uuid(), "", id, true);
		if (document.activeElement !== text) text.focus();
		text.setSelectionRange(0, 0);
		moving = false;
		return;
	}
	if (head !== value) {
		setValue(text, head);
		showLink(/** @type {HTMLLIElement} */ (text.closest("li")), head);
		grow(text);
		sync.setText(id, head);
	}
	const next = uuid();
	if (tail === "") fresh.add(next);
	moving = true;
	sync.insertItem(next, tail, id);
	moving = false;
	const nextText = /** @type {HTMLTextAreaElement | undefined} */ (rows.get(next)?.querySelector(".item__text"));
	if (nextText) {
		nextText.focus();
		nextText.setSelectionRange(0, 0);
	}
}

/**
 * Moves an item to a place in display order and keeps the cursor in its
 * text, if it was there. Announces the new place.
 * @param {string} id @param {number} to @param {HTMLTextAreaElement | null} focused
 */
function moveItem(id, to, focused) {
	const start = focused?.selectionStart ?? 0;
	const end = focused?.selectionEnd ?? 0;
	moving = true;
	const moved = sync.moveTo(id, to);
	if (!moved) render();
	if (focused && document.activeElement !== focused) {
		focused.focus();
		focused.setSelectionRange(start, end);
	}
	moving = false;
	if (moved) announcePlace(id);
}

/** @param {string} id */
function announcePlace(id) {
	const order = sync.list();
	announce(`Moved to ${order.findIndex((i) => i.id === id) + 1} of ${order.length}`);
}

/**
 * Closes a dialog when a click starts and ends outside it, on the backdrop,
 * as Done would. A drag that starts inside, such as selecting text, doesn't.
 * While a text field in it has focus, the click only leaves the field, so a
 * tap to hide a phone's keyboard doesn't close the dialog. keep can hold it
 * open, such as while there's unsent text.
 * @param {HTMLDialogElement} dialog @param {() => boolean} [keep]
 */
function closeOnBackdrop(dialog, keep = () => false) {
	/** @param {MouseEvent} e */
	const onBackdrop = (e) => e.target === dialog && outside(e.clientX, e.clientY, dialog.getBoundingClientRect());
	let started = false;
	dialog.addEventListener("pointerdown", (e) => (started = onBackdrop(e)));
	dialog.addEventListener("click", (e) => {
		if (!started || !onBackdrop(e)) return;
		started = false;
		const field = document.activeElement;
		if (field instanceof HTMLInputElement && field.type !== "checkbox" && field.type !== "radio" && dialog.contains(field)) {
			field.blur();
			return;
		}
		if (!keep()) dialog.close("close");
	});
}

/** @param {string} text */
function announce(text) {
	const el = $("announce");
	// Clearing first makes a repeated message speak again.
	el.textContent = "";
	requestAnimationFrame(() => (el.textContent = text));
}

// Dragging by the grip. Pointer events cover touch, pen, and mouse. The
// dragged row never leaves the DOM, because that would end the pointer
// capture; its neighbors move around it instead.

const EDGE = 48; // px from the window's edge where dragging scrolls
const SCROLL_STEP = 8; // px per frame

const HOLD_MS = 300; // how long a touch rests on the grip before it drags
const HOLD_SLOP = 8; // px a finger can drift during the hold

/**
 * A touch on a grip waiting to become a drag. stop ends it, and by default
 * applies row order that polls brought meanwhile.
 * @type {{pointerId: number, stop: (reorder?: boolean) => void} | null}
 */
let hold = null;

/**
 * A mouse drags at once. A finger or pen drags after resting on the grip,
 * so a swipe that starts on it scrolls the page instead (v0.12.1).
 * @param {PointerEvent} e @param {string} id @param {HTMLLIElement} li @param {HTMLElement} grip
 */
function pressGrip(e, id, li, grip) {
	if (drag || hold || !e.isPrimary || e.button !== 0 || !canEditItems()) return;
	// Keeps focus, and the phone keyboard, where they are. Scrolling is up to
	// touch-action, so swipes still scroll.
	e.preventDefault();
	if (e.pointerType === "mouse") {
		startDrag(e.pointerId, e.clientY, id, li, grip);
		return;
	}
	const { pointerId, clientX: x0, clientY: y0 } = e;
	let y = y0;
	/** @param {PointerEvent} m */
	const onMove = (m) => {
		if (m.pointerId !== pointerId) return;
		y = m.clientY;
		if (Math.hypot(m.clientX - x0, m.clientY - y0) > HOLD_SLOP) stop();
	};
	/** @param {PointerEvent} m */
	const onEnd = (m) => m.pointerId === pointerId && stop();
	const timer = setTimeout(() => {
		// The row stays under the finger; the drag takes over the order.
		stop(false);
		if (!li.isConnected || !canEditItems()) return;
		if (startDrag(pointerId, y, id, li, grip)) navigator.vibrate?.(10);
	}, HOLD_MS);
	function stop(reorder = true) {
		clearTimeout(timer);
		grip.removeEventListener("pointermove", onMove);
		grip.removeEventListener("pointerup", onEnd);
		grip.removeEventListener("pointercancel", onEnd);
		hold = null;
		if (reorder) render();
	}
	grip.addEventListener("pointermove", onMove);
	grip.addEventListener("pointerup", onEnd);
	grip.addEventListener("pointercancel", onEnd);
	hold = { pointerId, stop };
}

/**
 * Returns whether the drag started.
 * @param {number} pointerId @param {number} clientY @param {string} id @param {HTMLLIElement} li @param {HTMLElement} grip
 */
function startDrag(pointerId, clientY, id, li, grip) {
	try {
		grip.setPointerCapture(pointerId);
	} catch {
		return false; // the pointer already ended
	}
	const top = li.getBoundingClientRect().top;
	drag = { id, li, grip, pointerId, grab: clientY - top, y: clientY, shift: 0, frame: 0 };
	li.classList.add("item--dragging");
	li.parentElement?.classList.add("items--dragging");
	grip.addEventListener("pointermove", onDragMove);
	grip.addEventListener("pointerup", onDragEnd);
	grip.addEventListener("pointercancel", cancelDrag);
	grip.addEventListener("lostpointercapture", cancelDrag);
	addEventListener("keydown", onDragKey);
	drag.frame = requestAnimationFrame(dragFrame);
	return true;
}

/** @param {PointerEvent} e */
function onDragMove(e) {
	if (!drag || e.pointerId !== drag.pointerId) return;
	drag.y = e.clientY;
	layoutDrag();
}

/** Scrolls near the window's edges while a drag holds still there. */
function dragFrame() {
	if (!drag) return;
	if (drag.y < EDGE) scrollBy(0, -SCROLL_STEP);
	else if (drag.y > innerHeight - EDGE) scrollBy(0, SCROLL_STEP);
	layoutDrag();
	drag.frame = requestAnimationFrame(dragFrame);
}

/** Moves neighbors past the dragged row as its middle crosses theirs, then puts the row under the pointer. */
function layoutDrag() {
	const d = drag;
	if (!d) return;
	const { li } = d;
	// Checked items sit in their own list when they sort last, so a row's
	// siblings are always in its group; a held row counts as unchecked.
	/** @param {Element | null} el */
	const sameGroup = (el) => !!el;
	const natural = () => li.getBoundingClientRect().top - d.shift;
	const middle = () => d.y - d.grab + li.offsetHeight / 2;
	for (;;) {
		const prev = li.previousElementSibling;
		const next = li.nextElementSibling;
		const ul = /** @type {HTMLUListElement} */ (li.parentElement);
		// Moving a row can blur its field, which isn't the person leaving it.
		moving = true;
		if (prev && sameGroup(prev) && middle() < mid(prev)) {
			ul.insertBefore(prev, li.nextElementSibling);
		} else if (next && sameGroup(next) && middle() > mid(next)) {
			ul.insertBefore(next, li);
		} else {
			moving = false;
			break;
		}
		moving = false;
		li.style.transform = "";
		d.shift = 0;
	}
	d.shift = d.y - d.grab - natural();
	li.style.transform = `translateY(${d.shift}px)`;
}

/** @param {Element} el */
function mid(el) {
	const r = el.getBoundingClientRect();
	return r.top + r.height / 2;
}

/** @param {PointerEvent} e */
function onDragEnd(e) {
	if (!drag || e.pointerId !== drag.pointerId) return;
	const { id, li } = drag;
	// Anchor on the row below in the same group, not an index: a poll during
	// the drag can add items that aren't placed in the page yet.
	let before = "";
	for (let el = li.nextElementSibling; el; el = el.nextElementSibling) {
		const other = /** @type {HTMLElement} */ (el).dataset.id ?? "";
		if (sync.items.has(other)) {
			before = other;
			break;
		}
	}
	endDrag();
	moving = true;
	const moved = sync.moveBefore(id, before);
	moving = false;
	render();
	if (moved) announcePlace(id);
}

function cancelDrag() {
	if (!drag) return;
	endDrag();
	render();
}

/** @param {KeyboardEvent} e */
function onDragKey(e) {
	if (e.key === "Escape") cancelDrag();
}

function endDrag() {
	if (!drag) return;
	const { li, grip, frame } = drag;
	drag = null;
	cancelAnimationFrame(frame);
	grip.removeEventListener("pointermove", onDragMove);
	grip.removeEventListener("pointerup", onDragEnd);
	grip.removeEventListener("pointercancel", cancelDrag);
	grip.removeEventListener("lostpointercapture", cancelDrag);
	removeEventListener("keydown", onDragKey);
	li.style.transform = "";
	li.classList.remove("item--dragging");
	for (const ul of [items, checkedItems]) ul.classList.remove("items--dragging");
}

/** Shows the open-link button when the item's text holds a web address. @param {HTMLLIElement} li @param {string} text */
function showLink(li, text) {
	const a = /** @type {HTMLAnchorElement} */ (li.querySelector(".item__link"));
	const url = firstLink(text);
	if ((a.getAttribute("href") ?? "") !== url) {
		if (url) {
			a.href = url;
			// Name the site, so people can see where it goes before they tap.
			const host = new URL(url).host;
			a.title = host;
			a.setAttribute("aria-label", `Open ${host} in a new tab`);
		} else {
			a.removeAttribute("href");
		}
	}
	a.hidden = !url;
}

/** @param {HTMLTextAreaElement | HTMLInputElement} el */
function focusEnd(el) {
	el.focus();
	el.setSelectionRange(el.value.length, el.value.length);
}

/** The list's style; only checkbox lists show checks and their options. */
function style() {
	return sync.options.style ?? "checkbox";
}

/** Whether this person can add, edit, and remove items: the owner, or a shared person on a collab list. */
function canEditItems() {
	return sync.role !== "shared" || !!sync.options.collab;
}

/** The role and item editing the page is set up for; render switches when the server's change. */
let shownMode = "";

/** Sets the page up for the owner or for a shared person, with or without collab. */
function applyRole() {
	const editItems = canEditItems();
	shownMode = `${sync.role}:${editItems}`;
	const sharedView = sync.role === "shared";
	title.readOnly = sharedView;
	$("add-row").hidden = !editItems;
	if (!editItems) hideUndo();
	$("share").hidden = sharedView;
	add.disabled = !editItems;
	/** @type {HTMLButtonElement} */ ($("options")).disabled = false;
	/** @type {HTMLButtonElement} */ ($("share")).disabled = sharedView;
	// Options holds only what this person can do (D145).
	const shows = optionsFor(sync.role, !!sync.options.collab);
	optionsDialog.querySelectorAll("[data-for]").forEach((el) => {
		/** @type {HTMLElement} */ (el).hidden = !shows[/** @type {"owner" | "editor" | "shared"} */ (/** @type {HTMLElement} */ (el).dataset.for)];
	});
	showDeleteChecked();
	showSharedBy();
	for (const li of rows.values()) {
		/** @type {HTMLTextAreaElement} */ (li.querySelector(".item__text")).readOnly = !editItems;
		/** @type {HTMLButtonElement} */ (li.querySelector(".item__delete")).hidden = !editItems;
		/** @type {HTMLElement} */ (li.querySelector(".item__grip")).hidden = !editItems;
	}
	if (!editItems) {
		hold?.stop(false);
		cancelDrag();
	}
}

/** Delete checked items shows in Options for people who edit items, when something is checked. */
function showDeleteChecked() {
	$("delete-checked").hidden = !canEditItems() || !sync.list().some((i) => i.checked);
}

/**
 * Tells a shared person who shared the list at the top and, below the list,
 * when the owner hides shared people's checks, that the owner won't see theirs.
 */
function showSharedBy() {
	const sharedView = sync.role === "shared";
	const by = $("shared-by");
	const checks = style() === "checkbox";
	const can = sync.options.collab
		? checks ? "You can add, edit, and check items." : "You can add and edit items."
		: checks ? "You can check items off." : "You can view it.";
	const byText = sharedView ? `Shared by ${sync.owner}. ${can}` : "";
	if (by.textContent !== byText) by.textContent = byText;
	by.hidden = !sharedView;

	// "Which items" rather than "what": the owner can sometimes tell an item
	// was taken (D97), just not who took it or when.
	const note = $("shared-note");
	let noteText = "";
	if (sharedView && checks && sync.options.hideSharedChecks) {
		noteText = sync.options.christmas
			? `${sync.owner} won't see which items you check, so you can pick a gift without spoiling the surprise. Anyone else this list is shared with can, so you won't pick the same thing.`
			: `${sync.owner} won't see which items you check. Anyone else this list is shared with can.`;
	}
	if (note.textContent !== noteText) note.textContent = noteText;
	note.hidden = !noteText;
}

/** Shows when the list was created and last edited. */
function showDates() {
	const el = $("dates");
	const text = describeDates(sync.createdAt, sync.editedAt, new Date());
	if (el.textContent !== text) el.textContent = text;
	el.hidden = !text;
}

function render() {
	if (loaded && `${sync.role}:${canEditItems()}` !== shownMode) applyRole();
	showTagsValue();
	showArchive();
	showSharedBy();
	showDates();
	main.dataset.style = style();
	// Christmas mode is a check option, so it's off on bullet and number lists.
	const christmas = !!sync.options.christmas && style() === "checkbox";
	document.documentElement.classList.toggle("christmas", christmas);
	// The browser bar matches the page. Keep these in step with app.css and layout.html.
	$("theme-color").setAttribute("content", christmas ? "#fbf5ea" : "#041e42");
	// A focused field still takes remote changes, unless it has its own unsent edit.
	if (document.activeElement !== title || !sync.isPending("list", "name")) setValue(title, sync.name);

	const seen = new Set();
	const held = sync.held;
	// Holds only last while checked items sort last.
	if (!sync.options.checkedLast && held.size) letGo();
	const all = sync.list();
	// With checked items last, they get their own list under a heading. An
	// item whose stroke is still drawing stays with the unchecked ones.
	const grouped = sync.options.checkedLast && all.some((i) => i.checked && !held.has(i.id));
	/** @type {HTMLLIElement[]} */
	const order = [];
	/** @type {HTMLLIElement[]} */
	const checkedOrder = [];
	for (const item of all) {
		seen.add(item.id);
		let li = rows.get(item.id);
		const created = !li;
		if (!li) {
			li = makeRow(item.id);
			rows.set(item.id, li);
		}
		const box = /** @type {HTMLInputElement} */ (li.querySelector(".item__check"));
		const text = /** @type {HTMLTextAreaElement} */ (li.querySelector(".item__text"));
		box.checked = item.checked;
		// Checked items stay in place, faded, with the pen stroke through them.
		li.classList.toggle("item--checked", item.checked);
		const changed = (document.activeElement !== text || !sync.isPending(item.id, "text")) && setValue(text, item.text);
		showLink(li, text.value);
		// Only a checked item's copy holds text, so find in page doesn't match each item twice.
		pen(li, item.checked ? text.value : "");
		const marker = /** @type {HTMLElement} */ (li.querySelector(".item__marker"));
		const mark = style() === "number" ? `${order.length + checkedOrder.length + 1}.` : style() === "bullet" ? "•" : "";
		if (marker.textContent !== mark) marker.textContent = mark;
		// A number is part of the item for a screen reader; a bullet isn't.
		marker.toggleAttribute("aria-hidden", style() !== "number");
		(grouped && item.checked && !held.has(item.id) ? checkedOrder : order).push(li);
		if (created || changed) requestAnimationFrame(() => grow(text));
	}
	for (const [id, li] of rows) {
		if (!seen.has(id)) {
			if (drag?.id === id) endDrag();
			li.remove();
			rows.delete(id);
			fresh.delete(id);
		}
	}
	showDeleteChecked();
	// A drag, or a hold that may become one, owns the row order until it ends.
	if (!drag && !hold) {
		place(items, order);
		place(checkedItems, checkedOrder);
		$("checked-heading").hidden = !grouped;
		checkedItems.hidden = !grouped;
	}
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

/**
 * Leaves the page once queued edits land, or after a short wait. A list of
 * the owner's that ended up with no title and no items is discarded; the
 * server keeps it if it isn't empty there, such as when it's shared.
 */
async function leave() {
	addFromRow();
	sync.flushAll();
	await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	const saved = sync.seen > 0 || sync.written > 0;
	if (saved && sync.role === "owner" && sync.name === "" && sync.items.size === 0 && sync.queue.length === 0) {
		await fetch(`${apiPath}?empty=1`, { method: "DELETE" }).catch(() => null);
	}
	location.assign(indexURL());
}

for (const id of ["back", "list-back"]) {
	$(id).addEventListener("click", (e) => {
		e.preventDefault();
		leave();
	});
}
// A tab that closes can't wait for the queue, so send what's left at once.
// An empty item made by Enter goes with it.
addEventListener("pagehide", () => {
	for (const id of fresh) if (sync.items.get(id)?.text.trim() === "") sync.deleteItem(id);
	fresh.clear();
	sync.sendAllNow();
});

// Undo, deleting checked items, and the trash.

const undoBar = $("undo-bar");
/** The items the bar would put back, and its timer. @type {{items: import("./sync.js").Item[], timer: any} | null} */
let undoing = null;

/**
 * Shows the Undo bar for items just deleted. It goes after UNDO_MS, but
 * waits while the pointer or focus is in it. A new delete replaces it.
 * @param {import("./sync.js").Item[]} gone
 */
function offerUndo(gone) {
	// An item that's empty or only spaces is deleted for good, by the
	// server's rule, so there's nothing to bring back.
	const kept = gone.filter((i) => !/^ *$/.test(i.text));
	if (kept.length === 0) return;
	const text = kept.length === 1 ? `Deleted “${kept[0].text}”` : `Deleted ${kept.length} items`;
	showBar(text, kept);
	announce(`${text}. Undo is at the bottom of the page.`);
}

/**
 * Shows a message in the bar, without Undo, such as when a restore fails.
 * @param {string} text
 */
function tellBar(text) {
	showBar(text, []);
	announce(text);
}

/** @param {string} text @param {import("./sync.js").Item[]} back */
function showBar(text, back) {
	hideUndo();
	$("undo-text").textContent = text;
	$("undo").hidden = back.length === 0;
	undoBar.hidden = false;
	document.body.classList.add("undoing");
	const state = { items: back, timer: /** @type {any} */ (0) };
	undoing = state;
	const wait = () => {
		if (undoing !== state) return;
		state.timer = setTimeout(() => (undoBar.matches(":hover, :focus-within") ? wait() : hideUndo()), UNDO_MS);
	};
	wait();
}

function hideUndo() {
	if (undoing) clearTimeout(undoing.timer);
	undoing = null;
	undoBar.hidden = true;
	document.body.classList.remove("undoing");
}

$("undo").addEventListener("click", () => {
	if (!undoing || undoing.items.length === 0) return;
	const { items: back } = undoing;
	hideUndo();
	sync.restore(back);
	announce(back.length === 1 ? "Restored" : `Restored ${back.length} items`);
	const first = /** @type {HTMLTextAreaElement | null | undefined} */ (rows.get(back[0].id)?.querySelector(".item__text"));
	if (first) focusEnd(first);
});

$("delete-checked").addEventListener("click", () => {
	optionsDialog.close();
	offerUndo(sync.deleteChecked());
	// The button hides once nothing is checked, so focus goes to Undo.
	if (!undoBar.hidden) $("undo").focus();
});

/** @type {HTMLDialogElement} */
const trashDialog = $("trash-dialog");
closeOnBackdrop(trashDialog);
const trashList = $("trash-items");
const trashNote = $("trash-note");

/** @param {string} text @param {"" | "error"} [state] */
function trashSays(text, state = "") {
	trashNote.textContent = text;
	trashNote.dataset.state = state;
}

async function loadTrash() {
	// Deletes still waiting to send belong in the trash.
	sync.flushAll();
	await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	const res = await fetch(`${apiPath}/trash`).catch(() => null);
	// A list that isn't saved yet has nothing in its trash.
	if (res?.status === 404) {
		trashList.replaceChildren();
		trashSays("Nothing in the trash.");
		return;
	}
	if (!res?.ok) {
		trashSays("Couldn't load the trash. Try again.", "error");
		return;
	}
	/** @type {{items: {id: string, text: string, deletedAt: number}[]}} */
	const data = await res.json();
	trashSays(data.items.length === 0 ? "Nothing in the trash." : "");
	const now = new Date();
	trashList.replaceChildren(
		...data.items.map((it) => {
			const li = document.createElement("li");
			li.className = "share__person trash__item";
			const text = document.createElement("span");
			text.className = "trash__text";
			text.textContent = it.text;
			const when = document.createElement("span");
			when.className = "trash__when";
			when.textContent = describeDeleted(it.deletedAt, now);
			text.append(when);
			const restore = document.createElement("button");
			restore.type = "button";
			restore.className = "button button--quiet";
			restore.textContent = "Restore";
			restore.setAttribute("aria-label", `Restore ${it.text}`);
			restore.addEventListener("click", async () => {
				restore.disabled = true;
				const res = await fetch(`${apiPath}/trash/restore`, {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ ids: [it.id] }),
				}).catch(() => null);
				if (res?.ok) {
					li.remove();
					trashSays(`Restored “${it.text}”.`);
					poll();
					return;
				}
				restore.disabled = false;
				trashSays(res?.status === 409 ? "The list is full. Delete something first." : "Couldn't restore it. Try again.", "error");
			});
			li.append(text, restore);
			return li;
		}),
	);
}

$("open-trash").addEventListener("click", () => {
	optionsDialog.close();
	trashList.replaceChildren();
	trashSays("Loading…");
	trashDialog.showModal();
	loadTrash();
});

// Options, for everyone, holding what each person can do (D145). The
// sharing options sit in Share (D144) but save with the rest.

closeOnBackdrop(optionsDialog);
/** @type {HTMLInputElement} */
const optHideShared = $("opt-hide-shared");
/** @type {HTMLInputElement} */
const optHideOwner = $("opt-hide-owner");
/** @type {HTMLInputElement} */
const optCheckedLast = $("opt-checked-last");
/** @type {HTMLInputElement} */
const optCollab = $("opt-collab");
/** @type {HTMLInputElement} */
const optPin = $("opt-pin");

/** Saves a new list, so it exists before it gets options, a pin, tags, or an archive. Returns whether it's saved. */
async function ensureListSaved() {
	if (sync.seen === 0 && sync.written === 0) {
		sync.setName(sync.name);
		sync.flushAll();
		await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	}
	return sync.seen > 0 || sync.written > 0;
}

/**
 * Pin, archive, and tags are the owner's own index, not list options, so
 * they go through the index's bulk route (D120, D146). Returns the response.
 * They don't change the list's version, so marksGen counts them instead:
 * a poll that left before one of these writes keeps the local values.
 * @param {string} action @param {string} [tag]
 */
async function bulkThis(action, tag = "") {
	if (!(await ensureListSaved())) return null;
	const res = await fetch("/api/lists/bulk", {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ ids: [listId], action, tag }),
	}).catch(() => null);
	if (res?.ok) marksGen++;
	return res;
}

optPin.addEventListener("change", async () => {
	const want = optPin.checked;
	const res = await bulkThis(want ? "pin" : "unpin");
	if (res?.ok) {
		sync.pinned = want;
		optionsSaid("Saved");
	} else {
		optPin.checked = !want;
		optionsFailed("Couldn't save that option. Try again.");
	}
});

/** Options offers Archive list, or Unarchive list on an archived one. */
function showArchive() {
	$("archive-list").textContent = sync.archived ? "Unarchive list" : "Archive list";
}

$("archive-list").addEventListener("click", async () => {
	/** @type {HTMLButtonElement} */
	const button = $("archive-list");
	const want = !sync.archived;
	button.disabled = true;
	const res = await bulkThis(want ? "archive" : "unarchive");
	button.disabled = false;
	if (!res?.ok) {
		optionsFailed(want ? "Couldn't archive the list. Try again." : "Couldn't unarchive the list. Try again.");
		return;
	}
	sync.archived = want;
	showArchive();
	if (!want) {
		optionsSaid("Unarchived");
		return;
	}
	// Archiving returns to the index. Not through leave(), which would
	// discard a blank list the person just chose to keep.
	sync.flushAll();
	await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	location.assign(indexURL());
});
/** @type {HTMLInputElement} */
const optChristmas = $("opt-christmas");
/** @type {HTMLDialogElement} */
const shareDialogEl = $("share-dialog");

/** The note in whichever dialog holds the option: Share, or Options. */
function optionsNote() {
	return shareDialogEl.open ? $("share-options-note") : $("options-note");
}

/** Shows a quiet result from the options. @param {string} text */
function optionsSaid(text) {
	const n = optionsNote();
	n.textContent = text;
	n.dataset.state = "";
}

/**
 * Shows an error from the options. A save can fail after the dialog closed,
 * so then it shows in the bar at the bottom instead.
 * @param {string} text
 */
function optionsFailed(text) {
	const n = optionsNote();
	n.textContent = text;
	n.dataset.state = "error";
	if (!optionsDialog.open && !shareDialogEl.open) tellBar(text);
}
// Export after pending edits land, so they're in the file.
$("export").addEventListener("click", async (e) => {
	e.preventDefault();
	if (sync.seen === 0 && sync.written === 0) {
		optionsFailed("Add something to the list first.");
		return;
	}
	sync.flushAll();
	await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
	// Fetch first, so an error shows here instead of replacing the page.
	const res = await fetch(`${apiPath}/export`).catch(() => null);
	if (!res?.ok) {
		optionsFailed("Couldn't export the list. Try again.");
		return;
	}
	const url = URL.createObjectURL(await res.blob());
	const a = document.createElement("a");
	a.href = url;
	a.download = filenameFrom(res.headers.get("Content-Disposition") ?? "");
	a.click();
	// Revoking at once can cancel the download in some browsers.
	setTimeout(() => URL.revokeObjectURL(url), 1000);
});

// Copies what export would download. Safari allows a copy after a fetch
// only through a ClipboardItem given a promise, made during the click.
$("copy-markdown").addEventListener("click", async () => {
	if (sync.seen === 0 && sync.written === 0) {
		optionsFailed("Add something to the list first.");
		return;
	}
	sync.flushAll();
	const markdown = (async () => {
		await Promise.race([sync.whenIdle(), new Promise((ok) => setTimeout(ok, LEAVE_WAIT_MS))]);
		const res = await fetch(`${apiPath}/export`);
		if (!res.ok) throw new Error(`export: ${res.status}`);
		return res.text();
	})();
	// Handled below; this keeps a rejection from going unhandled meanwhile.
	markdown.catch(() => null);
	try {
		if (typeof ClipboardItem !== "undefined" && navigator.clipboard?.write) {
			const blob = markdown.then((t) => new Blob([t], { type: "text/plain" }));
			await navigator.clipboard.write([new ClipboardItem({ "text/plain": blob })]);
		} else {
			await navigator.clipboard.writeText(await markdown);
		}
		optionsSaid("Copied.");
	} catch {
		optionsFailed("Couldn't copy the list. Try again, or use Export.");
	}
});

/** Reads the download name the server chose. @param {string} header */
function filenameFrom(header) {
	const star = /filename\*=UTF-8''([^;]+)/.exec(header);
	if (star) {
		try {
			return decodeURIComponent(star[1]);
		} catch {
			// Fall through to the plain name.
		}
	}
	return /filename="([^"]+)"/.exec(header)?.[1] ?? "list.md";
}

/** Sets every option's control from the list, for Options and for Share. */
function fillOptions() {
	optHideShared.checked = sync.options.hideSharedChecks;
	optHideOwner.checked = sync.options.hideOwnerChecks;
	optCheckedLast.checked = sync.options.checkedLast;
	optChristmas.checked = !!sync.options.christmas;
	optCollab.checked = !!sync.options.collab;
	optPin.checked = sync.pinned;
	for (const r of styleRadios) r.checked = r.value === style();
	showCheckOptions();
	syncChristmasBox();
	showTagsValue();
	showArchive();
	$("options-note").textContent = "";
	$("share-options-note").textContent = "";
}

$("options").addEventListener("click", () => {
	fillOptions();
	optionsDialog.showModal();
});

/** @type {HTMLInputElement[]} */
const styleRadios = [...optionsDialog.querySelectorAll("input[name=style]")].map((el) => /** @type {HTMLInputElement} */ (el));

/** The chosen style in the dialog. @returns {"checkbox" | "bullet" | "number"} */
function chosenStyle() {
	const v = styleRadios.find((r) => r.checked)?.value;
	return v === "bullet" || v === "number" ? v : "checkbox";
}

/** Bullet and number lists hide the check options, in Options and Share; their values are kept. */
function showCheckOptions() {
	const checks = chosenStyle() === "checkbox";
	document.querySelectorAll(".options__check").forEach((el) => /** @type {HTMLElement} */ (el).hidden = !checks);
}

// Tags on this one list (D146): the person's tags with plain checkboxes, and a field for a new one.

/** @type {HTMLDialogElement} */
const tagsDialog = $("tags-dialog");
closeOnBackdrop(tagsDialog);
const tagsNote = $("tags-note");

/** Options' Tags row shows the list's tags, or None. */
function showTagsValue() {
	$("tags-value").textContent = sync.tags.length ? sync.tags.join(", ") : "None";
}

/** The person's tags from the page, plus this list's, without repeats, in order. */
function allTags() {
	const seen = new Map();
	const fromPage = ($("tags-list").dataset.tags ?? "").split("\n").filter(Boolean);
	for (const t of [...fromPage, ...sync.tags]) if (!seen.has(t.toLowerCase())) seen.set(t.toLowerCase(), t);
	return [...seen.values()].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()));
}

/** @param {number | undefined} status */
function tagFailText(status) {
	if (status === 409) return "That goes past a limit: 10 tags on a list, or 100 tags in all.";
	if (status === 400) return "A tag is up to 30 characters of plain text.";
	return "Couldn't save that tag. Try again.";
}

/** @param {string} tag @param {boolean} on */
async function setTag(tag, on) {
	const res = await bulkThis(on ? "tag" : "untag", tag);
	if (!res?.ok) {
		tagsNote.textContent = tagFailText(res?.status);
		return false;
	}
	tagsNote.textContent = "";
	// The server keeps the spelling the person already uses for a tag.
	const known = allTags().find((t) => t.toLowerCase() === tag.toLowerCase()) ?? tag;
	const rest = sync.tags.filter((t) => t.toLowerCase() !== tag.toLowerCase());
	sync.tags = on ? [...rest, known] : rest;
	showTagsValue();
	return true;
}

function showTags() {
	$("tags-list").replaceChildren(
		...allTags().map((tag) => {
			const li = document.createElement("li");
			const label = document.createElement("label");
			const box = document.createElement("input");
			box.type = "checkbox";
			box.checked = sync.tags.some((t) => t.toLowerCase() === tag.toLowerCase());
			box.addEventListener("change", async () => {
				box.disabled = true;
				if (!(await setTag(tag, box.checked))) box.checked = !box.checked;
				box.disabled = false;
			});
			label.append(box, ` ${tag}`);
			li.append(label);
			return li;
		}),
	);
}

$("open-tags").addEventListener("click", () => {
	optionsDialog.close();
	tagsNote.textContent = "";
	showTags();
	tagsDialog.showModal();
});

$("tags-form").addEventListener("submit", async (/** @type {SubmitEvent} */ e) => {
	e.preventDefault();
	/** @type {HTMLInputElement} */
	const input = $("tags-new");
	const tag = input.value.trim();
	if (!tag) return;
	if (await setTag(tag, true)) {
		input.value = "";
		showTags();
	}
});

/** Christmas mode is a sub-option of hiding others' checks, for gift lists. */
function syncChristmasBox() {
	if (!optHideShared.checked) optChristmas.checked = false;
	optChristmas.disabled = !optHideShared.checked;
}

async function saveOptions() {
	syncChristmasBox();
	if (!(await ensureListSaved())) {
		optionsFailed("Couldn't save the list yet. Check your connection and try again.");
		return;
	}
	const options = {
		hideSharedChecks: optHideShared.checked,
		hideOwnerChecks: optHideOwner.checked,
		checkedLast: optCheckedLast.checked,
		christmas: optChristmas.checked,
		collab: optCollab.checked,
		style: chosenStyle(),
	};
	const res = await fetch(`${apiPath}/options`, {
		method: "PUT",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify(options),
	}).catch(() => null);
	if (res?.ok) {
		optionsSaid("Saved");
		// Update the local copy now, so reopening the dialog before the next
		// poll shows the new values. Raising written makes merge drop a poll
		// that left before this change. The next poll brings the re-filtered checks.
		const data = await res.json().catch(() => ({}));
		if (typeof data.version === "number") sync.written = Math.max(sync.written, data.version);
		sync.options = options;
		// The server hides checks on bullet and number lists; hide them here
		// until the poll brings its copy, so nothing shows as checked meanwhile.
		if (options.style !== "checkbox") for (const item of sync.items.values()) item.checked = false;
		render();
		poll();
	} else {
		optionsFailed("Couldn't save that option. Try again.");
	}
}
for (const box of [optHideShared, optHideOwner, optCheckedLast, optChristmas, optCollab]) box.addEventListener("change", saveOptions);
for (const r of styleRadios) {
	r.addEventListener("change", () => {
		showCheckOptions();
		saveOptions();
	});
}

$("delete-list").addEventListener("click", () => {
	optionsDialog.close();
	confirmDelete.showModal();
});
confirmDelete.addEventListener("close", async () => {
	if (confirmDelete.returnValue !== "delete") return;
	// Polling keeps running while the delete waits, so a session restored in
	// another tab lets it go through.
	deleting = true;
	await sync.deleteList();
	location.assign(indexURL());
});

// Leaving (shared people only).

/** @type {HTMLDialogElement} */
const confirmLeave = $("confirm-leave");
const leaveNote = $("leave-note");
/** Opens the dialog. A fresh return value keeps Escape from repeating the last choice. */
function openLeave() {
	confirmLeave.returnValue = "";
	confirmLeave.showModal();
}
$("leave").addEventListener("click", () => {
	optionsDialog.close();
	leaveNote.textContent = "";
	openLeave();
});
confirmLeave.addEventListener("close", async () => {
	if (confirmLeave.returnValue !== "leave") return;
	const res = await fetch(`${apiPath}/leave`, { method: "POST" }).catch(() => null);
	if (res?.ok || res?.status === 404) {
		location.assign(indexURL());
		return;
	}
	leaveNote.textContent = "Couldn't leave the list. Try again.";
	openLeave();
});

// Sharing (owner only).

/** @type {HTMLDialogElement} */
const shareDialog = $("share-dialog");
const sharePeople = $("share-people");
const shareNote = $("share-note");
/** @type {HTMLInputElement} */
const shareEmail = $("share-email");
// An address typed but not added keeps the dialog open.
closeOnBackdrop(shareDialog, () => shareEmail.value.trim() !== "");

/** @param {string} text @param {"" | "error"} [state] */
function note(text, state = "") {
	shareNote.textContent = text;
	shareNote.dataset.state = state;
}

async function loadShares() {
	const res = await fetch(`${apiPath}/shares`).catch(() => null);
	if (!res || !res.ok) {
		// A list that isn't saved yet has no shares.
		if (res?.status !== 404) note("Couldn't load who this is shared with.", "error");
		sharePeople.replaceChildren();
		return;
	}
	/** @type {{emails: string[]}} */
	const data = await res.json();
	sharePeople.replaceChildren(
		...data.emails.map((email) => {
			const li = document.createElement("li");
			li.className = "share__person";
			const name = document.createElement("span");
			name.textContent = email;
			const remove = document.createElement("button");
			remove.type = "button";
			remove.className = "button button--quiet";
			remove.textContent = "Remove";
			remove.setAttribute("aria-label", `Stop sharing with ${email}`);
			remove.addEventListener("click", async () => {
				const r = await fetch(`${apiPath}/shares/${encodeURIComponent(email)}`, { method: "DELETE" }).catch(() => null);
				if (r?.ok) note(`Stopped sharing with ${email}.`);
				else note("Couldn't remove them. Try again.", "error");
				loadShares();
			});
			li.append(name, remove);
			return li;
		}),
	);
}

$("share").addEventListener("click", () => {
	note("");
	fillOptions();
	shareDialog.showModal();
	loadShares();
});

/** @type {HTMLButtonElement} */
const shareSubmit = /** @type {HTMLButtonElement} */ ($("share-form").querySelector("button[type=submit]"));

$("share-form").addEventListener("submit", async (e) => {
	e.preventDefault();
	const email = shareEmail.value.trim();
	if (!email || shareSubmit.disabled) return;
	shareSubmit.disabled = true;
	try {
		await share(email);
	} finally {
		shareSubmit.disabled = false;
	}
});

/** A new list must reach the server before it can be shared or linked. */
async function ensureSaved() {
	if (sync.seen > 0 || sync.written > 0) return true;
	note("Saving the list first…");
	sync.setName(sync.name);
	sync.flushAll();
	const saved = await Promise.race([
		sync.whenIdle().then(() => true),
		new Promise((ok) => setTimeout(() => ok(false), LEAVE_WAIT_MS)),
	]);
	if (!saved || (sync.seen === 0 && sync.written === 0)) {
		note("Couldn't save the list yet. Check your connection and try again.", "error");
		return false;
	}
	return true;
}

$("copy-link").addEventListener("click", async () => {
	// An empty list is discarded on leaving, which would break the link.
	if (sync.name === "" && sync.items.size === 0) {
		note("Add a title or an item first, so the link keeps working.", "error");
		return;
	}
	if (!(await ensureSaved())) return;
	const url = `${location.origin}/lists/${listId}`;
	try {
		await navigator.clipboard.writeText(url);
		note("Link copied.");
	} catch {
		// The clipboard can be refused, so show the link to copy by hand.
		note(`Copy this link: ${url}`);
	}
});

/** @param {string} email */
async function share(email) {
	if (!(await ensureSaved())) return;
	const res = await fetch(`${apiPath}/shares`, {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ email }),
	}).catch(() => null);
	if (!res) {
		note("Couldn't reach lister. Check your connection.", "error");
		return;
	}
	const data = await res.json().catch(() => ({}));
	if (res.ok) {
		shareEmail.value = "";
		note(data.invited ? `Shared, and sent ${email} an invite.` : `Shared with ${email}. No invite was sent this time, so copy the link and send it yourself.`);
		loadShares();
	} else if (res.status === 400) {
		note(data.error === "invalid request" ? "Enter a valid email address." : data.error, "error");
	} else if (res.status === 409) {
		note("A list can be shared with up to 20 people.", "error");
	} else {
		note("Couldn't share the list. Try again.", "error");
	}
}

addEventListener("online", () => {
	sync.retryNow();
	poll();
});
addEventListener("resize", () => {
	for (const li of rows.values()) grow(/** @type {HTMLTextAreaElement} */ (li.querySelector(".item__text")));
});

function showMissing() {
	main.querySelectorAll(":scope > :not(#missing)").forEach((el) => el.setAttribute("hidden", ""));
	hideUndo();
	$("missing").hidden = false;
	status.hidden = true;
	$("options").hidden = true;
	$("share").hidden = true;
	stopped = true;
}

let loaded = false;
let polling = false;
/** Counts this page's pin, tag, and archive writes. */
let marksGen = 0;
let stopped = false;
let deleting = false;

async function poll() {
	if (polling || stopped) return;
	polling = true;
	const gen = marksGen;
	try {
		const res = await fetch(apiPath, { headers: { "If-None-Match": `"v${sync.seen}"` } });
		if (res.status === 200 || res.status === 304) {
			// Either answer means the session works again, so resume saving.
			if (res.status === 200) {
				const data = await res.json();
				const mine = { pinned: sync.pinned, tags: sync.tags, archived: sync.archived };
				sync.merge(data);
				// A pin, tag, or archive written while this poll was out is newer than its copy.
				if (gen !== marksGen) Object.assign(sync, mine);
			}
			if (sync.signedOut) sync.retryNow();
			showStatus(sync.status);
		} else if (res.status === 404 && sync.seen > 0 && !deleting) {
			// The owner's own empty list was swept or discarded elsewhere; it
			// becomes a new list here, saved again by the next edit.
			if (sync.role === "owner" && sync.name === "" && sync.items.size === 0 && sync.queue.length === 0) sync.markUnsaved();
			else showMissing();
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
	loaded = true;
	title.disabled = false;
	applyRole();
	if (res.status === 404) add.focus();

	setInterval(() => {
		if (document.visibilityState === "visible") poll();
	}, POLL_MS);
	document.addEventListener("visibilitychange", () => {
		if (document.visibilityState === "visible") poll();
	});
}

start();
