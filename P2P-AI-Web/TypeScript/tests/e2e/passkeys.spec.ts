// Browser test for passkeys as a second factor (src/lib/passkeys.ts, docs/features/mfa.md "Passkeys"): add a passkey on
// the Security page, sign out, then sign in with the password and the passkey. A Chromium virtual authenticator
// (DevTools WebAuthn domain) plays the security key, so the real browser API, origin binding and user verification run.
// SECURITY regression: the password alone gives no session; the passkey completes sign-in; no CSP violations.
// The page is opened on http://localhost:3111 (WEB_WEBAUTHN_ORIGIN in playwright.config.ts), never 127.0.0.1, because
// an IP address cannot be an RP ID.
import { test, expect } from "@playwright/test";

const LOCAL = "http://localhost:3111";
const uniq = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

test("passkey: add on the Security page, then sign in with password + passkey", async ({ page, context, browserName }) => {
  test.skip(browserName !== "chromium", "virtual authenticators are a Chromium DevTools feature");
  const violations: string[] = [];
  page.on("console", (m) => { if (/Content Security Policy/i.test(m.text())) violations.push(m.text()); });
  const cdp = await context.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  // A USB security key with a PIN (user verification) and a resident-key store, like a real FIDO2 key.
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: { protocol: "ctap2", transport: "usb", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });

  const email = `p${uniq()}@e2e.test`;
  const password = "passkey-browser-password-123";
  await page.goto(`${LOCAL}/login`);
  await page.getByRole("button", { name: /Create an account/ }).click();
  await page.getByLabel("Name").fill("Passkey User");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Register" }).click();
  await expect(page).toHaveURL(/\/app\/welcome$/);

  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Security" }).click();
  await page.getByLabel("Name (optional)").fill("Test key");
  await page.getByLabel("Password to add a passkey").fill(password);
  await page.getByRole("button", { name: "Add a passkey" }).click();
  await expect(page.getByTestId("recovery-codes")).toBeVisible();
  await expect(page.getByTestId("passkey-list")).toContainText("Test key");

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login/);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Two-factor authentication" })).toBeVisible();
  await page.getByTestId("use-passkey").click();
  await expect(page).toHaveURL(/\/app$/);
  await expect(page.getByRole("link", { name: "Security" })).toBeVisible();
  expect(violations).toEqual([]);
});
