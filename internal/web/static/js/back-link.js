// @ts-check
// Points the page's back link at the index as the person left it, for a
// middle click or a new tab too. It's set again when the browser restores
// the page from its back-forward cache, since the filters may have changed.

import { indexURL } from "./back.js";

function point() {
	const back = /** @type {HTMLAnchorElement | null} */ (document.getElementById("back"));
	if (back) back.href = indexURL();
}

point();
addEventListener("pageshow", point);
