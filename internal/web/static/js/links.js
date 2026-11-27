// @ts-check
// Finds the web address in an item's text, so the row can offer to open it.

// Curly quotes and guillemets end an address, as phone keyboards type them
// around one.
const URL_RE = /\bhttps?:\/\/[^\s<>"“”‘’«»]+/i;
// Punctuation that usually ends the sentence around a link, not the link.
const TRAILING = new Set([...".,;:!?')]…。、，！？"]);

/**
 * Drops trailing punctuation in one pass from the end. A closing parenthesis
 * or bracket stays when it closes one inside the address, as in Wikipedia's.
 * @param {string} raw
 */
function trimEnd(raw) {
	/** @type {Record<string, number>} */
	const n = { "(": 0, ")": 0, "[": 0, "]": 0 };
	for (const ch of raw) if (ch in n) n[ch]++;
	let end = raw.length;
	while (end > 0) {
		const ch = raw[end - 1];
		if (!TRAILING.has(ch)) break;
		const open = ch === ")" ? "(" : ch === "]" ? "[" : "";
		if (open) {
			if (n[open] >= n[ch]) break;
			n[ch]--;
		}
		end--;
	}
	return raw.slice(0, end);
}

/**
 * Returns the first http or https address in text, or "" if there's none.
 * The pattern only matches http and https, so a link can never run script.
 * @param {string} text
 */
export function firstLink(text) {
	const m = URL_RE.exec(text);
	if (!m) return "";
	try {
		return new URL(trimEnd(m[0])).href;
	} catch {
		return "";
	}
}
