//go:build windows

package accounts

// perms_windows_test.go — Windows helpers for the permission tests (perms.go): access is widened and
// checked through the DACL, since POSIX bits do not exist there.

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// loosen adds an "Everyone: read" entry to path's DACL, the way a careless share setting would.
func loosen(t *testing.T, path string) {
	t.Helper()
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	old, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ, AccessMode: windows.GRANT_ACCESS, Inheritance: windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(everyone)},
	}}, old)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
}

// tighten undoes loosen by setting the service's own protected DACL again.
func tighten(t *testing.T, path string) {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.IsDir() {
		err = restrictDir(path)
	} else {
		var f *os.File
		if f, err = os.OpenFile(path, os.O_RDWR, 0); err == nil {
			err = restrictFile(f)
			f.Close()
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

// assertPrivate fails unless only the current user, SYSTEM and Administrators have access.
func assertPrivate(t *testing.T, path string) {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.IsDir() {
		err = dirIsPrivate(path, st)
	} else {
		var f *os.File
		if f, err = os.Open(path); err == nil {
			err = fileIsPrivate(f, st)
			f.Close()
		}
	}
	if err != nil {
		t.Fatalf("%s is not private: %v", path, err)
	}
}
