# `scripts/account_passkey_browser.mjs`: passkey browser test of the account service

Purpose: builds `cmd/p2p-accounts`, starts it on loopback with issuer `http://localhost:<port>`, and drives passkey
sign-in in headless Chromium with a virtual authenticator (the Chrome DevTools WebAuthn domain). This tests the page
script, a real browser's WebAuthn encodings and the service's verifier together. Development check only; not shipped.

```sh
node scripts/account_passkey_browser.mjs
```

Checks (12): the service starts; the admin creates an account; the passkey button and offer show; the "Add a passkey"
page follows a password sign-in; the passkey is created and the app gets a code; the authenticator holds one
discoverable credential; the account shows one passkey; a passkey-only sign-in reaches the app; the code exchanges
for tokens; the account API lists the passkey without key material; a device without the passkey gets a message and
no sign-in; no Content Security Policy violation is reported.

* **Flags:** none.
* **Privileges:** a normal user. It writes only to a 0700 temporary folder, deleted at the end.
* **Needs:** Node 22, a Go toolchain (Go 1.27.4 recommended), and Playwright with Chromium. The cloud container has
  them. On a PC: `npm i playwright@1` in a scratch folder and `npx playwright install chromium`.
* **Environment read:** `PATH`. The service gets a fixed, minimal environment.
* **Why `localhost`:** an IP address cannot be a WebAuthn RP ID, and `localhost` counts as a secure context for plain
  HTTP. The service still listens on `127.0.0.1` only.
* **Output:** one `PASS`/`FAIL` line per check, then a summary. On failure it prints the service's passkey audit lines.
* **Exit code:** the number of failed checks (0 = all passed).
* **Security:** `ACCOUNTS_ALLOW_INSECURE_HTTP=on` on `127.0.0.1` (**INSECURE — DEV ONLY**). The admin key is random
  per run, in a 0600 file, never printed or passed as an argument. The app's return address is a small local HTTP
  server on `127.0.0.1` that only records the URL.

Record a run:

```sh
python3 scripts/history_test.py run --area accounts --kind e2e --machine cloud -- node scripts/account_passkey_browser.mjs
```

First run: [2026-11-17, 12 of 12](../../HistoryTest/runs/2026-11-17_194219Z_accounts_76ed3dd/RUN.md). Its first attempts found that real browsers
send `Origin: null` on the sign-in form under `Referrer-Policy: no-referrer`, which the service refused; fixed in the
same change.
