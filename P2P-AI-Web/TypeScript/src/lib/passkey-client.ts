// passkey-client.ts - browser side of passkeys (src/lib/passkeys.ts): turns the server's options (binary fields as
// base64url text) into WebAuthn calls and the browser's answers back into plain JSON for the API.
// Inputs: options from this app's own API. Outputs: JSON answers posted back to the same origin.
// SECURITY: the browser itself binds every answer to this page's origin and asks for user verification; this file
// only converts formats and keeps nothing (no storage, no logging of answers, CWE-312 / CWE-532).
// Dependencies: none (Web Authentication API in the browser).

const toBytes = (s: string): ArrayBuffer => {
  const b = atob(s.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(s.length / 4) * 4, "="));
  const out = new Uint8Array(b.length);
  for (let i = 0; i < b.length; i++) out[i] = b.charCodeAt(i);
  return out.buffer;
};
const toB64u = (buf: ArrayBuffer): string => {
  let s = "";
  for (const c of new Uint8Array(buf)) s += String.fromCharCode(c);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};

/** True when this browser can use passkeys at all (secure context with the WebAuthn API). */
export const passkeysSupported = () => typeof window !== "undefined" && window.isSecureContext && !!window.PublicKeyCredential;

type Cred = { type: string; id: string };
type CreateOptions = { challenge: string; rp: { id: string; name: string }; user: { id: string; name: string; displayName: string }; pubKeyCredParams: { type: string; alg: number }[]; timeout: number; excludeCredentials: Cred[]; authenticatorSelection: AuthenticatorSelectionCriteria; attestation: AttestationConveyancePreference };
type GetOptions = { challenge: string; rpId: string; timeout: number; allowCredentials: Cred[]; userVerification: UserVerificationRequirement };

/**
 * Runs navigator.credentials.create with the server's options.
 * @returns the answer for POST /api/auth/mfa/passkeys `credential`.
 * @throws Error when the person cancels or the browser refuses.
 */
export async function createPasskey(o: CreateOptions) {
  const cred = (await navigator.credentials.create({
    publicKey: {
      challenge: toBytes(o.challenge), rp: o.rp, timeout: o.timeout, attestation: o.attestation,
      user: { id: toBytes(o.user.id), name: o.user.name, displayName: o.user.displayName },
      pubKeyCredParams: o.pubKeyCredParams as PublicKeyCredentialParameters[],
      excludeCredentials: o.excludeCredentials.map((c) => ({ type: "public-key" as const, id: toBytes(c.id) })),
      authenticatorSelection: o.authenticatorSelection,
    },
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error("No passkey was created");
  const r = cred.response as AuthenticatorAttestationResponse;
  return { id: cred.id, rawId: toB64u(cred.rawId), type: cred.type, response: { clientDataJSON: toB64u(r.clientDataJSON), attestationObject: toB64u(r.attestationObject) } };
}

/**
 * Runs navigator.credentials.get with the server's options.
 * @returns the answer for POST /api/auth/mfa/verify `passkey`.
 */
export async function getPasskey(o: GetOptions) {
  const cred = (await navigator.credentials.get({
    publicKey: {
      challenge: toBytes(o.challenge), rpId: o.rpId, timeout: o.timeout, userVerification: o.userVerification,
      allowCredentials: o.allowCredentials.map((c) => ({ type: "public-key" as const, id: toBytes(c.id) })),
    },
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error("No passkey was used");
  const r = cred.response as AuthenticatorAssertionResponse;
  return { id: cred.id, rawId: toB64u(cred.rawId), type: cred.type, response: { clientDataJSON: toB64u(r.clientDataJSON), authenticatorData: toB64u(r.authenticatorData), signature: toB64u(r.signature) } };
}
