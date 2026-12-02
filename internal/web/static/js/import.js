// @ts-check
// The Account page's Import dialog: paste a Markdown list, get a new list.

/** @param {string} id */
const $ = (id) => /** @type {any} */ (document.getElementById(id));

/** @type {HTMLDialogElement} */
const dialog = $("import-dialog");
/** @type {HTMLFormElement} */
const form = $("import-form");
/** @type {HTMLTextAreaElement} */
const text = $("import-text");
const note = $("import-note");

$("import").addEventListener("click", () => {
	note.textContent = "";
	dialog.showModal();
	text.focus();
});
$("import-cancel").addEventListener("click", () => dialog.close());

let busy = false;
form.addEventListener("submit", async (e) => {
	e.preventDefault();
	if (busy) return;
	busy = true;
	note.textContent = "";
	try {
		const res = await fetch("/api/lists/import", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ markdown: text.value }),
		}).catch(() => null);
		/** @type {{id?: string, error?: string} | undefined} */
		const data = res ? await res.json().catch(() => undefined) : undefined;
		if (res?.ok && data?.id) {
			location.assign(`/lists/${encodeURIComponent(data.id)}`);
			return;
		}
		if (res?.status === 400 && data?.error && data.error !== "invalid request") {
			note.textContent = data.error;
		} else if (res?.status === 413) {
			note.textContent = "That's too long to import at once.";
		} else if (res?.status === 409) {
			note.textContent = "That goes past lister's limits on lists or items.";
		} else if (res?.status === 401) {
			note.textContent = "You were signed out. Reload the page and sign in.";
		} else {
			note.textContent = "Couldn't import the list. Try again.";
		}
	} finally {
		busy = false;
	}
});

export {};
