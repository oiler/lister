// @ts-check
// Helpers for the list page's dialogs.

/**
 * Whether a point lies outside a rectangle, such as a click on a dialog's
 * backdrop rather than on the dialog.
 * @param {number} x @param {number} y @param {{left: number, right: number, top: number, bottom: number}} r
 */
export function outside(x, y, r) {
	return x < r.left || x > r.right || y < r.top || y > r.bottom;
}
