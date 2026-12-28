# Connect Claude and other AI assistants (MCP): plan

Status: implemented. This explains the design and why it was chosen. How to connect:
[CONNECT_AI.md](CONNECT_AI.md).

Let a user ask an AI assistant about their own money: "How much did I spend on
food this month compared to last month?" The assistant reads the answer from
the app through MCP (Model Context Protocol), a standard that Claude and other
assistants support.

The first version can only read. It cannot add, change or delete anything.

## Goals

- **Works on the phone and on a PC.** One web address (`/mcp`) on the app's own
  domain, so there is nothing to install.
- **Off until wanted.** The server owner switches it on, and each user then has
  to create a token before anything can be read.
- **Same numbers as the app.** It calls the same services as the web app.
- **Little to steal.** Read-only tokens that expire, can be revoked, and never
  reach the most private data.

## How it works for the user

1. Open **Settings > Account > AI Assistants**, read the precautions and tick the box.
2. Tap **Create token**, name it (e.g. "Claude") and choose 30, 90 or 365 days.
3. Choose Claude, Claude Code, ChatGPT or Gemini. Each step has a **Copy** button for the
   finished address, command or settings text. The token is hidden on the screen and only in the
   copied text, and the steps are shown once. See [CONNECT_AI.md](CONNECT_AI.md).
4. The card lists every token with its name, last use and end date, and a
   **Revoke** button that works at once.

## What the assistant can read

| Tool | Answers |
|---|---|
| `list_transactions` | One month, with optional type and category |
| `search_transactions` | Text search, at most 50 results |
| `get_monthly_analytics` | Totals, change from last month, categories, top expenses |
| `get_spending_trends` | Income and expense for 1 to 12 months |
| `get_budget_status` | Budgets and safe to spend |
| `list_recurring_transactions` | Repeating bills and income |
| `list_categories` | Category names, for the other tools' filters |

- Tools read the **ledger that is open in the app**, as the services do today.
  Every answer names the ledger and currency, so the assistant can say which one
  it used.
- Every tool is marked read-only (`readOnlyHint`).
- Answers have their own small types instead of the web API's. A field added to
  the web API later is then never sent to an assistant by accident.
- Long lists are cut at a fixed number of rows, and the answer says so.

### Left out

- **Never:** email address, LINE user ID, mobile barcode carrier, photos.
- **Not in the first version:** notes, IOUs (they name other people), invoices,
  exports, and anything that writes.

## Access tokens

- `lmm_` followed by 32 random bytes. The prefix lets secret scanners and people
  recognise a leaked token.
- Only the SHA-256 hash is stored. Random tokens of this length need no slow
  password hash.
- Every token has an end date. At most 5 tokens per user; expired ones count until removed.
- A token opens `/mcp` and nothing else: the web API keeps accepting only its own
  sign-in, and `/mcp` accepts only tokens. A token cannot create another token.
- Deleting the account deletes its tokens.

Migration `008_api_tokens.sql`:

```
api_tokens
  id            uuid, primary key
  user_id       uuid, references users, ON DELETE CASCADE, indexed
  name          text, 1 to 50 characters
  token_hash    text, unique
  created_at    timestamptz
  expires_at    timestamptz, required
  last_used_at  timestamptz, updated at most once a minute
```

Revoking deletes the row. There is no `scope` column until writing exists.

## Why tokens and not OAuth

Claude's documentation lists a fixed bearer token as a supported sign-in for
custom connectors on every plan, including Free. OAuth would mean building an
authorization server: consent page, client registration, refresh tokens and
metadata. That is much more code that guards access, for a nicer first setup.

Reconsider it if an assistant people want accepts only OAuth.

## Security

| Risk | Protection |
|---|---|
| Reading someone else's data | The user comes only from the token. No tool takes a user or ledger ID |
| Leaked token | Read-only, expires, revocable, stored as a hash, never logged, never accepted in the URL |
| Guessing and overload | Limits per IP before the token check and per user after it, a 64 KiB request limit, and at most 10 tool calls in one request (older protocol versions can pack many into one) |
| Another website calling `/mcp` | Requests with a foreign `Origin` get 403, as the MCP standard requires. No CORS access |
| Instructions hidden in a transaction note | See below |
| Errors that reveal internals | The assistant gets a short message; details go to the log without amounts or notes |

**Hidden instructions.** Notes can hold text from scanned receipts and imported
invoices. Someone could print a sentence meant for an AI there. This server
cannot be made to change data, but an assistant that also has email or web
access could be tricked into passing data on. Tool descriptions will say that
notes are data and not instructions, which helps but is no guarantee. It is also
a reason to keep the first version read-only.

**Privacy.** What the assistant reads leaves the server and goes to the company
that runs it, under that company's terms. The Settings card says this in plain
words before the first token is created.

## Server

- New setting `MCP_ENABLED`, default `false`. While it is off, `/mcp` and the
  token API do not exist and the Settings card is hidden.
- One endpoint in the existing server, not a separate program. The earlier idea
  of a local program (`stdio`) needed direct database access from a PC, which is
  harder to set up and riskier.
- Stateless: each request stands alone, so restarts and several copies of the
  app cause no trouble.
- Usual layers: `routes` > `controller` > `service` > `repository`. The tools live
  in `internal/mcpserver` and call existing services.
- **Dependency (approved):** the official Go kit
  `github.com/modelcontextprotocol/go-sdk` (v1.9.1, December 2026; MIT and Apache
  2.0; needs Go 1.26). It has stateless mode and request size limits. It pulls in
  a few small packages, such as a JSON schema library. Writing the protocol
  ourselves would avoid them, but we would have to follow every change to the
  standard.

### Reverse proxy

- Claude connects from Anthropic's servers, so `/mcp` must be reachable from the
  internet over HTTPS on port 443.
- Cloudflare's bot protection may block those requests. If so, add an exception
  for `/mcp` only. The token still guards it.
- The proxy must pass on the `Authorization` header and must not cache `/mcp`.

## Tests

- User A's token never returns user B's data, for every tool.
- Expired, revoked, malformed and missing tokens get 401. So does a web sign-in
  token on `/mcp`, and an MCP token on the web API.
- A deleted account's token stops working.
- A foreign `Origin` gets 403. With `MCP_ENABLED` off, `/mcp` gets 404.
- Answers never contain the left-out fields.
- Amounts equal those of the web API for the same month.
- Logs contain no tokens.

## Later, if wanted

- **IOUs and notes**, each chosen when the token is created.
- **Adding expenses**, with separate write tokens. Deletions would go to Trash.
- **Choosing a ledger** in the question instead of using the open one.

## Connecting by sign-in (OAuth)

The ChatGPT and Gemini websites need it, and in Claude it saves copying a token.

- **Known assistants only.** The code goes to the return address, so that address decides who
  gets access. Claude's, ChatGPT's and addresses on the user's own computer are allowed; others
  only when listed exactly in `MCP_REDIRECT_URIS`. The name on the Allow page comes from the
  address and not from what the assistant says.
- **Registration stores nothing.** Anyone may register, so the client ID holds the registration
  itself, signed with a key made from `JWT_SECRET`. The server never opens an address that an
  assistant sends, which is why client ID metadata documents are not offered.
- **Codes** work once, for one minute, and only with the PKCE verifier (S256).
- **Access tokens** last an hour. **Refresh tokens** change at every use; an old one used after
  more than a minute ends the connection. Google asks for one that stays the same and gets it.
- **Connections** are rows in `api_tokens`, so the limit of 5, the list and Revoke are shared.
  They end after 90 days. Only hashes are stored.
- `iss` is in every answer and `resource` is checked, so tokens and answers cannot be mixed up
  with another server's.

## Still to check on a real server

- Signing in from Claude's and ChatGPT's websites. Codex and a simulated Claude website have
  been tried.

- Claude on the web and on a phone, behind NPMplus and Cloudflare. Only Claude Code,
  Codex and the official MCP client have been tried, without a proxy.
- The ChatGPT desktop app (it shares Codex's settings file) and Antigravity.
- Claude's limits on answer size and tool time. They were not in the pages read
  for this plan. The server itself stops a request after 30 seconds.
- Whether a connector can be added in the phone app.

## Sources

- [Claude connector authentication](https://claude.com/docs/connectors/building/authentication)
- [Custom connectors in Claude](https://support.claude.com/en/articles/11175166-getting-started-with-custom-connectors-using-remote-mcp)
- [MCP in Claude Code](https://code.claude.com/docs/en/mcp)
- [MCP transport standard](https://modelcontextprotocol.io/specification/latest/basic/transports/streamable-http)
- [Official Go kit](https://github.com/modelcontextprotocol/go-sdk)
