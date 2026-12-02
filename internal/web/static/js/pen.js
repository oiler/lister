// @ts-check

/** How many stroke shapes app.css draws, as .item[data-pen="0"] to "3". */
export const PEN_VARIANTS = 4;

/**
 * Which pen stroke an item gets, from its ID, so a checked item looks the
 * same on every load and every device. FNV-1a over the ID's UTF-16 units.
 * @param {string} id
 */
export function penVariant(id) {
	let h = 0x811c9dc5;
	for (let i = 0; i < id.length; i++) {
		h ^= id.charCodeAt(i);
		h = Math.imul(h, 0x01000193);
	}
	return (h >>> 0) % PEN_VARIANTS;
}
