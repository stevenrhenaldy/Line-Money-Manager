# Telegram and app account: plan

Status: on hold, not started. To be picked up when users ask for it.

Let people use the money manager from Telegram as well as LINE: the same chat
prompts, the same web app opened inside Telegram, and, for someone who uses
both, the same account and wallet. The account belongs to the app itself:
chat apps and passkeys are linked to it as ways to sign in, and a browser can
sign in without any chat app open.

```
lunch 120            saved, same as in LINE
/menu                the buttons LINE shows in its chat menu
Open app             the web app, already signed in
/login               a one-time link to sign in on a PC
```

## Goals

- **LINE stays as it is.** LINE users see no change, and a server without a
  Telegram bot token runs exactly as today.
- **One account, many chats.** Someone who links LINE and Telegram sees one set
  of ledgers, transactions, notes and IOUs in both.
- **Telegram works on its own.** Someone without LINE can start in Telegram,
  go through onboarding there and use the web app.
- **No passwords and no email.** People sign in through a chat app or a
  passkey, so the app stores no passwords and never uses email to sign in. (The optional email
  address in Settings only receives exports.)
- **One bot brain.** Typed prompts are understood by the same code for every
  chat app, so a fix or a new prompt reaches both.

## What a Telegram user gets

| Feature | In Telegram |
|---|---|
| Quick prompts (`lunch 120`, IOUs, notes, ledger switching) | Same text, same parser |
| Guided "add transaction" steps | Inline buttons under the message |
| Onboarding (language, currency, time zone) | Same steps, inline buttons |
| Receipt and e-invoice photos | Same scanner, photo sent to the bot |
| Saved, summary and budget cards | Formatted text with buttons, not LINE's Flex cards |
| LINE's chat menu | Telegram's command menu and an "Open app" button |
| Web app | Telegram Mini App, signed in without a login page |
| Share summary / send to chat | Hidden at first; Telegram has its own sharing to add later |

Private chats only. Messages in groups are ignored in the first version.

## Accounts and linking

Today every user has exactly one `line_user_id`, and about 30 places in the
backend use it, including the web app's token (`line_uid` claim) and user
updates that look users up by LINE ID.

- **New table `user_identities`:** `user_id`, `provider` (`line` or
  `telegram`), `provider_user_id`, `created_at`, unique on
  `(provider, provider_user_id)` and on `(user_id, provider)`. A migration
  copies every `line_user_id` into it.
- **Look users up by `users.id`.** The token keeps `uid` and drops `line_uid`;
  repository updates take the user ID. `users.line_user_id` is removed in a
  later release, once nothing reads it.
- **Linking:** Settings gets **Chat apps**, listing LINE and Telegram. "Connect
  Telegram" opens `t.me/<bot>?start=<code>`. The code is random, single use,
  stored hashed in Redis and expires after 10 minutes. When the bot receives
  `/start <code>` from a Telegram account that is not yet linked, it adds the
  identity to the signed-in user. Linking LINE from a Telegram-first account
  works the same way, through a code typed to the LINE bot.
- **Already used elsewhere:** if that Telegram account already has its own
  user, linking is refused with a message. Merging two accounts is out of scope.
- **Unlinking:** allowed while another chat app stays linked. Deleting the
  account removes every identity.

## App account and sign-in

The `users` row is the account. LINE, Telegram and passkeys are sign-in
methods linked to it; none of them is the account.

| Where | How you sign in |
|---|---|
| Inside LINE | LIFF, as today |
| Inside Telegram | Mini App, see below |
| Any browser | A passkey (fingerprint, face or screen lock) |
| Any browser | A login link sent by the bot in a linked chat |
| Any browser | Continue with LINE (LINE Login, as today) |

### Login link from the bot

- Typing `/login` (or the "Sign in on a PC" chat menu button) in a linked
  private chat gets a link to `<app>/#/login?code=<code>`. The code sits after
  the `#`, so it never reaches the server logs.
- The code is random (32 bytes), single use, stored hashed in Redis and expires
  after 10 minutes. The app swaps it for a token at
  `POST /api/v1/auth/login-link` and removes it from the address bar.
- The bot's message says not to forward the link. The endpoint is rate limited.
- This needs no Telegram: with LINE alone it already gives PC users a quick
  way in, so it can ship before the Telegram steps.

### Passkeys

- Added from Settings while signed in, in a browser that supports them; the
  button is hidden where they aren't available. LINE's in-app browser needs
  testing before offering it there.
- Signing in needs no user name: the browser offers the passkeys saved for the
  app ("discoverable credentials").
- New table `passkeys`: `id`, `user_id`, `credential_id` (unique),
  `public_key`, `sign_count`, `name` (for example "Work laptop"),
  `last_used_at`, `created_at`.
- Challenges are kept in Redis for 5 minutes. Endpoints:
  `POST /api/v1/auth/passkey/options`, `POST /api/v1/auth/passkey/verify`, and
  under the signed-in API, register, list, rename and delete.
- Needs a WebAuthn library such as `github.com/go-webauthn/webauthn`, which
  must be approved as a new dependency before work starts.

### Login page

A browser that isn't signed in gets a page with **Sign in with passkey**,
**Continue with LINE**, and a short "Type /login to the bot" hint with a link to
each bot. Today it goes straight to LINE Login.

### Managing sign-in methods

Settings gets **Sign-in and chat apps**: LINE, Telegram and every passkey, with
add, link, rename and remove. The last method can't be removed, and the page
suggests keeping at least two, so losing a phone or a chat account doesn't lock
anyone out. Existing users have nothing to do: their account simply has LINE
linked.

## Which ledger chat saves to

`line_ledger_id` is the ledger LINE chat saves to. Proposed: rename it to
`chat_ledger_id` and share it between LINE and Telegram, so "switch ledger" in
one chat applies to both. See "To confirm".

## How the bot code is split

`bot_service.go` (about 1,600 lines) and `templates.go` handle LINE events and
build LINE messages in the same functions. Before Telegram, it is split:

1. **Core:** reads a platform-neutral event (text, photo, button press, follow,
   unfollow), runs the flows and returns platform-neutral replies: text, a card
   (title, rows, totals), buttons and quick replies.
2. **LINE adapter:** turns LINE webhook events into core events and core
   replies into Flex messages, rich menu links and reply-token replies.
3. **Telegram adapter:** turns Telegram updates into core events and replies
   into `sendMessage` with HTML formatting and inline keyboards.

Step 1 ships on its own with no visible change, checked by the existing LINE
template and flow tests.

### Telegram specifics

- **Webhook:** `POST /webhook/telegram`, checked with the secret token header
  (`X-Telegram-Bot-Api-Secret-Token`) set when the webhook is registered. The
  CLI gets a `telegram:webhook` command to register it.
- **Replies:** there are no reply tokens; the bot sends with the chat ID. Send
  rate is limited per chat and per bot, so replies go through a small queue.
- **Buttons:** callback data is at most 64 bytes, while LINE postback data can
  be longer. Longer data is stored in Redis under a short key that expires.
  Every button press is answered (`answerCallbackQuery`) so the spinner stops.
- **Photos:** downloaded with `getFile`, which serves files up to 20 MB; the
  scanner's own size limit still applies.
- **Text:** bot messages use HTML formatting, so every user-written value
  (notes, category names) is escaped.

## Web app inside Telegram

- **Sign-in:** a new `POST /api/v1/auth/telegram` takes the Mini App's
  `initData`, checks its signature with the bot token as Telegram describes,
  refuses data older than a day, finds the user by identity and returns the
  same token as LINE sign-in.
- **Platform layer:** `lib/liff.ts` becomes one implementation behind a small
  `lib/platform.ts` (sign in, close, in-app check, share), with LINE, Telegram
  and plain browser versions. Components ask the platform, never LIFF directly.
- **Launch data:** Telegram passes its data in the URL hash, which the app
  also uses for its own routes. The platform layer reads and removes it before
  the router starts.
- **Telegram's script:** Telegram offers `telegram-web-app.js`, loaded from its
  servers. Reading the launch data ourselves avoids it for sign-in; using it
  for theme and buttons needs approval as a new dependency.
- **Theme:** follow Telegram's light or dark setting, as the app follows LINE's.

## Configuration

`TELEGRAM_BOT_TOKEN`, `TELEGRAM_WEBHOOK_SECRET`, `TELEGRAM_BOT_USERNAME` and
`TELEGRAM_MINI_APP_URL`. With no token set, the Telegram routes are not
registered and Settings doesn't offer Telegram.

Passkeys use the app's domain (`WEBAUTHN_RP_ID`, defaulting to the host of the
app URL) and its origin. Leaving both empty turns passkeys off. The LINE variables stay
required while LINE is the main chat app; making them optional is a separate
decision.

## Things to watch

- **Security:** the bot token signs Mini App data, so it is treated like the
  JWT secret: never logged, never sent to the browser. `initData` isn't logged
  either. Link codes are rate limited. Every query still filters by the
  signed-in `user_id`, so linking adds no cross-user access.
- **Passkeys are tied to the domain.** Moving the app to another domain makes
  every passkey stop working; users would sign in another way and add new ones.
- **Removing a method doesn't sign anyone out.** Tokens are not stored on the
  server, so a removed passkey's sessions last until the token expires
  (`JWT_TTL_HOURS`, 24 hours by default). Signing out everywhere would need stored sessions; out of scope.
- **Browser sessions:** the token is kept for the tab only, as today, so a PC
  signs in again in each new tab session. Passkeys make that quick.
- **User cache:** the cached user gains identities, so the cache key version
  goes up.
- **Language:** a Telegram-first user's language starts from Telegram's
  `language_code`, falling back to English, and can be changed in onboarding.
- **Large files:** `bot_service.go`, `Dashboard.svelte` and
  `TransactionForm.svelte` are over the size guideline. Splitting the bot is
  part of step 1; new code goes in its own files.
- **Release:** the identities migration changes how every user is found, so
  back up the database before pushing it to `master`, where production updates
  itself.

## Work breakdown

Each step can be reviewed and released on its own.

1. **Split the bot:** core, LINE adapter and platform-neutral replies. No
   visible change; all LINE tests pass unchanged.
2. **Identities:** migration, model, repository, token without `line_uid`,
   lookups by user ID, and tests that user A can't reach user B's data.
3. **Login page and login links:** the browser login page, `/login` in the
   LINE bot, the exchange endpoint. Useful with LINE alone.
4. **Passkeys:** table, endpoints, Settings list. Waits on approval of the
   WebAuthn library.
5. **Telegram bot:** webhook, adapter, onboarding, quick prompts, buttons,
   photos and `/login`, with table tests in all three languages.
6. **Mini App sign-in:** auth endpoint, platform layer, hash handling, theme.
7. **Linking:** Settings "Sign-in and chat apps", link codes in both bots,
   unlinking.
8. **Text and docs:** en, zh-TW and id strings, Help, the bots' help messages,
   README and `.env.example`.

Work happens on `v2-dev`; `master` is pushed only after each step has been
tried and approved.

## Decisions

- Telegram first; Discord or WhatsApp only later, reusing the same split.
- One account across chat apps, joined by a one-time link code.
- The account belongs to the app; chat apps and passkeys are sign-in methods.
- No passwords and no email: passkeys and login links from the bot instead.
- Plan only, on hold until someone needs it.

## To confirm

1. **One chat ledger for all chat apps.** Proposed: yes, `chat_ledger_id`.
2. **Telegram-only accounts are allowed.** Proposed: yes.
3. **"Continue with LINE" stays** on the login page next to passkeys.
   Proposed: yes. Telegram's own browser login widget could be added later.
4. **Login links and passkeys ship before Telegram** (steps 3 and 4), since
   they help LINE users on a PC. Proposed: yes.
