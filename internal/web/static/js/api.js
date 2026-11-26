// @ts-check
// Sends one queued change to the server.

/** @param {import("./sync.js").Op} op @returns {Promise<import("./sync.js").Result>} */
export async function send(op) {
	try {
		const res = await fetch(op.path, {
			method: op.method,
			headers: op.body ? { "Content-Type": "application/json" } : {},
			body: op.body ? JSON.stringify(op.body) : undefined,
			// Lets a change finish when the user leaves the page mid-save.
			keepalive: true,
		});
		let data;
		if (res.headers.get("Content-Type")?.startsWith("application/json")) {
			data = await res.json().catch(() => undefined);
		}
		return { ok: res.ok, status: res.status, data };
	} catch {
		return { ok: false, status: 0 };
	}
}
