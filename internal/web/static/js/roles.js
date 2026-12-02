// @ts-check

/**
 * Which groups of Options a person sees on a list (D145), by the data-for
 * value on each control: "owner" for the owner's settings and actions,
 * "editor" for people who edit items (the owner, or anyone on a collab
 * list), and "shared" for anyone the list is shared with.
 * @param {"owner" | "shared"} role @param {boolean} collab
 * @returns {{owner: boolean, editor: boolean, shared: boolean}}
 */
export function optionsFor(role, collab) {
	const shared = role === "shared";
	return { owner: !shared, editor: !shared || collab, shared };
}
