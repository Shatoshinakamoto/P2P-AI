// File: decentralized/gateway/src/connect_proxy.ts
// Purpose: reach a federation hub through an HTTP CONNECT proxy (ADR-026 phase 3, docs/features/nat-traversal-design.md
//   section 4.8). The proxy is normally the reach sidecar (p2pegress in gateway mode with relays), so a hub behind NAT
//   at https://<hub reach id>.reach.p2p-ai.invalid:<port>/ is reached through a relay without any open port at the hub.
//   Used by the federation member link (DGW_FEDERATION_PROXY) and by the Federation Hub page client (DGW_HUB_PROXY).
// Inputs: the operator's proxy setting (trusted configuration, still validated); the proxy's CONNECT answer (untrusted:
//   only the status line is read, bounded). Outputs: a TLS socket to the hub, verified for the hub URL's own name.
// Trust boundary: this gateway -> proxy (private network, plain HTTP for the CONNECT line only) -> relay -> hub. The hub's
//   TLS runs inside the tunnel, so the proxy and the relay see only ciphertext.
// Security controls:
//   - Proxy setting: http://host:port only, no user info, path, query or fragment (CWE-20, CWE-522).
//   - TLS: the request's own options (CA, minimum version, servername = the hub host) are passed to tls.connect over the
//     tunnel, so certificate verification and the name check are the same as without a proxy (CWE-295, NIST SC-8, SC-23).
//   - The CONNECT answer is read up to 8 KiB and 10 s; anything but a 200 status fails the request (CWE-400, CWE-20).
//   - The hub host and port in the CONNECT line come from the validated hub URL (Node's URL parser), never from the
//     proxy or the hub (CWE-93: no CR/LF can reach the line).
// Dependencies: node:https, node:net, node:stream, node:tls (standard library only).
import type http from "node:http";
import https from "node:https";
import net from "node:net";
import type { Duplex } from "node:stream";
import tls from "node:tls";

/** A CONNECT proxy address: host and port only. */
export interface ConnectProxy { host: string; port: number }

const MAX_HEAD = 8192;
const CONNECT_TIMEOUT_MS = 10_000;

/**
 * Parses a proxy setting such as http://reach-egress:3128.
 * @param raw the setting; empty means no proxy.
 * @param name the setting's name, for the error message.
 * @returns the proxy, or null for an empty setting.
 * @throws Error with a fixed message for anything else (fail closed).
 */
export function parseConnectProxy(raw: string, name: string): ConnectProxy | null {
  if (raw === "") return null;
  const bad = new Error(`${name} must be http://host:port (a CONNECT proxy such as the reach sidecar; no user info, path or query)`);
  if (raw.length > 512 || /\s/.test(raw)) throw bad;
  let u: URL; try { u = new URL(raw); } catch { throw bad; }
  // SECURITY: no credentials in a setting that status pages may show (CWE-522); one exact proxy (CWE-20).
  if (u.protocol !== "http:" || u.username || u.password || !u.hostname || !u.port || (u.pathname !== "/" && u.pathname !== "") || u.search || u.hash) throw bad;
  const port = Number(u.port);
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw bad;
  return { host: u.hostname.replace(/^\[|\]$/g, ""), port };
}

/**
 * Opens a CONNECT tunnel to target through the proxy.
 * @param proxy the proxy; target "host:port" from a parsed URL.
 * @returns the raw socket once the proxy answered 200.
 */
export function connectTunnel(proxy: ConnectProxy, target: string): Promise<net.Socket> {
  return new Promise((resolve, reject) => {
    const s = net.connect({ host: proxy.host, port: proxy.port });
    let head = Buffer.alloc(0); let done = false;
    const fail = (msg: string): void => { if (done) return; done = true; s.destroy(); reject(new Error(msg)); };
    s.setTimeout(CONNECT_TIMEOUT_MS, () => fail("proxy_timeout"));
    s.once("error", () => fail("proxy_unreachable"));
    s.once("connect", () => s.write(`CONNECT ${target} HTTP/1.1\r\nHost: ${target}\r\n\r\n`));
    const onData = (c: Buffer): void => {
      head = Buffer.concat([head, c]);
      const end = head.indexOf("\r\n\r\n");
      if (end < 0) { if (head.length > MAX_HEAD) fail("proxy_bad_answer"); return; }
      s.removeListener("data", onData);
      // SECURITY: only "HTTP/1.x 200" opens the tunnel; any other answer fails closed (CWE-20).
      if (!/^HTTP\/1\.[01] 200[ \r]/.test(head.subarray(0, Math.min(end + 2, 64)).toString("latin1"))) { fail("proxy_refused"); return; }
      const rest = head.subarray(end + 4);
      if (rest.length > 0) s.unshift(rest); // bytes the hub sent right after the answer stay in the stream
      s.setTimeout(0); done = true; resolve(s);
    };
    s.on("data", onData);
  });
}

/**
 * An https.Agent whose every connection goes through the CONNECT proxy. TLS options of the request (ca, minVersion,
 * servername) are kept, so verification is unchanged.
 */
export class ConnectProxyAgent extends https.Agent {
  constructor(private proxy: ConnectProxy, opts: https.AgentOptions = {}) { super(opts); }

  // Node's Agent accepts an asynchronous createConnection: it returns nothing and calls cb with the socket later.
  override createConnection(opts: http.RequestOptions, cb?: (err: Error | null, s: Duplex) => void): undefined {
    const options = opts as tls.ConnectionOptions & { host?: string; port?: number | string };
    const host = String(options.host ?? "");
    const port = Number(options.port ?? 443);
    const target = (host.includes(":") ? `[${host}]` : host) + ":" + port;
    connectTunnel(this.proxy, target).then((raw) => {
      // SECURITY: servername is the hub host (Node also checks the certificate against it); certificate checks stay on.
      const t = tls.connect({ ...options, socket: raw, servername: options.servername || (net.isIP(host) ? undefined : host) });
      const early = (e: Error): void => cb?.(e, t);
      t.once("error", early);
      // After the handshake the request owns the socket and its errors; the early handler is removed so cb runs once.
      t.once("secureConnect", () => { t.removeListener("error", early); cb?.(null, t); });
    }, (e: Error) => cb?.(e, undefined as unknown as Duplex)); // Node reads only the error when one is given
    return undefined;
  }
}
