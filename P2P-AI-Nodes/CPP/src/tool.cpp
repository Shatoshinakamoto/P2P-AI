// Bounded runner for local hardware tools (nvidia-smi, rocm-smi, PowerShell WMI, vm_stat). Added 2026-11-12.
//
// Purpose: the heartbeat and the self-training idle check read GPU and memory figures from vendor tools. A tool that
// hangs (a stuck GPU driver can do that) must not stall the node, so every run is limited to kToolTimeoutMs (5 s, the
// Go, Python and TypeScript nodes' limit), its output is cut at kToolMaxOutput bytes, and a failure yields "".
// Before this file the node used popen() with a shell command string and no time limit.
//
// Inputs: an argument list of fixed strings from models.cpp, never input from the network or the config.
// Output: the tool's standard output, or "" when it is missing, fails, or is too slow.
// Trust boundary: the tool's output is untrusted text; the parsers in models.cpp bound and validate it.
// Security controls:
//   - SECURITY: argv list, no shell (CWE-78): posix_spawnp on POSIX, CreateProcessW with a quoted command line on
//     Windows (no cmd.exe).
//   - SECURITY: time limit, then kill and reap (CWE-400; no zombie is left).
//   - SECURITY: output bound (CWE-770); stdin and stderr are the null device, so a tool cannot wait on input and its
//     messages never reach the node's log.
//   - SECURITY: the pipe ends are not inherited by other children (O_CLOEXEC / no-inherit handle), so a tool started
//     by another thread cannot keep this pipe open.
// Dependencies: the C++ standard library and the platform API (POSIX spawn/poll, Win32 CreateProcessW/pipes).
#include <algorithm>
#include <chrono>
#include <string>
#include <thread>
#include <vector>
#include "p2p.hpp"
#ifdef _WIN32
#include <windows.h>
#else
#include <cerrno>
#include <csignal>
#include <fcntl.h>
#include <poll.h>
#include <spawn.h>
#include <sys/wait.h>
#include <unistd.h>
extern char** environ;
#endif

namespace p2p {

namespace {
using Clock = std::chrono::steady_clock;
// After the tool exits, how long a grandchild that inherited its stdout may keep the pipe open before the run is
// reported as failed (the Rust node uses the same grace).
constexpr auto kPipeGrace = std::chrono::milliseconds(1000);

#ifdef _WIN32
// Quote one argument the way CommandLineToArgvW and the C runtime parse it (backslashes before a quote are doubled).
std::wstring quote_arg(const std::wstring& a) {
  if (!a.empty() && a.find_first_of(L" \t\n\v\"") == std::wstring::npos) return a;
  std::wstring q = L"\"";
  size_t bs = 0;
  for (wchar_t ch : a) {
    if (ch == L'\\') { bs++; continue; }
    if (ch == L'"') q.append(bs * 2 + 1, L'\\');
    else q.append(bs, L'\\');
    bs = 0;
    q.push_back(ch);
  }
  q.append(bs * 2, L'\\');
  q.push_back(L'"');
  return q;
}

std::wstring widen(const std::string& s) {
  if (s.empty()) return {};
  int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()), nullptr, 0);
  if (n <= 0) return {};
  std::wstring w(static_cast<size_t>(n), L'\0');
  MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()), &w[0], n);
  return w;
}
#endif
}  // namespace

std::string run_tool(const std::vector<std::string>& argv, int timeout_ms) {
  if (argv.empty() || argv[0].empty() || timeout_ms <= 0) return "";
  const auto deadline = Clock::now() + std::chrono::milliseconds(timeout_ms);
  std::string out;
  auto keep = [&out](const char* buf, size_t n) {
    // SECURITY: keep at most kToolMaxOutput bytes; the rest is read and dropped so the tool never blocks (CWE-770).
    if (out.size() < kToolMaxOutput) out.append(buf, std::min(n, kToolMaxOutput - out.size()));
  };
#ifdef _WIN32
  SECURITY_ATTRIBUTES sa{sizeof(SECURITY_ATTRIBUTES), nullptr, TRUE};
  HANDLE rd = nullptr, wr = nullptr;
  if (!CreatePipe(&rd, &wr, &sa, 0)) return "";
  // SECURITY: only the write end is inherited by the tool.
  SetHandleInformation(rd, HANDLE_FLAG_INHERIT, 0);
  HANDLE nul = CreateFileW(L"NUL", GENERIC_READ | GENERIC_WRITE, FILE_SHARE_READ | FILE_SHARE_WRITE, &sa, OPEN_EXISTING, 0, nullptr);
  if (nul == INVALID_HANDLE_VALUE) { CloseHandle(rd); CloseHandle(wr); return ""; }
  std::wstring cmd;
  for (size_t i = 0; i < argv.size(); i++) cmd += (i ? L" " : L"") + quote_arg(widen(argv[i]));
  STARTUPINFOW si{};
  si.cb = sizeof si;
  si.dwFlags = STARTF_USESTDHANDLES;
  si.hStdInput = nul;
  si.hStdOutput = wr;
  si.hStdError = nul;
  PROCESS_INFORMATION pi{};
  // SECURITY: lpApplicationName is null, so the first argument is looked up on PATH with ".exe" added; no shell runs.
  BOOL ok = CreateProcessW(nullptr, &cmd[0], nullptr, nullptr, TRUE, CREATE_NO_WINDOW, nullptr, nullptr, &si, &pi);
  CloseHandle(wr);
  CloseHandle(nul);
  if (!ok) { CloseHandle(rd); return ""; }
  CloseHandle(pi.hThread);
  bool exited = false, eof = false;
  Clock::time_point exit_at{};
  char buf[4096];
  while (!(exited && eof)) {
    auto now = Clock::now();
    if (now >= deadline || (exited && now - exit_at >= kPipeGrace)) break;
    DWORD avail = 0;
    if (!eof) {
      if (!PeekNamedPipe(rd, nullptr, 0, nullptr, &avail, nullptr)) eof = true;  // writer gone: ERROR_BROKEN_PIPE
      else if (avail > 0) {
        DWORD got = 0;
        if (ReadFile(rd, buf, static_cast<DWORD>(std::min<size_t>(avail, sizeof buf)), &got, nullptr) && got > 0) keep(buf, got);
        else eof = true;
        continue;
      }
    }
    if (!exited && WaitForSingleObject(pi.hProcess, 20) == WAIT_OBJECT_0) { exited = true; exit_at = Clock::now(); }
    else if (exited) Sleep(20);
  }
  CloseHandle(rd);
  DWORD code = 1;
  if (!exited) {
    // SECURITY: too slow: terminate and wait for it, report nothing (fail closed).
    TerminateProcess(pi.hProcess, 1);
    WaitForSingleObject(pi.hProcess, 2000);
    CloseHandle(pi.hProcess);
    return "";
  }
  GetExitCodeProcess(pi.hProcess, &code);
  CloseHandle(pi.hProcess);
  return (code == 0 && eof) ? out : std::string();
#else
  int fds[2];
#ifdef __linux__
  if (pipe2(fds, O_CLOEXEC) != 0) return "";
#else
  if (pipe(fds) != 0) return "";
  fcntl(fds[0], F_SETFD, FD_CLOEXEC);
  fcntl(fds[1], F_SETFD, FD_CLOEXEC);
#endif
  posix_spawn_file_actions_t fa;
  posix_spawn_file_actions_init(&fa);
  posix_spawn_file_actions_addopen(&fa, 0, "/dev/null", O_RDONLY, 0);
  posix_spawn_file_actions_adddup2(&fa, fds[1], 1);  // dup2 clears close-on-exec on the child's stdout only
  posix_spawn_file_actions_addopen(&fa, 2, "/dev/null", O_WRONLY, 0);
  std::vector<char*> args;
  for (auto& a : argv) args.push_back(const_cast<char*>(a.c_str()));
  args.push_back(nullptr);
  pid_t pid = -1;
  // SECURITY: posix_spawnp looks the tool up on PATH and executes it directly; no shell (CWE-78).
  int rc = posix_spawnp(&pid, argv[0].c_str(), &fa, nullptr, args.data(), environ);
  posix_spawn_file_actions_destroy(&fa);
  close(fds[1]);
  if (rc != 0) { close(fds[0]); return ""; }
  fcntl(fds[0], F_SETFL, fcntl(fds[0], F_GETFL) | O_NONBLOCK);
  bool exited = false, eof = false;
  int status = 0;
  Clock::time_point exit_at{};
  char buf[4096];
  while (!(exited && eof)) {
    if (!exited && waitpid(pid, &status, WNOHANG) == pid) { exited = true; exit_at = Clock::now(); }
    auto now = Clock::now();
    if (now >= deadline || (exited && now - exit_at >= kPipeGrace)) break;
    if (eof) { std::this_thread::sleep_for(std::chrono::milliseconds(20)); continue; }
    pollfd p{fds[0], POLLIN, 0};
    int pr = poll(&p, 1, 20);
    if (pr < 0 && errno != EINTR) { eof = true; continue; }
    if (pr <= 0) continue;
    ssize_t n = read(fds[0], buf, sizeof buf);
    if (n > 0) keep(buf, static_cast<size_t>(n));
    else if (n == 0 || (errno != EAGAIN && errno != EINTR)) eof = true;
  }
  close(fds[0]);
  if (!exited) {
    // SECURITY: too slow: kill and reap, report nothing (fail closed; no zombie is left).
    kill(pid, SIGKILL);
    waitpid(pid, &status, 0);
    return "";
  }
  return (eof && WIFEXITED(status) && WEXITSTATUS(status) == 0) ? out : std::string();
#endif
}

}  // namespace p2p
