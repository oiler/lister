// @ts-check
// The index's view, tag, search, and sort, kept for this tab, so leaving a
// list returns to the index as the person left it.

const KEY = "lister:index";

/**
 * The index path for a saved query: "/" plus the query, keeping only the
 * index's own filters, so a stored value can't send the page anywhere else.
 * @param {string | null} search
 */
export function indexPath(search) {
	const kept = new URLSearchParams();
	for (const [k, v] of new URLSearchParams(search ?? "")) {
		if (["view", "tag", "q", "sort"].includes(k) && v !== "") kept.set(k, v);
	}
	const q = kept.toString();
	return q ? `/?${q}` : "/";
}

/** Saves the index's current query, from the index page. */
export function rememberIndex() {
	try {
		sessionStorage.setItem(KEY, location.search);
	} catch {
		// Storage can be blocked; the back link then goes to the plain index.
	}
}

/** Where back to the index goes, from a list page. */
export function indexURL() {
	try {
		return indexPath(sessionStorage.getItem(KEY));
	} catch {
		return "/";
	}
}
