//go:build windows

// File: perms_windows.go — DACL checks and settings for perms.go on Windows (see its header for the
// security notes). Uses golang.org/x/sys/windows for GetSecurityInfo/SetSecurityInfo.
package accounts

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// trusted returns the SIDs that may hold access: the current user, SYSTEM and Administrators.
func trusted() ([]*windows.SID, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sys, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, err
	}
	adm, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	return []*windows.SID{tu.User.Sid, sys, adm}, nil
}

// privateACL builds a DACL with full control for the current user and SYSTEM only.
func privateACL(inherit uint32) (*windows.ACL, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sys, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, err
	}
	var ea []windows.EXPLICIT_ACCESS
	for _, sid := range []*windows.SID{tu.User.Sid, sys} {
		ea = append(ea, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       inherit,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid)},
		})
	}
	return windows.ACLFromEntries(ea, nil)
}

// SECURITY: PROTECTED_DACL stops entries inherited from the parent folder from widening access.
const setDACL = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION

// restrictFile gives an open file a protected owner-only DACL before anything secret is written to it.
func restrictFile(f *os.File) error {
	acl, err := privateACL(windows.NO_INHERITANCE)
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, setDACL, nil, nil, acl, nil)
}

// restrictDir gives a directory a protected owner-only DACL that its new files inherit.
func restrictDir(dir string) error {
	acl, err := privateACL(windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, setDACL, nil, nil, acl, nil)
}

// checkSD refuses a security descriptor whose DACL allows access to anyone outside trusted().
// A missing (NULL) DACL means everyone has full access, so it is refused too.
func checkSD(sd *windows.SECURITY_DESCRIPTOR) error {
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("no access list (everyone has access)")
	}
	ok, err := trusted()
	if err != nil {
		return err
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return err
		}
		// Deny entries only narrow access; inherit-only entries do not apply to this object (its own new
		// files are restricted and checked themselves).
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		allowed := false
		for _, t := range ok {
			if sid.Equals(t) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("access is allowed to %s", sid.String())
		}
	}
	return nil
}

// fileIsPrivate reads the DACL through the open handle (no path lookup, CWE-367).
func fileIsPrivate(f *os.File, _ os.FileInfo) error {
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return checkSD(sd)
}

// dirIsPrivate reads the directory's DACL by name.
func dirIsPrivate(dir string, _ os.FileInfo) error {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return checkSD(sd)
}
