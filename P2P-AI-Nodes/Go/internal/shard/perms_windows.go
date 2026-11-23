//go:build windows

package shard

// perms_windows.go -- the Windows rule for p2pshard's secret files (enroll token, signing key).
//
// Security: the same rule as the C++ stage programs (P2P-AI-Distributed/CPP/runtime/src/secure_file.cpp) and the
// OpenSSH private-key rule: every allow entry of the file's DACL must name this account, SYSTEM or
// Administrators; a NULL DACL (everyone, full access) and any ACE type other than plain allow/deny are refused
// (CWE-732, NIST AC-6). Inherit-only entries do not apply to the file itself and are skipped.
// Dependencies: golang.org/x/sys/windows (already a module dependency for the AppContainer toolhost).

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// secretPermsOK refuses a secret file that another account can use.
func secretPermsOK(path string) error {
	refuse := errors.New(path + " must be accessible only by this account, SYSTEM and Administrators " +
		"(icacls FILE /inheritance:r /grant:r %USERNAME%:F)")
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return errors.New("cannot read the permissions of " + path)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return refuse // a NULL DACL grants everyone full access
	}
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return errors.New("cannot read the process token user")
	}
	me := tu.User.Sid
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return refuse
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
		default:
			return refuse // object, callback or conditional entries: not understood, so refused
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.Equals(me) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			continue
		}
		return refuse
	}
	return nil
}
