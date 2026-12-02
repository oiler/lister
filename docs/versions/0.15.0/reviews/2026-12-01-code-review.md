# v0.15.0 code review

Created: 2026-12-01 19:55

`/code-review medium` on the uncommitted M16 change, run by an agent before the first commit. Six findings, all minor.

- **A list deleted during an export failed the whole export with a 500.**
    - `Get` checked access, then a separate query returned `sql.ErrNoRows` when the list was gone by then.
    - Changed: `Get` returns `ErrNotFound` in that case, and `ExportAll` skips the list.
- **Titles that Windows reserves, such as `Con` or `NUL`, made files Windows can't extract.**
    - Changed: `exportFilename` falls back to `list.md` for them, in Export all and in a single export.
- **The duplicate-name check lowercased names, but Windows compares them uppercased,** so names such as `Λίστας` and `ΛΊΣΤΑΣ` could overwrite each other.
    - Changed: names are compared after lowercasing, then uppercasing.
- **A signed-out browser that submitted the footer form saw the API's raw JSON error.**
    - Changed: the form goes to a new `GET /export`, which redirects to sign-in without a session and otherwise serves the same zip.
- **A user with no lists gets an empty zip with no message.**
    - Not changed: an empty zip is an accurate export. The release record now says so.
- **The test's zip reader dropped read errors.**
    - Changed: the test fails on a read error and names the file.
