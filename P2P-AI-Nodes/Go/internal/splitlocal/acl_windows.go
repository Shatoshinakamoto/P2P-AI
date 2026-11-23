//go:build windows

package splitlocal

// acl_windows.go -- owner-only folders on Windows.
//
// Security: the helper's state folder holds the stage keys, identity seeds and copies of the gateway secrets. A
// folder under the setup directory inherits that directory's ACL, which on a data drive often lets Everyone or
// Users read (seen on the maintainer PC: D:\ grants Everyone full control). restrictDir replaces it with a
// protected DACL (no inheritance from above) that gives full control to this account, SYSTEM and Administrators
// only, inherited by every file and folder created inside. That is the rule the stage programs and p2pshard check
// (secure_file.cpp, internal/shard/perms_windows.go; CWE-732, NIST AC-6).
// Dependencies: golang.org/x/sys/windows (already a module dependency).

import (
	"golang.org/x/sys/windows"
)

func restrictDir(dir string) error {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	me := tu.User.Sid.String()
	// SECURITY: P = protected (parent ACEs are not inherited); OICI = files and subfolders inherit these entries.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + me + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
