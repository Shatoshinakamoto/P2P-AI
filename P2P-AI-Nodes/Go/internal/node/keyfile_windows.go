//go:build windows

package node

// Windows part of the identity key file rules (NODE-SPEC 2.1; see keyfile.go). The same calls and rules as
// P2P-AI-Nodes/CPP/src/crypto.cpp:
//   - Create: CreateFileW(CREATE_NEW) with the security descriptor D:P(A;;FA;;;<user SID>)(A;;FA;;;SY), a protected
//     DACL (nothing inherited) applied atomically at creation. CREATE_NEW never opens a planted link (CWE-59, CWE-732).
//   - Load: CreateFileW(FILE_FLAG_OPEN_REPARSE_POINT) opens the path itself, never a link target; the checks and the
//     read use that one handle (CWE-367). Every allow ACE must name this account, SYSTEM or Administrators (the
//     OpenSSH private-key rule). An unsafe file this account (or Administrators) owns is tightened; others refused.
//
// The advapi32 calls go through syscall.NewLazyDLL. advapi32.dll and kernel32.dll are KnownDLLs, which Windows
// always loads from System32, so the DLL search order can't be used to plant a fake one (CWE-427).

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	keyReadControl          = 0x00020000
	keyWriteDAC             = 0x00040000
	keyFlagOpenReparsePoint = 0x00200000
	keyFlagWriteThrough     = 0x80000000
	keyAttrDirectory        = 0x00000010
	keyAttrReparsePoint     = 0x00000400
	keySEFileObject         = 1
	keyOwnerInfo            = 0x1
	keyDACLInfo             = 0x4
	keyProtectedDACLInfo    = 0x80000000
	keyAllowedACE           = 0
	keyDeniedACE            = 1
	keyWinLocalSystemSid    = 22
	keyWinBuiltinAdmins     = 26
	keyACLSizeInformation   = 2
	keySDDLRevision1        = 1
)

var (
	keyAdvapi32               = syscall.NewLazyDLL("advapi32.dll")
	procConvertStringSDToSD   = keyAdvapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procGetSecurityInfo       = keyAdvapi32.NewProc("GetSecurityInfo")
	procSetSecurityInfo       = keyAdvapi32.NewProc("SetSecurityInfo")
	procGetSecurityDescriptor = keyAdvapi32.NewProc("GetSecurityDescriptorDacl")
	procGetAclInformation     = keyAdvapi32.NewProc("GetAclInformation")
	procGetAce                = keyAdvapi32.NewProc("GetAce")
	procEqualSid              = keyAdvapi32.NewProc("EqualSid")
	procIsWellKnownSid        = keyAdvapi32.NewProc("IsWellKnownSid")
)

type aclSizeInformation struct{ AceCount, AclBytesInUse, AclBytesFree uint32 }

type aceHeader struct {
	AceType, AceFlags uint8
	AceSize           uint16
}

// keyUser is the token user of this process, kept alive while its SID is in use.
type keyUser struct {
	tu  *syscall.Tokenuser
	sid unsafe.Pointer
}

func currentKeyUser() (*keyUser, error) {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return nil, keyFileErr("cannot open the process token")
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return nil, keyFileErr("cannot read the process token user")
	}
	return &keyUser{tu: tu, sid: unsafe.Pointer(tu.User.Sid)}, nil
}

func (u *keyUser) is(sid unsafe.Pointer) bool {
	r, _, _ := procEqualSid.Call(uintptr(sid), uintptr(u.sid))
	runtime.KeepAlive(u.tu)
	return r != 0
}

func wellKnown(sid unsafe.Pointer, kind uintptr) bool {
	r, _, _ := procIsWellKnownSid.Call(uintptr(sid), kind)
	return r != 0
}

// ownerOnlySD builds D:P(A;;FA;;;<user>)(A;;FA;;;SY). The SID string comes from the token, never from input
// (CWE-74). The caller frees the result with syscall.LocalFree.
func (u *keyUser) ownerOnlySD() (unsafe.Pointer, error) {
	s, err := u.tu.User.Sid.String()
	if err != nil {
		return nil, keyFileErr("cannot format the user SID")
	}
	sddl, err := syscall.UTF16PtrFromString("D:P(A;;FA;;;" + s + ")(A;;FA;;;SY)")
	if err != nil {
		return nil, keyFileErr("cannot build the owner-only security descriptor")
	}
	var sd unsafe.Pointer
	r, _, _ := procConvertStringSDToSD.Call(uintptr(unsafe.Pointer(sddl)), keySDDLRevision1, uintptr(unsafe.Pointer(&sd)), 0)
	if r == 0 {
		return nil, keyFileErr("cannot build the owner-only security descriptor")
	}
	return sd, nil
}

// daclIsOwnerOnly: every allow ACE names this user, SYSTEM or Administrators; deny ACEs are fine; a NULL DACL
// (everyone full access) or any other ACE type (object, callback, conditional) is unsafe.
func (u *keyUser) daclIsOwnerOnly(dacl unsafe.Pointer) bool {
	if dacl == nil {
		return false
	}
	var info aclSizeInformation
	if r, _, _ := procGetAclInformation.Call(uintptr(dacl), uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), keyACLSizeInformation); r == 0 {
		return false
	}
	for i := uint32(0); i < info.AceCount; i++ {
		var ace unsafe.Pointer
		if r, _, _ := procGetAce.Call(uintptr(dacl), uintptr(i), uintptr(unsafe.Pointer(&ace))); r == 0 {
			return false
		}
		switch (*aceHeader)(ace).AceType {
		case keyDeniedACE:
			continue
		case keyAllowedACE:
		default:
			return false
		}
		sid := unsafe.Add(ace, 8) // ACCESS_ALLOWED_ACE: header (4) + mask (4), then the SID
		if u.is(sid) || wellKnown(sid, keyWinLocalSystemSid) || wellKnown(sid, keyWinBuiltinAdmins) {
			continue
		}
		return false
	}
	return true
}

func loadOrCreateSeed(path string) ([]byte, error) {
	u, err := currentKeyUser()
	if err != nil {
		return nil, err
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, keyFileErr("cannot open the file")
	}
	// Load: open the path itself, never what a reparse point points at (CWE-59). WRITE_DAC lets us tighten an
	// unsafe ACL; without it, fall back to a read-only check.
	flags := uint32(syscall.FILE_ATTRIBUTE_NORMAL | keyFlagOpenReparsePoint)
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|keyReadControl|keyWriteDAC, syscall.FILE_SHARE_READ, nil,
		syscall.OPEN_EXISTING, flags, 0)
	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		h, err = syscall.CreateFile(p, syscall.GENERIC_READ|keyReadControl, syscall.FILE_SHARE_READ, nil,
			syscall.OPEN_EXISTING, flags, 0)
	}
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return u.createSeedFile(p)
	}
	if err != nil {
		return nil, keyFileErr("cannot open the file")
	}
	defer syscall.CloseHandle(h)
	var fi syscall.ByHandleFileInformation
	if t, _ := syscall.GetFileType(h); t != syscall.FILE_TYPE_DISK || syscall.GetFileInformationByHandle(h, &fi) != nil ||
		fi.FileAttributes&(keyAttrReparsePoint|keyAttrDirectory) != 0 {
		return nil, keyFileErr("is not a regular file")
	}
	if fi.FileSizeHigh != 0 || fi.FileSizeLow > keyFileMax {
		return nil, keyFileErr("is too large")
	}
	var owner, dacl, sd unsafe.Pointer
	if r, _, _ := procGetSecurityInfo.Call(uintptr(h), keySEFileObject, keyOwnerInfo|keyDACLInfo,
		uintptr(unsafe.Pointer(&owner)), 0, uintptr(unsafe.Pointer(&dacl)), 0, uintptr(unsafe.Pointer(&sd))); r != 0 {
		return nil, keyFileErr("cannot read its permissions")
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(sd)))
	if !u.daclIsOwnerOnly(dacl) {
		// Older versions created the file with inherited ACLs (often readable by Users). Tighten a file this user
		// (or Administrators, the owner for elevated processes) owns; refuse any other owner (deny by default).
		if owner == nil || !(u.is(owner) || wellKnown(owner, keyWinBuiltinAdmins)) {
			return nil, keyFileErr("is readable by other accounts and owned by another user (fix its ACL)")
		}
		if err := u.tighten(h); err != nil {
			return nil, err
		}
		keyFileWarn(path, "readable by other accounts; its ACL is now owner-only")
	}
	buf := make([]byte, keyFileMax+1)
	defer wipe(buf)
	var got uint32
	if err := syscall.ReadFile(h, buf, &got, nil); err != nil {
		return nil, keyFileErr("cannot read the file")
	}
	if got > keyFileMax {
		return nil, keyFileErr("is too large")
	}
	return parseSeed(buf[:got])
}

// tighten replaces the DACL of the open file with the protected owner-only one.
func (u *keyUser) tighten(h syscall.Handle) error {
	sd, err := u.ownerOnlySD()
	if err != nil {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(sd)))
	var present, defaulted int32
	var dacl unsafe.Pointer
	if r, _, _ := procGetSecurityDescriptor.Call(uintptr(sd), uintptr(unsafe.Pointer(&present)), uintptr(unsafe.Pointer(&dacl)),
		uintptr(unsafe.Pointer(&defaulted))); r == 0 {
		return keyFileErr("cannot restrict its permissions (set an owner-only ACL)")
	}
	if r, _, _ := procSetSecurityInfo.Call(uintptr(h), keySEFileObject, keyDACLInfo|keyProtectedDACLInfo, 0, 0,
		uintptr(dacl), 0); r != 0 {
		return keyFileErr("cannot restrict its permissions (set an owner-only ACL)")
	}
	return nil
}

// createSeedFile: CREATE_NEW never opens or overwrites anything at the path (including a planted reparse point), and
// the owner-only protected DACL is applied atomically at creation (CWE-59, CWE-367, CWE-732). Written through and
// flushed before the key is used; deleted again if writing fails.
func (u *keyUser) createSeedFile(p *uint16) ([]byte, error) {
	sd, err := u.ownerOnlySD()
	if err != nil {
		return nil, err
	}
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), SecurityDescriptor: uintptr(sd)}
	h, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, &sa, syscall.CREATE_NEW,
		syscall.FILE_ATTRIBUTE_NORMAL|keyFlagWriteThrough, 0)
	syscall.LocalFree(syscall.Handle(uintptr(sd)))
	if err != nil {
		return nil, keyFileErr("cannot create the file")
	}
	seed, text, err := newSeedText()
	if err != nil {
		syscall.CloseHandle(h)
		_ = syscall.DeleteFile(p)
		return nil, err
	}
	defer wipe(text)
	var put uint32
	werr := syscall.WriteFile(h, text, &put, nil)
	if werr == nil && put != uint32(len(text)) {
		werr = errors.New("short write")
	}
	if werr == nil {
		werr = syscall.FlushFileBuffers(h)
	}
	syscall.CloseHandle(h)
	if werr != nil {
		_ = syscall.DeleteFile(p)
		wipe(seed)
		return nil, keyFileErr("cannot write the file")
	}
	return seed, nil
}
