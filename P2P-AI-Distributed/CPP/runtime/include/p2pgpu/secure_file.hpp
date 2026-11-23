// secure_file.hpp -- read a small operator file through one handle after checking who else may use it.
//
// Purpose: the stage programs read secrets (the identity seed), integrity-critical files (the trust file) and
//   per-run inputs (plan and prompt files). This is the one place that opens them, on POSIX and on Windows, so
//   both platforms apply the same rules: a regular file, a size bound, and an access rule checked on the opened
//   handle (no check-then-open race, CWE-367).
// Inputs / trust boundaries: the path comes from the operator's command line; the file's contents are returned
//   unparsed to the caller, which validates them.
// Security controls:
//   - FileRule::OwnerOnly (secrets): POSIX refuses any group/other permission bit; Windows refuses a DACL with an
//     allow entry for anyone but this account, SYSTEM or Administrators (the OpenSSH private-key rule), a NULL
//     DACL, or any ACE type it does not understand (CWE-732, NIST AC-6).
//   - FileRule::NotWritableByOthers (trust files): POSIX refuses group/other write; Windows refuses a write-type
//     right (write data, append, write DAC/owner, delete, generic write/all) granted to anyone else (CWE-732).
//   - Size bounded before and while reading (CWE-770). Reads go straight into the caller's buffer, which is
//     allocated once, so a secret is never copied into a second buffer the caller cannot wipe (CWE-226).
//   - POSIX opens with O_NONBLOCK (a FIFO cannot block before the regular-file check) and O_CLOEXEC; Windows
//     requires a disk file and opens it without inheritance (CWE-403).
// Dependencies: POSIX open/fstat/read, or Win32 CreateFileW/GetSecurityInfo/ReadFile (advapi32).
#pragma once

#include <cstddef>
#include <string>

namespace p2pgpu {

enum class FileRule {
  Any,                  // no access rule (plan and prompt files written by the caller)
  NotWritableByOthers,  // integrity: nobody else may change it (trust files)
  OwnerOnly,            // secrecy: nobody else may read or change it (identity seeds)
};

enum class FileReadError {
  None,
  Open,         // missing or not readable by this process
  NotRegular,   // directory, device, FIFO, pipe
  Permissions,  // the access rule failed
  TooLarge,     // larger than max_bytes (before or while reading)
  Read,         // I/O error while reading
};

// Reads the regular file at path (UTF-8) into out, at most max_bytes, after checking rule on the opened handle.
// On success out holds exactly the file's bytes. On failure out may hold a partial read; a caller reading a
// secret wipes out's whole capacity either way. A symlink is followed and the checks apply to its target (the
// way Kubernetes and most secret stores mount secrets).
FileReadError read_checked_file(const std::string& path, size_t max_bytes, FileRule rule, std::string& out);

// The fix to show when a file fails `rule` (FileReadError::Permissions), for this platform: "must not be
// accessible by group or others (chmod 600)" on POSIX, the icacls form on Windows. Static text, no path.
const char* permission_fix(FileRule rule);

}  // namespace p2pgpu
