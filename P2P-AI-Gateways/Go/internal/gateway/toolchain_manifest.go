package gateway

// toolchain_manifest.go -- signed toolchain manifests of the official sandbox images
// (platform roadmap section 3 item 2, phase 2 and 4 follow-up).
//
// Purpose: a runner's capability record (platform_caps.go) is the runner's own claim. The probe
// (probe.go) checks the claim against the live runner and reports "probed". A release of this
// project also publishes a toolchain manifest: for each official image digest, the OS and the
// toolchains and tools that image holds, signed with the release key. With the manifest and the
// release public key configured, a runner that reports the digest of an official image gets a
// third check: its claims must agree with what the signed manifest says that digest contains.
// When that holds AND the probe passed, the record is reported as "manifest", the highest level.
//
// Files (docs/features/toolchain-manifests.md):
//
//	GATEWAY_TOOLCHAIN_MANIFEST_FILE         toolchain-manifest.json (written by scripts/release.py manifest)
//	GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE  its cosign bundle; default: the manifest file name with
//	                                        ".json" replaced by ".sigstore.json"
//	GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE     the release public key (cosign.pub, PEM, ECDSA P-256)
//
// Inputs / trust boundaries: the manifest and the bundle are untrusted until the signature
// checks against the key file, which is operator configuration and the trust anchor. A runner's
// record is untrusted and is only compared with the verified manifest.
//
// Security controls:
//   - CWE-347 / NIST SC-13, SI-7: the manifest is parsed only after an ECDSA P-256 / SHA-256
//     signature over its exact bytes verifies with the pinned key. The same key signs the
//     release checksums (scripts/release.py), so one key is the root for the whole release.
//   - CWE-636 (fail closed): a manifest that is configured but unreadable, unsigned, wrongly
//     signed or malformed stops start-up. Running without it would silently show "probed" where
//     the operator expected "manifest". A key without a manifest, or the reverse, is refused.
//   - CWE-732 / CWE-367: the key file (the trust anchor) must not be writable by group or
//     others, checked on the open handle. The manifest and bundle are authenticated by the
//     signature, so their permissions do not matter.
//   - CWE-20 / CWE-770: strict schema (unknown fields refused), allow-listed values with the
//     same patterns as capability records, at most 1 MiB, 64 images, 32 toolchains and 16 tools
//     each; a digest listed twice is refused.
//   - Honesty (OWASP ASVS V1.4): the digest in a record is still the runner's claim. A runner
//     that runs a modified image has another digest and stays "probed"; a runner that lies about
//     the digest and also fakes the probe cannot be caught without remote attestation, which
//     this project does not have. The level says "agrees with a signed release image and the live
//     probe", never "verified".
//
// Dependencies: Go standard library only (crypto/ecdsa, crypto/sha256, crypto/x509, encoding/pem).

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
)

const (
	maxManifestBytes   = 1 << 20  // manifest file (CWE-770)
	maxBundleBytes     = 64 << 10 // cosign bundle: one signature and a hint
	maxKeyFileBytes    = 8 << 10  // a PEM public key is a few hundred bytes
	maxManifestImages  = 64
	maxManifestReasons = 16
	manifestVersion    = 1
	// manifestLevel is the verification level of a record that the probe confirmed and a signed
	// manifest agrees with. Above "probed", still below any claim of proof.
	manifestLevel = "manifest"
)

// Manifest states, as listed per runner under image_manifest.
const (
	manifestMatched  = "matched"   // digest listed, every claim agrees with the signed entry
	manifestMismatch = "mismatch"  // digest listed, but a claim goes beyond or against the entry
	manifestUnlisted = "unlisted"  // the record names a digest the manifest does not list
	manifestNoDigest = "no_digest" // the record names no image digest
)

// verificationRank orders the levels; -1 for a name that is not a level.
func verificationRank(level string) int {
	switch level {
	case verificationLevel:
		return 0
	case probeLevel:
		return 1
	case manifestLevel:
		return 2
	}
	return -1
}

// manifestEntry is one signed image: what it holds, as the release process measured it.
type manifestEntry struct {
	Name       string                     `json:"name"`
	Digest     string                     `json:"digest"`
	OS         PlatformOS                 `json:"os"`
	Toolchains []Toolchain                `json:"toolchains"`
	toolsByKey map[string]map[string]bool // "language/runtime@version" -> tool set (built on load)
}

type manifestDoc struct {
	Version int             `json:"manifest_version"`
	Release string          `json:"release"`
	Images  []manifestEntry `json:"images"`
}

// ToolchainManifest is a verified manifest. Immutable after LoadToolchainManifest.
type ToolchainManifest struct {
	release string
	byHash  map[string]*manifestEntry // image digest -> entry
}

// readBoundedFile reads a regular file of at most max bytes from one open handle. With
// strictPerms the file must not be writable by group or others (not checked on Windows, where an
// ACL protects it).
func readBoundedFile(path string, max int, strictPerms bool) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat() // SECURITY: the handle that is read is the handle checked (CWE-367)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if strictPerms && runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s must not be writable by group or others (chmod 644 or 600)", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, max)
	}
	return b, nil
}

// parseManifestKey reads a PEM public key and accepts only ECDSA P-256, the key type cosign makes
// (SECURITY: pinning the type means a key file cannot downgrade the check, CWE-327).
func parseManifestKey(pemBytes []byte) (*ecdsa.PublicKey, error) {
	block, rest := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("key file must hold exactly one PEM \"PUBLIC KEY\" block")
	}
	k, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("key file is not a public key: %v", err)
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, errors.New("key file must be an ECDSA P-256 public key (cosign.pub)")
	}
	return pub, nil
}

// bundleSignature returns the signature in a cosign bundle (messageSignature.signature, base64
// of the ASN.1 DER ECDSA signature) and checks that a message digest named in the bundle is the
// manifest's. Everything else in the bundle (certificates, log entries) is ignored: for a key
// signature the public key file is the only trust anchor.
func bundleSignature(bundle, manifest []byte) ([]byte, error) {
	var b struct {
		MessageSignature struct {
			MessageDigest struct {
				Algorithm string `json:"algorithm"`
				Digest    string `json:"digest"`
			} `json:"messageDigest"`
			Signature string `json:"signature"`
		} `json:"messageSignature"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return nil, fmt.Errorf("bundle is not valid JSON: %v", err)
	}
	sig, err := base64.StdEncoding.DecodeString(b.MessageSignature.Signature)
	if err != nil || len(sig) == 0 || len(sig) > 128 {
		return nil, errors.New("bundle has no usable messageSignature.signature")
	}
	if d := b.MessageSignature.MessageDigest; d.Digest != "" {
		want := sha256.Sum256(manifest)
		got, derr := base64.StdEncoding.DecodeString(d.Digest)
		if derr != nil || (d.Algorithm != "" && d.Algorithm != "SHA2_256") || !bytes.Equal(got, want[:]) {
			return nil, errors.New("bundle was made for another file")
		}
	}
	return sig, nil
}

// LoadToolchainManifest reads, verifies and parses the manifest.
//
// Parameters: manifestPath, bundlePath (may be "": derived from manifestPath) and keyPath. All
// of manifestPath, keyPath must be set, or all empty.
// Returns: (nil, nil) when nothing is configured; the verified manifest; or an error that stops
// start-up. Security: see the file header; the signature is checked before the manifest is parsed.
func LoadToolchainManifest(manifestPath, bundlePath, keyPath string) (*ToolchainManifest, error) {
	if manifestPath == "" && keyPath == "" && bundlePath == "" {
		return nil, nil
	}
	if manifestPath == "" || keyPath == "" {
		return nil, errors.New("GATEWAY_TOOLCHAIN_MANIFEST_FILE and GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE go together")
	}
	if bundlePath == "" {
		bundlePath = strings.TrimSuffix(manifestPath, ".json") + ".sigstore.json"
	}
	keyBytes, err := readBoundedFile(keyPath, maxKeyFileBytes, true)
	if err != nil {
		return nil, fmt.Errorf("key file: %v", err)
	}
	pub, err := parseManifestKey(keyBytes)
	if err != nil {
		return nil, err
	}
	doc, err := readBoundedFile(manifestPath, maxManifestBytes, false)
	if err != nil {
		return nil, fmt.Errorf("manifest: %v", err)
	}
	bundle, err := readBoundedFile(bundlePath, maxBundleBytes, false)
	if err != nil {
		return nil, fmt.Errorf("bundle: %v", err)
	}
	sig, err := bundleSignature(bundle, doc)
	if err != nil {
		return nil, err
	}
	// SECURITY: nothing of the manifest is parsed or used before this check passes (CWE-347).
	sum := sha256.Sum256(doc)
	if !ecdsa.VerifyASN1(pub, sum[:], sig) {
		return nil, errors.New("manifest signature does not verify with the configured key")
	}
	return parseToolchainManifest(doc)
}

// parseToolchainManifest validates an authenticated manifest document.
func parseToolchainManifest(b []byte) (*ToolchainManifest, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // SECURITY: a misspelt key must not silently drop a control (CWE-20)
	var d manifestDoc
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("manifest is not valid: %v", err)
	}
	if dec.More() {
		return nil, errors.New("manifest has trailing data")
	}
	if d.Version != manifestVersion {
		return nil, fmt.Errorf("manifest_version must be %d", manifestVersion)
	}
	if !platTagRe.MatchString(d.Release) {
		return nil, errors.New("manifest release is invalid")
	}
	if len(d.Images) == 0 || len(d.Images) > maxManifestImages {
		return nil, fmt.Errorf("manifest must list 1-%d images", maxManifestImages)
	}
	m := &ToolchainManifest{release: d.Release, byHash: map[string]*manifestEntry{}}
	for i := range d.Images {
		e := &d.Images[i]
		if !platTagRe.MatchString(e.Name) || !platDigestRe.MatchString(e.Digest) {
			return nil, fmt.Errorf("manifest image %d has an invalid name or digest", i)
		}
		if m.byHash[e.Digest] != nil {
			return nil, fmt.Errorf("manifest lists digest %s twice", e.Digest)
		}
		o := e.OS
		if !platOSFamilies[o.Family] ||
			(o.Distro != "" && !platWordRe.MatchString(o.Distro)) ||
			(o.Version != "" && !platVersionRe.MatchString(o.Version)) ||
			(o.Arch != "" && !platWordRe.MatchString(o.Arch)) {
			return nil, fmt.Errorf("manifest image %d has an invalid os", i)
		}
		if len(e.Toolchains) > maxToolchains {
			return nil, fmt.Errorf("manifest image %d has more than %d toolchains", i, maxToolchains)
		}
		e.toolsByKey = map[string]map[string]bool{}
		for j, tc := range e.Toolchains {
			if !platLangRe.MatchString(tc.Language) || !platVersionRe.MatchString(tc.Version) ||
				(tc.Runtime != "" && !platLangRe.MatchString(tc.Runtime)) || len(tc.Tools) > maxToolsPerChain {
				return nil, fmt.Errorf("manifest image %d toolchain %d is invalid", i, j)
			}
			tools := map[string]bool{}
			for _, t := range tc.Tools {
				if !platToolRe.MatchString(t) {
					return nil, fmt.Errorf("manifest image %d toolchain %d has an invalid tool", i, j)
				}
				tools[t] = true
			}
			key := toolchainKey(tc)
			if e.toolsByKey[key] != nil {
				return nil, fmt.Errorf("manifest image %d lists %s twice", i, key)
			}
			e.toolsByKey[key] = tools
		}
		m.byHash[e.Digest] = e
	}
	return m, nil
}

// toolchainKey is the identity of a toolchain in a manifest and in the mismatch reasons.
func toolchainKey(tc Toolchain) string {
	return tc.Language + "/" + tc.Runtime + "@" + tc.Version
}

// ManifestCheck is the result of comparing one record with the manifest.
type ManifestCheck struct {
	State   string
	Image   string   // manifest name of the matched or mismatched image
	Release string   // release the manifest belongs to
	Reasons []string // for a mismatch: what goes beyond the entry ("os", "toolchain python/@3.13.1", "tool gcc")
}

// Check compares a runner's validated record with the manifest. A nil manifest is never asked:
// callers test for it first. The record may claim less than the entry holds, never more or other.
func (m *ToolchainManifest) Check(p *PlatformCaps) ManifestCheck {
	if p == nil || p.Image == nil || p.Image.Digest == "" {
		return ManifestCheck{State: manifestNoDigest, Release: m.release}
	}
	e := m.byHash[p.Image.Digest]
	if e == nil {
		return ManifestCheck{State: manifestUnlisted, Release: m.release}
	}
	out := ManifestCheck{State: manifestMatched, Image: e.Name, Release: m.release}
	if p.OS.Family != e.OS.Family || (p.OS.Distro != "" && p.OS.Distro != e.OS.Distro) ||
		(p.OS.Version != "" && p.OS.Version != e.OS.Version) || (e.OS.Arch != "" && p.OS.Arch != e.OS.Arch) {
		out.Reasons = append(out.Reasons, "os")
	}
	for _, tc := range p.Toolchains {
		tools, listed := e.toolsByKey[toolchainKey(tc)]
		if !listed {
			out.Reasons = append(out.Reasons, "toolchain "+toolchainKey(tc))
			continue
		}
		for _, t := range tc.Tools {
			if !tools[t] {
				out.Reasons = append(out.Reasons, "tool "+t)
			}
		}
	}
	if len(out.Reasons) > 0 {
		out.State = manifestMismatch
		sort.Strings(out.Reasons)
		if len(out.Reasons) > maxManifestReasons {
			out.Reasons = out.Reasons[:maxManifestReasons] // bounded listing (CWE-770)
		}
	}
	return out
}

// listing is the public view of a check for GET /v1/peers/capabilities. Only allow-listed
// values appear (CWE-79, CWE-117): names and digests passed the same patterns as the manifest.
func (c ManifestCheck) listing() Map {
	out := Map{"state": c.State, "release": c.Release}
	if c.Image != "" {
		out["image"] = c.Image
	}
	if len(c.Reasons) > 0 {
		out["reasons"] = append([]string{}, c.Reasons...)
	}
	return out
}
