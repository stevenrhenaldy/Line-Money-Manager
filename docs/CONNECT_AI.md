# Connect an AI assistant

Let Claude, ChatGPT or Gemini answer questions about your
spending, such as "How much did I spend on food compared to last month?"

The assistant can only read. It cannot add, change or delete anything.

## Before you connect

- **Your data leaves the server.** Transactions with their notes, budgets and
  recurring bills go to the company that runs the assistant, under its terms.
  Your email, LINE ID, barcode carrier, photos, IOUs and the Notes page are
  never sent.
- **A token works like a password.** Paste it only into the connection settings
  of your own assistant. Never put it in a chat, a message, a screenshot or a
  file that others can read.
- **Be careful with an assistant that can also send email or open websites.**
  Text hidden in a receipt or note could trick it into passing your data on.
- **Use one token per assistant**, so you can revoke one without the others.
- **Revoke a token** when you stop using it, or at once if someone else may have
  seen it.

## 1. Switch it on (server owner)

Set this for the app and restart it:

```yaml
      MCP_ENABLED: "true"
```

`/mcp` must be reachable over HTTPS on port 443, because Claude's website and
app connect from Anthropic's servers and not from your device. In the reverse proxy:

- pass the `Authorization` header on (the usual setting), do not cache `/mcp`,
  and do not write request headers to the logs;
- if Cloudflare blocks the requests, add an exception for the path `/mcp` only.

The app must also know its own public address: `APP_BASE_URL`, or the first entry of
`CORS_ALLOWED_ORIGINS` when that is not set. Do not cache or block `/oauth` and
`/.well-known`.

## 2. Choose how to connect

| Assistant | Connect by signing in | Use a token |
|---|---|---|
| Claude (website, desktop app) | **Yes, easiest** | Yes |
| ChatGPT website | **Yes** | No |
| ChatGPT desktop app, Codex | Yes | Yes |
| Claude Code | Yes | Yes |
| Gemini website | Only after the [extra step](#gemini-website-server-owner) | No |
| Antigravity, Gemini CLI | Not tried | Yes |

Plans matter too. OpenAI's help page lists custom MCP servers only for Business,
Enterprise and Edu. Google lists custom apps only for adults in the US with a
personal account, in English.

## 3. Connect by signing in

<img src="screenshots/connect-ai-2-sign-in.png" alt="The address to copy and the list of connected assistants" width="420" />

1. Open **Settings > Account > AI Assistants** and copy the address,
   `https://<your-domain>/mcp`.
2. In the assistant, add it:
   - **Claude:** open [connectors](https://claude.ai/customize/connectors) and add a
     custom connector.
   - **ChatGPT:** open [plugins](https://chatgpt.com/plugins), select the plus button
     and **Add custom MCP server**. Choose **OAuth**, then create and install it.
   - **Claude Code:** run
     `claude mcp add --scope user --transport http money https://<your-domain>/mcp`,
     then `claude mcp login money`.
   - **Codex and the ChatGPT desktop app:** run
     `codex mcp add money --url https://<your-domain>/mcp`, then `codex mcp login money`.
3. Sign in with LINE. Check the name on the page and tap **Allow**.

<img src="screenshots/connect-ai-4-allow.png" alt="The page that asks to allow Claude" width="420" />

Tap **Allow** only if you started this yourself just now. If someone sent you a link to
this page, tap **Cancel**. For an app on your own computer the page says that its name
cannot be checked.

Access ends after 90 days; then connect again. In between, the assistant renews its
access every hour by itself.

### Gemini website (server owner)

Google uses one return address for all its developers, so the app does not trust it
as a whole. To allow your own:

1. In Gemini, open **Settings > Connected Apps**, add a custom app with the address and
   try to connect. It fails.
2. In the app's log, find `assistant refused: redirect address not allowed`. It shows
   the address.
3. Check that it starts with `https://oauth-redirect.googleusercontent.com/r/` and that
   it came from your own attempt. Set it exactly as `MCP_REDIRECT_URIS`, restart the app
   and try again.

This has not been tried with a real Google account. See
[Google's guide](https://support.google.com/gemini/answer/17209137).

## 4. Or use a token

Open **Use a token instead**, read the precautions, tick the box, name the token after
the assistant and choose how long it works.

<img src="screenshots/connect-ai-1-create.png" alt="The precautions and the form to create a token" width="420" />

Then choose your assistant. The copy symbol in each box puts the finished text on your
clipboard with your address and token already in it. The token is hidden on the screen,
but it is in the copied text, so paste that only where a step says.

The steps are shown only once. If you leave too early, revoke the token and create
another.

### Claude (website or desktop app)

<img src="screenshots/connect-ai-2-claude.png" alt="The steps for Claude, with copy buttons" width="400" />

1. Open [Claude's connectors](https://claude.ai/customize/connectors) and add a
   custom connector.
2. Enter a name, then copy and paste the address.
3. For the sign-in, choose the API key option **Authorization: Bearer** and paste the
   token.
4. Only if Claude asks for **request headers** instead: enter the name
   `Authorization` and paste the value from step 4 of the card.
5. Ask a question about your spending.

Anthropic says connectors then also work in its phone apps. To change the token
later, remove the connector and add it again. See
[Claude's own guide](https://support.claude.com/en/articles/11175166-getting-started-with-custom-connectors-using-remote-mcp).

### Claude Code

Copy the command and run it in a terminal:

```bash
claude mcp add --scope user --transport http money https://<your-domain>/mcp --header "Authorization: Bearer YOUR_TOKEN"
```

`claude mcp list` then shows **Connected**.

### ChatGPT (desktop app or Codex)

<img src="screenshots/connect-ai-2-chatgpt.png" alt="The steps for ChatGPT, with a copy button" width="400" />

1. Open the settings file, or create it if it is missing:
   - Mac and Linux: `~/.codex/config.toml`
   - Windows: `%USERPROFILE%\.codex\config.toml`
2. Copy the text, paste it at the end of the file and save:

   ```toml
   [mcp_servers.money]
   url = "https://<your-domain>/mcp"
   http_headers = { "Authorization" = "Bearer YOUR_TOKEN" }
   ```

3. Restart the ChatGPT app or Codex. They share this file.
4. Ask a question about your spending.

See [OpenAI's own guide](https://learn.chatgpt.com/docs/extend/mcp).

### Gemini (Antigravity)

<img src="screenshots/connect-ai-2-gemini.png" alt="The steps for Gemini, with a copy button" width="400" />

1. Copy the command and run it in a terminal:

   ```bash
   agy mcp add --type http -H "Authorization: Bearer YOUR_TOKEN" money https://<your-domain>/mcp
   ```

2. Run `agy mcp list` to check that `money` is there, then restart Antigravity.
3. Ask a question about your spending.

Without the `agy` command, add this to `~/.gemini/config/mcp_config.json`. If the
file already has `mcpServers`, add only the `money` part inside it:

```json
{
  "mcpServers": {
    "money": {
      "serverUrl": "https://<your-domain>/mcp",
      "headers": { "Authorization": "Bearer YOUR_TOKEN" }
    }
  }
}
```

Google replaced Gemini CLI with Antigravity for free and Google One accounts in June
2026. If your account still uses Gemini CLI:

```bash
gemini mcp add --scope user --transport http --header "Authorization: Bearer YOUR_TOKEN" money https://<your-domain>/mcp
```

See [Google's own guide](https://antigravity.google/docs/mcp).

### Where the token is kept

Every token method except Claude's website and desktop app saves it as plain text
in a settings file on your computer, and commands also stay in the terminal's history.
Use them only on your own computer, and never share or upload those files.

## 5. Revoke access

The same card lists connected assistants and tokens with their last use and end date. **Revoke** works
at once.

<img src="screenshots/connect-ai-3-revoke.png" alt="Revoking a token" width="420" />

## If it does not connect

| What you see | What to check |
|---|---|
| No AI Assistants card in Settings | `MCP_ENABLED` is not `true`, or the app was not restarted |
| "This request is not valid" on the Allow page | The request is old or was changed. Start again from the assistant |
| The assistant stopped working after some time | Access ends after 90 days, or an old key was used twice. Connect again |
| Sign-in never starts | `/.well-known/oauth-protected-resource/mcp` must open in a browser and show your real domain |
| Unauthorized (401) | The token was mistyped, revoked or has expired |
| Forbidden (403) | Often the proxy or Cloudflare. Look at its log |
| Not found (404) | The address must end in `/mcp`, and `MCP_ENABLED` must be `true` |
| Answers about the wrong ledger | The assistant reads the ledger that is open in the app. Switch it there |
