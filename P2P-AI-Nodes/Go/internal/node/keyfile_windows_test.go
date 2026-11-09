//go:build windows

package node

// Windows identity key file tests (NODE-SPEC 2.1); they run on the owner's PC. The cases mirror the C++ Windows tests.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

var procGetNamedSecurityInfo = keyAdvapi32.NewProc("GetNamedSecurityInfoW")

// readableByOthers reports whether the file's DACL allows Users, Everyone or Authenticated Users (or is NULL).
func readableByOthers(t *testing.T, path string) bool {
	p, _ := syscall.UTF16PtrFromString(path)
	var dacl, sd unsafe.Pointer
	if r, _, _ := procGetNamedSecurityInfo.Call(uintptr(unsafe.Pointer(p)), keySEFileObject, keyDACLInfo, 0, 0,
		uintptr(unsafe.Pointer(&dacl)), 0, uintptr(unsafe.Pointer(&sd))); r != 0 {
		t.Fatal("GetNamedSecurityInfo", r)
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(sd)))
	if dacl == nil {
		return true
	}
	var info aclSizeInformation
	procGetAclInformation.Call(uintptr(dacl), uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), keyACLSizeInformation)
	for i := uint32(0); i < info.AceCount; i++ {
		var ace unsafe.Pointer
		procGetAce.Call(uintptr(dacl), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if (*aceHeader)(ace).AceType == keyAllowedACE {
			sid := unsafe.Add(ace, 8)
			for _, k := range []uintptr{27, 1, 17} { // WinBuiltinUsersSid, WinWorldSid, WinAuthenticatedUserSid
				if wellKnown(sid, k) {
					return true
				}
			}
		}
	}
	return false
}

func TestWindowsKeyFileOwnerOnlyACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	a, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if readableByOthers(t, path) {
		t.Fatal("new key file readable by other accounts")
	}
	b, err := LoadOrCreateIdentity(path)
	if err != nil || a.PeerID != b.PeerID {
		t.Fatal(err)
	}
}

func TestWindowsKeyFileTightenedWhenInheritedACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	_ = os.WriteFile(path, []byte(strings.Repeat("a", 64)+"\n"), 0o600)
	// Grant Everyone (S-1-1-0) read so the test does not depend on the temp directory's inherited ACL.
	if out, err := exec.Command("icacls", path, "/grant", "*S-1-1-0:R").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	if !readableByOthers(t, path) {
		t.Fatal("setup: Everyone can't read")
	}
	id, err := LoadOrCreateIdentity(path)
	want, _ := NewIdentity(bytes.Repeat([]byte{0xaa}, 32))
	if err != nil || id.PeerID != want.PeerID {
		t.Fatal(err)
	}
	if readableByOthers(t, path) {
		t.Fatal("not tightened")
	}
}

func TestWindowsKeyFileRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadOrCreateIdentity(dir); err == nil {
		t.Error("directory accepted")
	}
	path := filepath.Join(dir, "node.key")
	for _, body := range []string{"not hex", strings.Repeat("a", 400)} {
		_ = os.WriteFile(path, []byte(body), 0o600)
		if _, err := LoadOrCreateIdentity(path); err == nil {
			t.Errorf("%q accepted", body)
		}
	}
	// SECURITY: a symlink at the path is refused, not followed (CWE-59). Creating one needs Developer Mode or admin.
	link, target := filepath.Join(dir, "link.key"), filepath.Join(dir, "target.key")
	_ = os.WriteFile(target, []byte(strings.Repeat("a", 64)), 0o600)
	if os.Symlink(target, link) == nil {
		if _, err := LoadOrCreateIdentity(link); err == nil {
			t.Error("symlink followed")
		}
	}
}
