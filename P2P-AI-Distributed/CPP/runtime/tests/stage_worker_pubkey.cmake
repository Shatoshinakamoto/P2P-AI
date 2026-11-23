# stage_worker_pubkey.cmake -- ctest `stage_worker_print_public_key`.
# Run with: cmake -DWORKER=<p2p_stage_worker> -DWORK=<scratch dir in the build tree> -P this
#
# Purpose: end-to-end check of `p2p_stage_worker --print-public-key SEED`, the helper operators use to put a
#   node's Ed25519 public key into its peers' trust files.
# Cases:
#   1. a 0600 seed 000102..1f prints exactly the public key OpenSSL derives for that seed
#      (03a107bf...31b8, computed independently with `openssl pkey` from the raw seed; the RFC 8032 key format);
#   2. the same seed with mode 0644 is refused with exit 2 and never printed (CWE-732);
#   3. a missing argument is a usage error (exit 2).
# Security: the seed is a fixed, public TEST value, written only under WORK in the build tree and removed at the
#   end. It must never be used as a real node key. The output is checked to contain the public key only.
cmake_minimum_required(VERSION 3.20)

if(NOT WORKER OR NOT WORK)
  message(FATAL_ERROR "usage: cmake -DWORKER=<binary> -DWORK=<dir> -P stage_worker_pubkey.cmake")
endif()

set(seed_hex "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
set(want_pub "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
set(failures 0)

file(REMOVE_RECURSE "${WORK}")
file(MAKE_DIRECTORY "${WORK}")
set(seed "${WORK}/seed.hex")

# Case 1: owner-only seed -> the expected public key on stdout, exit 0.
file(WRITE "${seed}" "${seed_hex}\n")
# SECURITY: owner read/write only, the mode the loader requires for a secret seed. On Windows the loader checks
# the DACL instead, so the file gets a protected owner-only DACL (inheritance removed, this account full control).
file(CHMOD "${seed}" PERMISSIONS OWNER_READ OWNER_WRITE)
if(WIN32)
  execute_process(COMMAND icacls "${seed}" /inheritance:r /grant:r "$ENV{USERNAME}:F" RESULT_VARIABLE acl_rc OUTPUT_QUIET)
  if(NOT acl_rc EQUAL 0)
    message(FATAL_ERROR "icacls could not make the test seed owner-only")
  endif()
endif()
execute_process(COMMAND "${WORKER}" --print-public-key "${seed}"
  RESULT_VARIABLE rc OUTPUT_VARIABLE out ERROR_VARIABLE err TIMEOUT 30)
string(STRIP "${out}" out)
if(NOT rc EQUAL 0 OR NOT out STREQUAL want_pub)
  message(SEND_ERROR "case 1: expected exit 0 and ${want_pub}, got exit ${rc}, stdout '${out}', stderr '${err}'")
  math(EXPR failures "${failures} + 1")
endif()
if(out MATCHES "${seed_hex}")
  message(SEND_ERROR "case 1: the seed itself was printed")
  math(EXPR failures "${failures} + 1")
endif()

# Case 2: group/other-readable seed -> refused, nothing on stdout.
file(CHMOD "${seed}" PERMISSIONS OWNER_READ OWNER_WRITE GROUP_READ WORLD_READ)
if(WIN32)
  # Windows: Everyone (S-1-1-0) may read the file, the counterpart of mode 0644.
  execute_process(COMMAND icacls "${seed}" /grant "*S-1-1-0:R" RESULT_VARIABLE acl_rc OUTPUT_QUIET)
endif()
execute_process(COMMAND "${WORKER}" --print-public-key "${seed}"
  RESULT_VARIABLE rc OUTPUT_VARIABLE out ERROR_VARIABLE err TIMEOUT 30)
# The refusal text differs by OS: POSIX names the mode bits, Windows names the accounts its DACL rule allows.
if(WIN32)
  set(want_err "must be accessible only by this account, SYSTEM and Administrators")
else()
  set(want_err "must not be accessible by group or others")
endif()
if(NOT rc EQUAL 2 OR NOT out STREQUAL "" OR NOT err MATCHES "${want_err}")
  message(SEND_ERROR "case 2: expected exit 2 and a permission error, got exit ${rc}, stdout '${out}', stderr '${err}'")
  math(EXPR failures "${failures} + 1")
endif()

# Case 3: missing seed argument -> usage error.
execute_process(COMMAND "${WORKER}" --print-public-key
  RESULT_VARIABLE rc OUTPUT_VARIABLE out ERROR_VARIABLE err TIMEOUT 30)
if(NOT rc EQUAL 2)
  message(SEND_ERROR "case 3: expected exit 2, got ${rc}")
  math(EXPR failures "${failures} + 1")
endif()

file(REMOVE_RECURSE "${WORK}")
if(failures GREATER 0)
  message(FATAL_ERROR "stage_worker_print_public_key: ${failures} case(s) failed")
endif()
message(STATUS "stage_worker_print_public_key: 3 cases passed")
