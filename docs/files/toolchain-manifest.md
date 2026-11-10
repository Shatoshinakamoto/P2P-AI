# Toolchain manifest (`toolchain-manifest.json`) and its bundle

The signed list of what each official sandbox image holds. Read by the Go gateway at start
(`GATEWAY_TOOLCHAIN_MANIFEST_FILE`, [features/toolchain-manifests.md](../features/toolchain-manifests.md)).

- **Where it lives:** wherever the operator puts it; a release writes it into `dist/<version>/` next to
  `toolchain-manifest.sigstore.json` (its cosign bundle). The release public key `cosign.pub` is separate and comes from a
  trusted place.
- **Who reads it:** the Go gateway, once, at start. A manifest that does not verify stops the gateway.
- **Format:** JSON, `manifest_version` 1, one entry per image digest. Every key, its type and its allowed values are in
  section 2 of the feature page. Unknown keys are refused.
- **Entries:** each entry is one release image: `name` (the release image name), `digest` (its registry digest), `os`
  and `toolchains` as the release process measured them (the output of `deploy/probe-platform.sh` run in the image).
  Added by the release operator when a release is made, never by hand; the date is the release date in `release`.
- **Changing it:** never edit a signed manifest (the signature breaks and the gateway stops). To drop a digest, make a
  new manifest without it, sign it with the release key, replace both files and restart the gateway. Approval: the
  release owner, the person who holds `cosign.key`.
- **Risks of getting it wrong:** a manifest signed by an untrusted key would label runners `manifest`; pin the key from a
  trusted place and keep it out of the group/other-writable state. An old manifest stays valid for its digests until it
  is replaced (no expiry). A digest copied from an untrusted image would vouch for that image's claims: the release
  process is the only source of entries.
