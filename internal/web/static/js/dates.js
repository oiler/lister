// @ts-check
// The "Created … · Edited …" line below a list.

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
	const { locale, timeZone } = opts;
	const ymd = new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric", month: "2-digit", day: "2-digit" });
	const year = new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric" });
	const short = new Intl.DateTimeFormat(locale, { timeZone, month: "short", day: "numeric" });
	const long = new Intl.DateTimeFormat(locale, { timeZone, month: "short", day: "numeric", year: "numeric" });
	const time = new Intl.DateTimeFormat(locale, { timeZone, hour: "numeric", minute: "2-digit" });

	/** @param {number} t @param {boolean} withTime */
	const day = (t, withTime) => {
		const d = new Date(t * 1000);
		if (ymd.format(d) === ymd.format(now)) return withTime ? `today at ${time.format(d)}` : "today";
		return year.format(d) === year.format(now) ? short.format(d) : long.format(d);
	};

	const created = `Created ${day(createdAt, false)}`;
	return editedAt > createdAt ? `${created} · Edited ${day(editedAt, true)}` : created;
}
