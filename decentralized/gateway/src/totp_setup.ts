// File: decentralized/gateway/src/totp_setup.ts
// Purpose: operator command `node dist/src/totp_setup.js <secret-file> [account]`: creates the TOTP secret file (owner-only, never
//   overwritten) and prints the otpauth:// URI to enrol an authenticator app. The URI contains the secret: show it only on the
//   operator's own terminal. Exit codes: 0 ok, 2 usage or unsafe file.
import { setupSecret } from "./totp.js";

const [file, account] = process.argv.slice(2);
if (!file) { console.error("usage: node dist/src/totp_setup.js <secret-file> [account]"); process.exit(2); }
try { console.log(setupSecret(file, account || "admin")); } catch (e) { console.error("error: " + (e instanceof Error ? e.message : "failed")); process.exit(2); }
