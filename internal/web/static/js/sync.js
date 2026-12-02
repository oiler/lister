// @ts-check
// Keeps one list in step with the server. Edits apply locally at once, then
// go to the server through one ordered queue. Polls merge in without
// overwriting fields that still have a change waiting to send.

/**
 * @typedef {{id: string, text: string, checked: boolean, position: number}} Item
 * @typedef {{hideSharedChecks: boolean, hideOwnerChecks: boolean, checkedLast: boolean, christmas?: boolean, collab?: boolean, style?: "checkbox" | "bullet" | "number"}} ListOptions
 * @typedef {{id: string, name: string, version: number, items: Item[], role?: "owner" | "shared", owner?: string, options?: ListOptions, createdAt?: number, editedAt?: number, pinned?: boolean, tags?: string[], archived?: boolean}} ListData
 * @typedef {{method: "PUT" | "DELETE" | "POST", path: string, key: string, keys?: string[], drop?: boolean, body?: Record<string, unknown>, sent?: boolean}} Op
 *   keys: the items a request about several items covers, such as delete-checked; drop: it removes them.
 * @typedef {{ok: boolean, status: number, data?: any}} Result
 * @typedef {"saved" | "saving" | "offline" | "error" | "signedout"} Status
 * @typedef {{
 *   listId: string,
 *   send: (op: Op) => Promise<Result>,
 *   onChange?: () => void,
 *   onStatus?: (s: Status) => void,
 *   onGone?: () => void,
 *   onRestoreRefused?: () => void,
 *   setTimer?: (fn: () => void, ms: number) => any,
 *   clearTimer?: (t: any) => void,
 *   textDelay?: number,
 * }} Options
 */

const LIST_KEY = "list";

/**
 * The anchor for an item at its place in a display order: the next item in
 * its group, or "" for the end. Without grouping, every item is one group;
 * with it, checked and unchecked items are two (checked items last).
 * Held items count as unchecked.
 * @param {{id: string, checked: boolean}[]} order @param {string} id @param {boolean} grouped @param {Set<string>} [held]
 */
export function beforeFor(order, id, grouped, held = new Set()) {
	const at = order.findIndex((i) => i.id === id);
	/** @param {{id: string, checked: boolean}} i */
	const done = (i) => i.checked && !held.has(i.id);
	for (let k = at + 1; k < order.length; k++) {
		if (!grouped || done(order[k]) === done(order[at])) return order[k].id;
	}
	return "";
}

/**
 * The position for a new entry at index `at` of sorted positions, or null
 * when no number fits strictly between its neighbors. Matches the server's.
 * @param {number[]} pos @param {number} at
 */
export function between(pos, at) {
	if (pos.length === 0) return 1;
	/** @param {number} p @param {boolean} ok */
	const fits = (p, ok) => (ok && Number.isFinite(p) ? p : null);
	if (at === pos.length) return fits(pos[at - 1] + 1, pos[at - 1] + 1 > pos[at - 1]);
	if (at === 0) return fits(pos[0] - 1, pos[0] - 1 < pos[0]);
	const lo = pos[at - 1];
	const hi = pos[at];
	const p = lo + (hi - lo) / 2;
	return fits(p, lo < p && p < hi);
}
const MAX_BACKOFF = 30_000;

export class ListSync {
	/** @param {Options} o */
	constructor(o) {
		this.listId = o.listId;
		this.send = o.send;
		this.onChange = o.onChange ?? (() => {});
		this.onStatus = o.onStatus ?? (() => {});
		/** Called when the list turns out to exist but not for this caller. */
		this.onGone = o.onGone ?? (() => {});
		/** Called when a restore would pass the item limits; the items go again at the next poll. */
		this.onRestoreRefused = o.onRestoreRefused ?? (() => {});
		this.setTimer = o.setTimer ?? ((fn, ms) => setTimeout(fn, ms));
		this.clearTimer = o.clearTimer ?? ((t) => clearTimeout(t));
		this.textDelay = o.textDelay ?? 400;

		this.name = "";
		/** Whether the caller pinned this list to the top of their index (D120). */
		this.pinned = false;
		/** Items the page orders as unchecked for now: just checked, with their pen stroke still drawing. Every move works from this same order. @type {Set<string>} */
		this.held = new Set();
		/** The owner's own tags on this list, and whether they archived it (D146). @type {string[]} */
		this.tags = [];
		this.archived = false;
		/** The caller's role. A new list is the caller's own. @type {"owner" | "shared"} */
		this.role = "owner";
		/** The owner's email address, for a shared person. */
		this.owner = "";
		/** When the list was created and last edited, in Unix seconds; 0 until saved. */
		this.createdAt = 0;
		this.editedAt = 0;
		/** @type {ListOptions} */
		this.options = { hideSharedChecks: false, hideOwnerChecks: false, checkedLast: false, christmas: false, collab: false, style: "checkbox" };
		/** @type {Map<string, Item>} */
		this.items = new Map();
		/** Whether the server has this list, or a queued op creates it. */
		this.exists = false;
		/** Whether a request to create the list was ever sent; it may have landed. */
		this.createSent = false;
		/** The version of the last server copy merged here. Polls ask for anything newer. */
		this.seen = 0;
		/** The newest version this device's own writes produced. Older polls are stale. */
		this.written = 0;

		/** @type {Op[]} */
		this.queue = [];
		this.sending = false;
		this.backoff = 0;
		/** @type {any} */
		this.retryTimer = null;
		/** Set once the server rejects a change; stays until reload. */
		this.failed = false;
		this.signedOut = false;
		/** Set when the list exists but not for this caller; nothing more is sent. */
		this.gone = false;
		/** @type {Status} */
		this.status = "saved";
		/** Text edits waiting for a pause in typing, by key. @type {Map<string, {t: any, fn: () => void}>} */
		this.typing = new Map();
		/** @type {(() => void)[]} */
		this.idleWaiters = [];
		/** Numbers requests about several items, which get a key of their own. */
		this.batches = 0;
	}

	get base() {
		return `/api/lists/${encodeURIComponent(this.listId)}`;
	}

	/** Loads the server's copy, or null for a list that isn't saved yet. @param {ListData | null} data */
	load(data) {
		if (data) {
			this.exists = true;
			this.merge(data);
		} else {
			this.onChange();
		}
	}

	/**
	 * Treats the list as not saved, for when the server no longer has it but
	 * this page's copy is empty: the next edit creates it again.
	 */
	markUnsaved() {
		this.exists = false;
		this.createSent = false;
		this.seen = 0;
		this.written = 0;
		this.createdAt = 0;
		this.editedAt = 0;
		this.onChange();
	}

	/** Whether an item sorts with the checked ones: checked, and not held. @param {Item} i */
	done(i) {
		return i.checked && !this.held.has(i.id);
	}

	/**
	 * Items in display order: by position, with checked items last if the
	 * owner chose that. Held items order as if unchecked.
	 */
	list() {
		const last = this.options.checkedLast;
		/** @param {Item} i */
		return [...this.items.values()].sort(
			(a, b) => (last ? Number(this.done(a)) - Number(this.done(b)) : 0) || a.position - b.position || (a.id < b.id ? -1 : 1),
		);
	}

	/** @param {string} name */
	setName(name) {
		this.name = name;
		this.onChange();
		this.later(LIST_KEY, () => this.putList());
	}

	/** @param {string} id @param {string} text */
	addItem(id, text) {
		const last = Math.max(0, ...[...this.items.values()].map((i) => i.position));
		this.items.set(id, { id, text, checked: false, position: last + 1 });
		this.onChange();
		if (!this.exists) this.putList();
		// Only the owner's page asks to restore a list that's gone (v0.8.0), so a
		// shared person can't take over a list its owner deleted.
		const body = this.role === "owner" ? { text, create: true, restore: true } : { text, create: true };
		this.enqueue({ method: "PUT", path: this.itemPath(id), key: id, body });
	}

	/**
	 * Adds an item just below another one in display order, such as on
	 * Enter, or just above it. It takes the other item's check, so it stays
	 * beside it when checked items sort last.
	 * @param {string} id @param {string} text @param {string} nextTo @param {boolean} [above]
	 */
	insertItem(id, text, nextTo, above = false) {
		const order = this.list();
		const at = order.findIndex((i) => i.id === nextTo);
		const checked = at >= 0 && order[at].checked;
		/** @type {Item} */
		const item = { id, text, checked, position: 0 };
		order.splice(at < 0 ? order.length : above ? at : at + 1, 0, item);
		const before = beforeFor(order, id, this.options.checkedLast, this.held);
		item.position = this.positionBefore(id, before) ?? 0;
		this.items.set(id, item);
		this.onChange();
		if (!this.exists) this.putList();
		/** @type {Record<string, unknown>} */
		const body = { text, create: true, before };
		if (checked) body.checked = true;
		if (this.role === "owner") body.restore = true;
		this.enqueue({ method: "PUT", path: this.itemPath(id), key: id, body });
	}

	/**
	 * Moves an item to index `to` in display order. With checked items last,
	 * it stays in its group. Returns whether it moved.
	 * @param {string} id @param {number} to
	 */
	moveTo(id, to) {
		const order = this.list();
		const from = order.findIndex((i) => i.id === id);
		if (from < 0 || to < 0 || to >= order.length || to === from) return false;
		const grouped = this.options.checkedLast;
		const [item] = order.splice(from, 1);
		order.splice(to, 0, item);
		if (grouped && order.some((it, i) => i > 0 && this.done(order[i - 1]) && !this.done(it))) return false;
		return this.moveBefore(id, beforeFor(order, id, grouped, this.held));
	}

	/**
	 * Moves an item just before another, or to the end for "". Returns
	 * whether it moved. The caller keeps it in its group.
	 * @param {string} id @param {string} before
	 */
	moveBefore(id, before) {
		const item = this.items.get(id);
		if (!item || before === id) return false;
		if (beforeFor(this.list(), id, this.options.checkedLast, this.held) === before) return false;
		const pos = this.positionBefore(id, before);
		if (pos === null) return false;
		item.position = pos;
		this.onChange();
		this.enqueue({ method: "PUT", path: this.itemPath(id), key: id, body: { before } });
		return true;
	}

	/** @param {string} id @param {string} text */
	setText(id, text) {
		const item = this.items.get(id);
		if (!item) return;
		item.text = text;
		this.onChange();
		this.later(id, () => this.enqueue({ method: "PUT", path: this.itemPath(id), key: id, body: { text: item.text } }));
	}

	/** @param {string} id @param {boolean} checked */
	setChecked(id, checked) {
		const item = this.items.get(id);
		if (!item) return;
		this.flush(id);
		item.checked = checked;
		this.onChange();
		this.enqueue({ method: "PUT", path: this.itemPath(id), key: id, body: { checked } });
	}

	/**
	 * Deletes an item, to the trash on the server. Returns the item as it
	 * was, for Undo, or null if it isn't here.
	 * @param {string} id
	 */
	deleteItem(id) {
		const item = this.items.get(id);
		if (!item) return null;
		this.flush(id);
		this.items.delete(id);
		this.onChange();
		this.enqueue({ method: "DELETE", path: this.itemPath(id), key: id });
		return { ...item };
	}

	/**
	 * Deletes every item that shows as checked here, in one request. The
	 * server deletes only those it agrees are checked for this person.
	 * Returns the items as they were, for Undo.
	 */
	deleteChecked() {
		const gone = this.list().filter((i) => i.checked);
		if (gone.length === 0) return [];
		const ids = gone.map((i) => i.id);
		for (const id of ids) {
			this.flush(id);
			this.items.delete(id);
		}
		this.onChange();
		this.enqueue({ method: "POST", path: `${this.base}/delete-checked`, key: `batch:${++this.batches}`, keys: ids, drop: true, body: { ids } });
		return gone.map((i) => ({ ...i }));
	}

	/**
	 * Undo: puts deleted items back as they were. A delete that hasn't been
	 * sent is taken out of the queue instead, so nothing reaches the server;
	 * the rest are restored from the trash.
	 * @param {Item[]} items
	 */
	restore(items) {
		/** @type {string[]} */
		const ids = [];
		for (const item of items) {
			if (this.items.has(item.id)) continue;
			this.items.set(item.id, { ...item });
			if (!this.unqueueDelete(item.id)) ids.push(item.id);
		}
		this.onChange();
		if (ids.length > 0) {
			this.enqueue({ method: "POST", path: `${this.base}/trash/restore`, key: `batch:${++this.batches}`, keys: ids, body: { ids } });
		} else {
			this.setStatus();
			this.checkIdle();
		}
	}

	/**
	 * Takes an item out of an unsent delete. Returns whether it found one.
	 * @param {string} id
	 */
	unqueueDelete(id) {
		const at = this.queue.findIndex((op) => !op.sent && op.drop && op.keys?.includes(id));
		if (at >= 0) {
			const op = this.queue[at];
			op.keys = op.keys?.filter((k) => k !== id);
			op.body = { ids: op.keys };
			if (op.keys?.length === 0) this.queue.splice(at, 1);
			return true;
		}
		const single = this.queue.findIndex((op) => !op.sent && op.method === "DELETE" && op.key === id);
		if (single < 0) return false;
		this.queue.splice(single, 1);
		return true;
	}

	/** Deletes the list. Resolves when the server has it, or when nothing needed sending. */
	deleteList() {
		for (const key of [...this.typing.keys()]) this.cancel(key);
		this.queue = this.queue.filter((op) => op.sent);
		// The server may know the list if it confirmed a version, a request is in
		// flight, or an earlier create was sent and its answer lost.
		if (this.seen > 0 || this.written > 0 || this.queue.length > 0 || this.createSent) {
			this.enqueue({ method: "DELETE", path: this.base, key: LIST_KEY });
		}
		this.setStatus();
		this.checkIdle();
		return this.whenIdle();
	}

	/** Sends every edit that's waiting for a pause in typing. */
	flushAll() {
		for (const key of [...this.typing.keys()]) this.flush(key);
	}

	/** Resolves when nothing is waiting to send. */
	whenIdle() {
		if (this.idle()) return Promise.resolve();
		return /** @type {Promise<void>} */ (new Promise((resolve) => this.idleWaiters.push(() => resolve())));
	}

	/** Retries now instead of waiting out the backoff, such as when the browser comes back online. */
	retryNow() {
		if (this.retryTimer !== null) this.clearTimer(this.retryTimer);
		this.retryTimer = null;
		this.signedOut = false;
		this.pump();
	}

	/**
	 * Sends what's left at once, for a page that's closing. The requests can
	 * land in any order, so each key gets at most one, an item added and
	 * deleted before sending gets none, and items wait if the server hasn't
	 * confirmed the list yet. enqueue already merges unsent PUTs, so a key
	 * has at most one unsent PUT, then at most one DELETE.
	 */
	sendAllNow() {
		this.flushAll();
		/** @type {Map<string, Op>} */
		const out = new Map();
		for (const op of this.queue) {
			if (op.sent) continue;
			if (op.method === "DELETE" && out.get(op.key)?.body?.create) out.delete(op.key);
			else if (op.drop && op.keys) this.closingBatch(op, out);
			else out.set(op.key, op);
		}
		const confirmed = this.seen > 0 || this.written > 0;
		for (const op of out.values()) {
			if (op.key === LIST_KEY || confirmed) this.send(op);
		}
	}

	/**
	 * Adds an unsent delete-checked to the requests a closing page sends.
	 * Those land in any order, and the server deletes only items it has as
	 * checked, so an item with an unsent create isn't sent at all, and one
	 * with another unsent edit goes as its own DELETE instead.
	 * @param {Op} op @param {Map<string, Op>} out
	 */
	closingBatch(op, out) {
		/** @type {string[]} */
		const ids = [];
		for (const id of op.keys ?? []) {
			const edit = out.get(id);
			if (!edit) ids.push(id);
			else if (edit.body?.create) out.delete(id);
			else {
				out.delete(id);
				out.set(id, { method: "DELETE", path: this.itemPath(id), key: id });
			}
		}
		if (ids.length > 0) out.set(op.key, { ...op, keys: ids, body: { ids } });
	}

	/** Whether a field has a change that hasn't reached the server. @param {string} key @param {string} field */
	isPending(key, field) {
		const f = this.pendingFields(key);
		return f.has(field) || f.has("*");
	}

	/**
	 * Applies a server copy. Fields with a change still waiting to send keep
	 * their local value. A copy older than one of this device's writes is
	 * stale, because that write already changed the server.
	 * @param {ListData} data
	 */
	merge(data) {
		if (data.version < this.written) return;
		this.seen = data.version;
		if (data.role) this.role = data.role;
		if (data.options) this.options = data.options;
		this.owner = data.owner ?? "";
		this.createdAt = data.createdAt ?? 0;
		this.editedAt = data.editedAt ?? 0;
		this.pinned = !!data.pinned;
		this.tags = data.tags ?? [];
		this.archived = !!data.archived;
		if (!this.pending(LIST_KEY)) this.name = data.name;
		// While a move waits to send, every item keeps its local position: a
		// move may have renumbered them all, and mixing scales would scramble
		// the order. The server's order arrives once the moves land.
		const keepOrder = this.queue.some((op) => op.body && "before" in op.body);

		/** @type {Map<string, Item>} */
		const next = new Map();
		for (const s of data.items) {
			const local = this.items.get(s.id);
			const fields = this.pendingFields(s.id);
			if (fields.has("*")) continue; // deleted here, not yet on the server
			next.set(s.id, {
				...s,
				text: local && fields.has("text") ? local.text : s.text,
				checked: local && fields.has("checked") ? local.checked : s.checked,
				position: local && keepOrder ? local.position : s.position,
			});
		}
		// Keep items created here that the server hasn't seen yet.
		for (const [id, item] of this.items) {
			if (!next.has(id) && this.pending(id) && !this.pendingFields(id).has("*")) next.set(id, item);
		}
		this.items = next;
		this.onChange();
	}

	// Internals.

	/**
	 * The position for an item placed just before another, or at the end for
	 * "", among the other items; null when the anchor isn't here. It matches
	 * the server's placeBefore, renumbering when no number fits between.
	 * @param {string} id @param {string} before
	 * @returns {number | null}
	 */
	positionBefore(id, before) {
		const others = [...this.items.values()]
			.filter((i) => i.id !== id)
			.sort((a, b) => a.position - b.position || (a.id < b.id ? -1 : 1));
		const at = before === "" ? others.length : others.findIndex((i) => i.id === before);
		if (at < 0) return null;
		const fit = between(others.map((i) => i.position), at);
		if (fit !== null) return fit;
		others.forEach((it, i) => (it.position = i + 1));
		return between(others.map((i) => i.position), at) ?? 0;
	}

	/** @param {string} id */
	itemPath(id) {
		return `${this.base}/items/${encodeURIComponent(id)}`;
	}

	putList() {
		/** @type {Record<string, unknown>} */
		const body = { name: this.name };
		if (!this.exists) body.create = true;
		this.exists = true;
		this.enqueue({ method: "PUT", path: this.base, key: LIST_KEY, body });
	}

	/** @param {string} key @param {() => void} fn */
	later(key, fn) {
		this.cancel(key);
		const t = this.setTimer(() => {
			this.typing.delete(key);
			fn();
		}, this.textDelay);
		this.typing.set(key, { t, fn });
		this.setStatus();
	}

	/** Runs a waiting text edit now. @param {string} key */
	flush(key) {
		const w = this.typing.get(key);
		if (!w) return;
		this.clearTimer(w.t);
		this.typing.delete(key);
		w.fn();
	}

	/** @param {string} key */
	cancel(key) {
		const w = this.typing.get(key);
		if (!w) return;
		this.clearTimer(w.t);
		this.typing.delete(key);
	}

	/** @param {string} key */
	pending(key) {
		return this.typing.has(key) || this.queue.some((op) => op.key === key || op.keys?.includes(key));
	}

	/** @param {string} key */
	pendingFields(key) {
		const fields = new Set();
		if (this.typing.has(key)) fields.add(key === LIST_KEY ? "name" : "text");
		for (const op of this.queue) {
			if (op.keys?.includes(key)) {
				// The latest of a delete and a restore decides.
				if (op.drop) fields.add("*");
				else fields.delete("*");
				continue;
			}
			if (op.key !== key) continue;
			if (op.method === "DELETE") fields.add("*");
			for (const f of Object.keys(op.body ?? {})) fields.add(f);
		}
		return fields;
	}

	idle() {
		return this.queue.length === 0 && this.typing.size === 0;
	}

	checkIdle() {
		if (!this.idle()) return;
		const waiters = this.idleWaiters;
		this.idleWaiters = [];
		waiters.forEach((w) => w());
	}

	/** @param {Op} op */
	enqueue(op) {
		if (this.gone) return;
		// Merge into the key's last op when it hasn't been sent, so a burst of
		// edits becomes one request without changing their order.
		const last = this.queue.findLast((q) => q.key === op.key);
		if (last && !last.sent && last.method === "PUT" && op.method === "PUT" && last.path === op.path) {
			last.body = { ...last.body, ...op.body };
		} else {
			this.queue.push(op);
		}
		this.setStatus();
		this.pump();
	}

	async pump() {
		// One request at a time, and nothing new while a retry is waiting.
		if (this.sending || this.retryTimer !== null || this.signedOut || this.queue.length === 0) return;
		this.sending = true;
		const op = this.queue[0];
		op.sent = true;
		if (op.key === LIST_KEY && op.body?.create) this.createSent = true;
		/** @type {Result} */
		let res;
		try {
			res = await this.send(op);
		} catch {
			res = { ok: false, status: 0 };
		}
		this.sending = false;

		const retry = res.status === 0 || res.status === 429 || res.status >= 500;
		if (res.status === 401) {
			op.sent = false;
			this.signedOut = true;
			this.setStatus();
			return;
		}
		if (retry) {
			op.sent = false;
			this.backoff = Math.min(this.backoff ? this.backoff * 2 : 1000, MAX_BACKOFF);
			this.setStatus();
			this.retryTimer = this.setTimer(() => {
				this.retryTimer = null;
				this.pump();
			}, this.backoff);
			return;
		}

		if (res.status === 404 && op.body?.create) {
			// The list exists but the caller can't see it, so nothing here can be
			// saved. Stop, and let the page say so.
			this.gone = true;
			for (const key of [...this.typing.keys()]) this.cancel(key);
			this.queue = [];
			this.backoff = 0;
			this.setStatus();
			this.checkIdle();
			this.onGone();
			return;
		}
		this.queue.shift();
		this.backoff = 0;
		if (res.ok && typeof res.data?.version === "number") this.written = Math.max(this.written, res.data.version);
		// A 404 on a DELETE or a check means the thing is already gone: a DELETE
		// that landed earlier, or a check on something removed elsewhere. A 404
		// on a text edit loses typing, now that other people can remove items,
		// so it's reported. Any other rejection is a change the server will
		// never accept.
		const lostText = res.status === 404 && op.method === "PUT" && typeof op.body?.text === "string";
		// A restore past the item limits is reported, and the page carries on.
		const refused = res.status === 409 && !!op.keys && !op.drop;
		if (refused) this.onRestoreRefused();
		else if (!res.ok && (res.status !== 404 || lostText)) this.failed = true;
		this.setStatus();
		this.checkIdle();
		this.pump();
	}

	setStatus() {
		/** @type {Status} */
		let s;
		if (this.signedOut) s = "signedout";
		else if (this.backoff) s = "offline";
		else if (this.failed) s = "error";
		else if (!this.idle()) s = "saving";
		else s = "saved";
		if (s !== this.status) {
			this.status = s;
			this.onStatus(s);
		}
	}
}
