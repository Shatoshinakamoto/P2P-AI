# P2P AI TypeScript client (`p2pai-client`)

The TypeScript client of a P2P AI gateway for Node.js 20+, with no runtime dependencies
([docs/features/client-sdk-typescript.md](../../docs/features/client-sdk-typescript.md)).

```sh
npm ci && npm test       # unit tests against loopback test gateways (TLS ones need openssl)
npm run build            # dist/src/index.js and the .d.ts files
```

```ts
import { Client } from "p2pai-client";
const c = new Client("https://gateway.example:8080", key, { caFile: "gateway-ca.pem" });
for await (const ch of c.chatStream({ model: "qwen2.5:7b", messages: [{ role: "user", content: "hi" }] })) {
  process.stdout.write(ch.choices[0]?.delta.content ?? "");
}
c.close();
```

End-to-end against a real gateway and node over TLS: `python3 scripts/client_sdk_e2e.py --client typescript` from the
repository root (after `npm ci` here). `test/e2e_driver.ts` is the driver that script runs; `npm test` does not run it.
