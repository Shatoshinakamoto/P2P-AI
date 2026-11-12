# Signed toolchain manifests

Platform roadmap phase 2 and 4 follow-up ([platform-roadmap.md](../platform-roadmap.md) section 3, item 2). Go gateway
only. Status on 2026-11-10: built and tested in the cloud (gateway unit tests, mutation checks, the end-to-end flow with the
probe, and the release step's unit tests with docker and cosign replaced). Not yet run: `release.py manifest` with real
Docker and a real cosign, and a gateway loading its output. That is on the list for the batched PC pass.

## 1. Overview

A sandbox runner reports a **capability record**: its OS, the toolchains and tools in its image
([peer-capabilities.md](peer-capabilities.md)). The record is the runner's own claim (`self_reported`). A **probe job**
checks the claim against the live runner and raises it to `probed` ([probe-jobs.md](probe-jobs.md)).

A release of this project also publishes a **toolchain manifest** for its official sandbox images: for each image
digest, the OS and the toolchains and tools the image holds, signed with the release key. A gateway that has the
manifest and the release public key compares what a runner claims with what the signed manifest says that digest
contains. A runner whose record

1. names an image digest that the manifest lists,
2. claims nothing beyond what the entry holds (same OS, same toolchain versions, only tools the entry lists), and
3. passed the probe in full

is reported at the new level **`manifest`**, above `probed`. Callers can require it:
`"requirements": {"verification": "manifest"}`.

What it does not do: prove that a dishonest runner is honest. The digest in the record is still the runner's claim.
See section 6.

## 2. How it works

```mermaid
flowchart LR
  R[release.py manifest: probe each published sandbox image] -->|toolchain-manifest.json + bundle, signed with cosign.key| F[(files)]
  F -->|GATEWAY_TOOLCHAIN_MANIFEST_FILE + _KEY_FILE| G[Gateway start]
  G -->|signature checked with cosign.pub, else refuse to start| M[(verified manifest)]
  N[Runner record with image.digest] --> P[Probe job]
  P -->|passed| C{digest listed and claims agree?}
  M --> C
  C -->|yes| L[verification = manifest]
  C -->|no| K[verification = probed]
```

**Files**

| File | Setting | Content |
|---|---|---|
| `toolchain-manifest.json` | `GATEWAY_TOOLCHAIN_MANIFEST_FILE` | The manifest (below) |
| `toolchain-manifest.sigstore.json` | `GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE` (default: the manifest name with `.json` replaced by `.sigstore.json`) | The cosign bundle made with `cosign sign-blob --bundle`. Only `messageSignature` is read |
| `cosign.pub` | `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE` | The release public key (PEM, ECDSA P-256). Get it from a trusted place, not from the same download |

**Manifest format** (`manifest_version` 1; unknown fields are refused):

```json
{
  "manifest_version": 1,
  "release": "v1.2.3",
  "images": [
    {
      "name": "sandbox-dev-core-debian12",
      "digest": "sha256:<64 hex>",
      "os": {"family": "linux", "distro": "debian", "version": "12"},
      "toolchains": [
        {"language": "python", "version": "3.13.1", "tools": ["pip", "pytest"]},
        {"language": "javascript", "runtime": "node", "version": "22.11.0", "tools": ["npm"]}
      ]
    }
  ]
}
```

| Key | Type | Required | Rules |
|---|---|---|---|
| `manifest_version` | integer | yes | exactly `1` |
| `release` | string | yes | `[A-Za-z0-9][A-Za-z0-9._-]{0,127}` |
| `images` | list | yes | 1 to 64 entries; no digest twice |
| `images[].name` | string | yes | the release image name; same pattern as `release` |
| `images[].digest` | string | yes | `sha256:` and 64 lower-case hex; the registry digest of the pushed image |
| `images[].os` | object | yes | `family` is `linux`, `windows`, `darwin` or `freebsd`; `distro`, `version` and `arch` are optional. A field that is set is compared; a field that is left out is not |
| `images[].toolchains` | list | no | at most 32; `language`, `runtime` (optional), `version`, `tools` (at most 16), the same patterns as capability records; no toolchain twice |

**The check** (`ToolchainManifest.Check`) gives one of four states, listed per runner as `sandbox.image_manifest`:

| State | Meaning |
|---|---|
| `matched` | The digest is listed and the record claims no more than the entry: its OS fields agree, every toolchain (language, runtime and version) is in the entry, every tool of it is in the entry's tools. Claiming less is fine |
| `mismatch` | The digest is listed but a claim goes beyond or against the entry. `reasons` lists up to 16 of `os`, `toolchain python/@3.14.0`, `tool poetry` |
| `unlisted` | The record names a digest the manifest does not list (a rebuilt or modified image, or another release) |
| `no_digest` | The record names no image digest |

The listing also carries `release` and, for listed digests, the manifest `image` name.

**The level.** When the probe ends `passed` (OS, every toolchain version and every tool confirmed on the live runner)
and the state is `matched`, the confirmed record is labelled `"verification": "manifest"`. A `partial` probe is never
raised, because the claims it left out are the ones the manifest cannot vouch for. Without a manifest the top level
stays `probed`, and `image_manifest` is not listed.

**Requirements.** `requirements.verification` (`self_reported`, `probed` or `manifest`) is the lowest level a record
must have. For runs it is matched against the probe's confirmed record. While a probe is still running, a run with
this minimum waits for it like any other requirement (`503`, "still being probed"). The node's own record used for
chat is always `self_reported`, so a minimum above that matches runner records only. With `GATEWAY_RUN_PROBE=off` the
runner's record is `self_reported` and a minimum of `probed` or `manifest` matches nothing.

**The digest.** An image cannot know its own registry digest. The operator sets it (peer-node Compose:
`P2P_SANDBOX_IMAGE_DIGEST`, next to `P2P_SANDBOX_IMAGE=<ref>@sha256:...`). The runner passes it to
`deploy/probe-platform.sh` as `P2P_NODE_IMAGE_DIGEST` only when it is exactly `sha256:` and 64 lower-case hex, and the
script writes it as `image.digest`. In a release archive the peer-node setup scripts take the runner image and its
digest from `RELEASE-IMAGES.env` by themselves (since 2026-11-12), for the primary runner and each extra OS.

## 3. How it is secure

**Threat model (STRIDE).** Assets: the label that tells a caller how far to trust a runner's claims; the pinned release
key. Attackers: a malicious runner operator, someone who can change files the gateway reads, and a network attacker
on a download path.

| Threat | Control | Standard |
|---|---|---|
| A forged or edited manifest raises a runner's label | The manifest is parsed only after an ECDSA P-256 / SHA-256 signature over its exact bytes verifies with the pinned key. A manifest signed by another key, a changed byte, or a bundle made for another file is refused (tests `TestLoadToolchainManifestSignature`) | CWE-347, NIST SC-13, SI-7 |
| The key file is swapped for a weaker or another key | Only a PEM public key of type ECDSA P-256 is accepted (a P-384 key that really signed the manifest is refused). The file must not be writable by group or others, checked on the open handle. Windows: protect it with an ACL | CWE-327, CWE-732, CWE-367 |
| The gateway runs without the manifest and shows a lower label than the operator expects | A configured manifest that is unreadable, unsigned, wrongly signed or malformed stops start-up. A manifest without a key, or a key without a manifest, is refused | CWE-636 |
| A runner claims more than the image holds | The state is `mismatch` and the level stays `probed`. The runner cannot claim a digest and add toolchains | CWE-345 |
| A malformed manifest exhausts memory or smuggles odd values | Strict schema, unknown fields refused, allow-listed patterns shared with capability records, files of at most 1 MiB (manifest), 64 KiB (bundle) and 8 KiB (key), 64 images, 32 toolchains and 16 tools per toolchain | CWE-20, CWE-770 |
| Listing output injects text | Only allow-listed values are listed; `reasons` is bounded to 16 | CWE-79, CWE-117 |
| The label is read as proof | The level is named `manifest`, not `verified`; see section 6 | ASVS V1.4 |

**Dependencies.** Go standard library only (`crypto/ecdsa`, `crypto/sha256`, `crypto/x509`, `encoding/pem`). No new
module. The release key is the one `scripts/release.py` already uses for the release checksums
([release-process.md](release-process.md)), so one key is the root for everything the release signs.

## 4. How to use it

1. Get `toolchain-manifest.json` and `toolchain-manifest.sigstore.json` from the release (`release.py manifest` writes
   them, [commands/release.md](../commands/release.md)) and the release public key `cosign.pub` from a separate
   trusted place.
2. Put the three files where the gateway can read them. The key file must not be writable by group or others.
3. Set, in the gateway's environment or `.env`:

   ```
   GATEWAY_TOOLCHAIN_MANIFEST_FILE=/etc/p2p/toolchain-manifest.json
   GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE=/etc/p2p/cosign.pub
   # GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE=/etc/p2p/toolchain-manifest.sigstore.json   (this is the default)
   ```

4. On each peer that runs an official sandbox image, set the digest next to the image:

   ```
   P2P_SANDBOX_IMAGE=ghcr.io/<owner>/p2p-ai-sandbox-dev-core-debian12@sha256:<digest>
   P2P_SANDBOX_IMAGE_DIGEST=sha256:<digest>
   ```

5. Look at the listing, then require the level when it matters:

   ```
   curl -s -H "Authorization: Bearer $KEY" http://127.0.0.1:8080/v1/peers/capabilities
   # sandbox.image_manifest: {"state":"matched","release":"v1.2.3","image":"sandbox-dev-core-debian12"}
   # sandbox.probe.platform.verification: "manifest"

   POST /v1/runs   {"steps":[...], "requirements": {"languages":["python>=3.12"], "verification":"manifest"}}
   ```

The release operator makes the manifest with `python3 -I scripts/release.py manifest --version V --prefix P` after
`publish` and before `sign`: for each published sandbox image it runs `deploy/probe-platform.sh` inside the image (no
network, read-only root, no capabilities), keeps the OS family, distro and version and the toolchains, and adds the
published digest. Bytes are deterministic (sorted keys), and the step verifies its own signature with the public key
alone. Signing by hand, with the same key the release uses (`COSIGN_PASSWORD` in the environment, never on the
command line):

```
cosign sign-blob --yes --key cosign.key --bundle toolchain-manifest.sigstore.json \
  --use-signing-config=false --tlog-upload=false toolchain-manifest.json
```

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library crypto packages | the Go toolchain in `go.mod` | ECDSA P-256 verify, SHA-256, PEM and PKIX parsing | No new dependency. Go vulnerability database checks run with `govulncheck` in the batched pass |
| cosign (release side only) | pinned by digest in `scripts/release.py` | `sign-blob` makes the bundle | Pinned by the release script; not run by the gateway |

## 6. Limitations and known risks

- **The digest is a claim.** A runner that runs a modified image has another digest and stays `probed`. A runner that
  reports an official digest and also fakes the probe output gets `manifest` without running the official image.
  Remote attestation of the running image would close this and this project does not have it. Treat `manifest` as
  "agrees with a signed release image and the live probe", never as proof, and keep verifying results (evidence of
  real runs shows what ran).
- **No revocation or expiry.** An old signed manifest stays valid for the digests it lists. If a release image turns
  out to be vulnerable, replace the manifest file with one that leaves its digest out, and restart the gateway
  (the file is read at start).
- **Loaded at start only.** A new manifest needs a restart.
- **Architecture.** A manifest entry is per image digest; a multi-architecture image has one digest for all
  architectures, so the manifest leaves `arch` out unless the image is single-architecture. The probe confirms the
  real architecture (`uname -m`).
- **Only sandbox runners.** The node's own record (used for chat requirements) is not checked against the manifest.
- **Signature format.** The gateway reads `messageSignature.signature` (base64 DER ECDSA) from a cosign bundle made
  with a key pair. Tests build the bundle in that shape with the Go standard library, and the gateway tests read the
  very bytes `release.py` writes (`testdata/toolchain-manifest.release.json`, compared byte for byte in
  `scripts/test_release.py`). The first real `release.py manifest` run on the maintainer's machine should load its
  output in a gateway as the final check (on the list for the batched PC pass).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| The gateway does not start: "toolchain manifest ... does not verify with the configured key" | The manifest was changed after signing, or the key is not the release key. Fetch both again; compare `cosign.pub` with the key you trust |
| "... go together" | Set both `GATEWAY_TOOLCHAIN_MANIFEST_FILE` and `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE`, or neither |
| "key file must be an ECDSA P-256 public key" | Use `cosign.pub` from `cosign generate-key-pair`; RSA and other curves are refused |
| "must not be writable by group or others" | `chmod 644 cosign.pub` (or 600). It is the trust anchor |
| "bundle was made for another file" | The bundle belongs to a different manifest. Use the pair from the same release |
| `image_manifest.state` is `no_digest` | The runner did not report a digest. Set `P2P_SANDBOX_IMAGE_DIGEST` to the exact `sha256:...` of the pulled image and restart the runner |
| State `unlisted` for an official image | The digest is from another release or another registry copy. List the digest with `docker image inspect --format '{{index .RepoDigests 0}}' <image>` and compare it with the manifest |
| State `mismatch` | The record claims something the signed entry does not hold; `reasons` says what. Usually a hand-written record or a different image than the digest says |
| The level stays `probed` although the state is `matched` | The probe is not `passed` (see `probe.state`, `unconfirmed_toolchains`, `unconfirmed_tools`), or probing is off |
| A run with `verification` gets `no_capacity` | No runner has that level. Check the listing; `GATEWAY_RUN_PROBE` must be `on` |
