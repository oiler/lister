# v0.17.0: The marketing page

Created: 2026-12-23 19:15
Last modified: 2026-12-25

Milestone M18, chosen by D206. A public page at `uselister.com` that says what lister is and lets people start a list. A short privacy page goes with it, because a public sign-up button opens lister to people beyond the owner's circle, and the backlog's **Trust and privacy** item asks for one before that. An alert tells the owner when sign-in emails near the daily cap, so the owner knows before strangers reach it.

Rulings: D206 (M18 is the marketing page; sharing from a phone moves to native apps). Background: the backlog's **Marketing page**, **Lister logo on the marketing page**, and **Trust and privacy** items.

## Goals

- **Say what lister is for, and that it stays focused.** Lists, and nothing else.
- **Start building trust.** Promise only what lister can keep under any future business model.
- **Let people sign up.** The page's one action opens the app's sign-in.
- **Say nothing about price.** Lister is free today because its operating cost and business model aren't known yet. The page neither says "free" nor promises it stays free. It says "Start a list", not "Sign up free".

## Out of scope

- **MCP documentation:** the page has a short section on agents. The full documentation page stays in the backlog and comes after this release.
- **Pricing, plans, or a waitlist.**
- **Analytics on the marketing site:** none in this release. The privacy page can then say so plainly.
- **The full Trust and privacy item:** this release ships the privacy page and the promises on the marketing page. Limiting and recording owner access, and a license and security contact for the repository, stay in the backlog.

## What the release changes

| Path | What it is |
|---|---|
| `site/public/index.html` (new) | The marketing page |
| `site/public/privacy.html` (new) | The privacy page |
| `site/public/404.html` (new) | The site's not-found page |
| `site/public/site.css` (new) | The site's styles, from `DESIGN.md`'s tokens |
| `site/public/_headers` (new) | HSTS, CSP, and other security headers for Cloudflare |
| `site/public/wordmark.svg`, `favicon.svg`, `icon-180.png` (new) | Copies of the app's logo and icons |
| `site/wrangler.jsonc` (new) | The Cloudflare Worker with static assets, at `uselister.com` |
| `scripts/mark.py` | Its docstring says to copy the logo files into `site/public/` |
| `internal/auth/auth.go` | The sign-in email alert |
| `cmd/lister/main.go`, `fly.toml` | `LISTER_ALERT_EMAIL` and `LISTER_SITE_ORIGIN` |
| `internal/web/web.go` | `POST /signin` accepts a post from `https://uselister.com` |
| `internal/web/templates/` | A **Privacy** link on the sign-in page and in the footer |
| `ARCHITECTURE.md` | The marketing site's hosting, and the alert |
| `DESIGN.md` | The marketing site's layout |
| `AGENTS.md`, `README.md` | `site/` in the file map, and how to preview and deploy it |

## Design

### Hosting

- **Cloudflare, as the backlog chose:** DNS is already there, and a `_headers` file sets HSTS and the CSP. A Worker with static assets and no script, because Cloudflare now points new projects to Workers rather than Pages (checked 2026-12-25). `/privacy` serves `privacy.html`, and unknown paths get `404.html`.
- **Plain HTML and CSS in `site/`,** with no build step and no JavaScript, like the app. The site loads no web fonts and no third-party scripts.
- **Deploys separately from the app.** A change to `site/` doesn't redeploy Fly, and a Fly deploy doesn't touch the site.
- **Headers:** HSTS for `uselister.com` without `includeSubDomains` at first, so it can't affect `li.uselister.com`'s own policy. A strict CSP: `default-src 'none'`, with styles and images from the site itself only.

### The marketing page

- **One column, top to bottom,** on the paper background, with the navy header band carrying the `<lister>` logo, as in the app. Reads first on a phone.
- **One action, in two forms:**
    - **Under the opening:** **Start a list**, a primary button linking to `https://li.uselister.com/`. The app sends a signed-out person to sign in and a signed-in person to their lists.
    - **At the end:** an email field and **Start a list**, a form that posts to `https://li.uselister.com/signin`, so the sign-in email goes out at once and the app opens its code page. Errors, such as the daily email cap, show on the app's sign-in page, as they do today.
- **The app accepts that one cross-origin post:** Go's cross-origin protection refuses a post from `uselister.com` to `li.uselister.com`, because they're different origins. The app trusts `https://uselister.com` for `POST /signin` only, and every other route keeps refusing it. Sign-in needs no session, so the post can't act as anyone; the per-IP and per-address limits still apply. The marketing site's CSP allows `form-action https://li.uselister.com`.
- **Sections:** the opening, what it's for, how it works, agents, what you can count on, and the closing action. The draft copy is below.
- **No screenshots in this release.** A screenshot goes stale with every design change. Add one later if the page feels empty in use.

### The privacy page

- **Plain and short,** at `uselister.com/privacy`, linked from the marketing page, the app's sign-in page, and the app's footer.
- **Says what lister stores and why,** who else handles the data, how long data stays after deletion, and that the owner can technically read lists. The draft is below. Before it's published, Claude checks every fact in it against the code and the providers' terms.

### The sign-in email alert

- **Today:** sign-ins may send 70 emails a day (`MaxSignInEmailsPerDay`) and invites 25, inside Resend's free tier of 100. When sign-ins reach 70, the sign-in page says "Lister has sent all the sign-in emails it can for today" and logs `signin_budget_spent`. Nobody is told.
- **The alert:** the first time in a day that sign-in emails reach 50, lister sends one email to the owner at `LISTER_ALERT_EMAIL`, a Fly secret, and logs `signin_budget_warning`. With the alert, the worst day sends 96 emails, still under 100.
- **When `LISTER_ALERT_EMAIL` is unset,** lister logs the warning and sends nothing, so dev mode and tests need no setup.
- **The fix after an alert is the owner's call:** a paid Resend plan, or a higher cap. This release doesn't change the caps.

## Draft copy: the marketing page

Written in the owner's voice, for the owner to edit. Headings are sentence case.

**Opening**

A dictionary entry, set like a printed dictionary's: the headword in bold with syllable dots, the pronunciation between slashes, the part of speech in italics, the origin in brackets, then numbered senses (owner, 2026-12-25).

> # **lis·ter**  /ˈlɪs·tər/ *English*; [ˈle̝stɐ] *Danish*  *noun, plural*
>
> [Danish, plural of *liste*, "list."]
>
> 1. Lists, and nothing else.
> 2. A place to make them in seconds, keep them to yourself, or share them with the people who need them. *"The groceries are on lister."*
>
> [Start a list]

- **Pronunciation:** both, side by side, each labeled as a dictionary labels variants (owner, 2026-12-25). English first, "LIST-er", then Danish, roughly "LEST-uh", from [Wiktionary's entry for *liste*](https://en.wiktionary.org/wiki/liste): the plural *lister* is /ˈlesdɐ/, said [ˈle̝stɐ].
- **Markup:** the headword is the page's `h1`, wrapped in `dfn`. The pronunciation and origin are plain text with `lang="da"` on the Danish words, so screen readers say them in Danish.
- **Type:** the entry alone uses the system serif, `ui-serif, Georgia, serif`, so it reads like a printed dictionary and loads no web font (owner, 2026-12-25, to try first). The rest of the site keeps the system font stack.

**What it's for**

> ## For the lists you actually use
>
> - The grocery list everyone in the house adds to.
> - The holiday wishlist your family checks off, without you seeing what they picked.
> - The packing list you pull out every trip.
> - The shopping list for tonight's dinner. Send Claude a recipe, and it makes a list of the ingredients to buy.

**How it works**

> ## How it works
>
> - Sign in with your email. There's no password to remember.
> - Type, and it's saved. There's no save button.
> - Share a list by email. The people you share with open it in their browser, with nothing to install.
> - Add lister to your phone's home screen, and it opens like an app.

**Agents**

> ## Works with Claude
>
> Connect lister to Claude once, and Claude can read your lists, add items, and check things off. It works with your permissions and nothing more. It can't delete a list or share one.

**What you can count on**

> ## What you can count on
>
> - Lister is lists. It won't turn into a notes app, a chat app, or a social network.
> - No ads, and your lists are never sold.
> - Take everything with you any time, as plain text files.
> - Lister keeps only what it needs to work, and the [privacy page](/privacy) says what that is.

**Closing**

The email field and the button, with no heading or other text (owner, 2026-12-25).

> [Email address] [Start a list]

- The field has a visible label for screen readers only, "Email address", and the placeholder "you@example.com".

Notes on the copy:

- "No ads, and never sold" and "take everything with you" hold under any business model, so they're safe to promise now. "Free forever" isn't, and the page leaves price out.
- "No training AI on your lists" is left to the privacy page, where it can be worded precisely.
- "Plain text files" means the Markdown export. The page avoids the word Markdown for people who don't know it.

## Draft copy: the privacy page

Claude confirms the facts marked *check* before publishing.

> # Privacy
>
> Lister keeps as little as it can, and this page says what that is. Last updated *date*.
>
> ## What lister stores
>
> - Your email address, which is how you sign in and how people share lists with you.
> - Your lists and what's on them, including items in the trash, which are deleted for good after 30 days.
> - Your tags, pins, and archived lists.
> - Which devices are signed in, and which agents, such as Claude, you've connected. Lister stores these as one-way hashes, not the keys themselves.
> - Records of failed sign-ins and blocked requests, to stop abuse. These store email and IP addresses as one-way hashes, never in plain text.
>
> Lister's cookies keep you signed in and remember a device you've signed in from. None of them track you. The marketing site sets no cookies and runs no analytics.
>
> ## Who can see your lists
>
> - You, and the people you share a list with.
> - Agents you connect, with your permissions.
> - Lister's owner, who runs the server and can technically read the database. They don't read lists, except to fix a problem you report.
>
> ## Who else handles your data
>
> - **Fly.io** runs the server and stores the database.
> - **Tigris** stores encrypted backups. *check: encryption at rest*
> - **Resend** sends sign-in and invite emails, so it sees your email address and those emails.
> - **Cloudflare** hosts this site and lister's domain names. *check: whether app traffic passes through Cloudflare's proxy*
>
> None of them get your data to sell or to train AI. Lister doesn't use your lists to train AI either.
>
> ## Deleting your data
>
> Delete account, on the Account page, removes your account, every list you own, and your access to lists shared with you, at once. Checks you made on other people's lists stay, without your name. Records that limit sign-in emails stay for a day, so deleting an account can't reset them. Backups keep a copy for up to 14 days, then it's gone.
>
> ## Questions
>
> *contact address*

## Build order

1. Confirm hosting (Pages or Workers with static assets) and the privacy page's *check* items.
2. The owner edits both drafts above. The copy settles before the layout starts.
3. The logo files from `scripts/mark.py`, then `site/`: the pages, styles, and headers, previewed locally by opening the files.
4. The sign-in email alert, with tests.
5. The **Privacy** links in the app.
6. Deploy the site to Cloudflare and point `uselister.com` at it. Check its headers with `curl -I`.
7. Docs: `ARCHITECTURE.md`, `DESIGN.md`, `AGENTS.md`, `README.md`, and `CHANGELOG.md`.

## Human test

1. On a phone, open `https://uselister.com`. The page loads with the logo in a navy band, and every section reads without zooming or scrolling sideways.
2. Tap **Start a list**. The app's sign-in page opens. Sign in with an address lister hasn't seen. You land on an empty lists page.
3. While signed in, open `uselister.com` and tap **Start a list**. You land on your lists, not the sign-in page.
4. Sign out. On `uselister.com`, enter your address in the field at the end and tap **Start a list**. The app's code page opens, and the sign-in email arrives.
5. Open the privacy page from the marketing page, from the app's sign-in page, and from the app's footer. All three open it.
6. On a desktop, run `curl -I https://uselister.com`. The response has HSTS and the CSP.
7. With the owner's help, lower the alert threshold in dev mode to 2 and sign in twice. The owner gets one alert email and no second one that day.
8. Read both pages once more, out loud. Nothing on them mentions price, and nothing promises what lister can't keep.

Record each step's result under Results.

## Results

### Machine-led tests, 2026-12-25

- **Run by:** Claude.
- **Result:** passed. `go vet`, `go test`, `npm test`, and `npm run check` pass. Deployed the site with `npx wrangler deploy` and the app with `fly deploy`. On the live site, `/` and `/privacy` return 200, unknown paths return the 404 page, `_headers` itself isn't served, and the responses carry HSTS, the CSP, and the other headers. On the app, a sign-in post from `https://uselister.com` reaches sign-in, while one from another origin, and a sign-out post from the site, get 403.
- **Found:** the agent review (`/code-review medium`) found that a failed or cancelled alert used up the day's alert, fixed with tests that went red under each mutation; and the placeholder contact address, replaced with `contact@uselister.com` before the deploy.
- **Changed:** the owner turned on Cloudflare Email Routing the same day. `uselister.com` now has Cloudflare's MX and SPF records, and `contact@uselister.com` forwards to the owner's inbox. Resend's sending records stay on `send.uselister.com`, so sign-in emails are unaffected.

## Close-out

- [ ] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [ ] The version added to `CHANGELOG.md`
- [ ] The milestone's row and log entry added to `docs/history.md`
- [ ] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- [ ] `master` pushed to the remote, with the close-out commit
