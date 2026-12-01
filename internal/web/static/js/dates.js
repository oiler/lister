// @ts-check
// The "Created … · Edited …" line below a list, and when a trashed item went.

/**
 * Describes when a list was created and last edited, from Unix seconds.
 * Today's dates read "today", other dates this year leave out the year, and
 * an edit today gives its time. A list not edited since it was created shows
 * only its creation. Without a creation time, the line is empty.
 * @param {number} createdAt @param {number} editedAt @param {Date} now
 * @param {{locale?: string, timeZone?: string}} [opts]
 */
export function describeDates(createdAt, editedAt, now, opts = {}) {
	if (!createdAt) return "";
	const day = dayFormatter(now, opts);
	const created = `Created ${day(createdAt, false)}`;
	return editedAt > createdAt ? `${created} · Edited ${day(editedAt, true)}` : created;
}

/**
 * Describes when an item went to the trash, from Unix seconds, in the same
 * style: "Deleted today at 3:40 PM" or "Deleted Nov 27".
 * @param {number} deletedAt @param {Date} now
 * @param {{locale?: string, timeZone?: string}} [opts]
 */
export function describeDeleted(deletedAt, now, opts = {}) {
	return `Deleted ${dayFormatter(now, opts)(deletedAt, true)}`;
}

/**
 * Formats a day relative to now: "today", or "today at" a time, other dates
 * this year without the year, and older dates with it.
 * @param {Date} now @param {{locale?: string, timeZone?: string}} opts
 */
function dayFormatter(now, { locale, timeZone }) {
	const ymd = new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric", month: "2-digit", day: "2-digit" });
	const year = new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric" });
	const short = new Intl.DateTimeFormat(locale, { timeZone, month: "short", day: "numeric" });
	const long = new Intl.DateTimeFormat(locale, { timeZone, month: "short", day: "numeric", year: "numeric" });
	const time = new Intl.DateTimeFormat(locale, { timeZone, hour: "numeric", minute: "2-digit" });
	/** @param {number} t @param {boolean} withTime */
	return (t, withTime) => {
		const d = new Date(t * 1000);
		if (ymd.format(d) === ymd.format(now)) return withTime ? `today at ${time.format(d)}` : "today";
		return year.format(d) === year.format(now) ? short.format(d) : long.format(d);
	};
}
