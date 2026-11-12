// Tests of the bounded hardware tool runner (src/tool.cpp `run_tool`, added 2026-11-12) and of the GPU probe that
// uses it.
//
// Purpose: the heartbeat and the self-training idle check call vendor tools; a tool that hangs must not stall the
// node. These tests start stand-in commands that exist on every runner (sh, sleep and head on POSIX; cmd and ping on
// Windows) and, for the probe, a stand-in `nvidia-smi` script in a private temporary folder put first on PATH.
// Security checks pinned here: a slow tool is killed within its limit (CWE-400), output is cut at 1 MiB (CWE-770), a
// failing or missing tool reports nothing (fail closed), no shell is involved (an argument with shell syntax stays
// one literal argument, CWE-78). Nothing is sent over a network. Dependencies: the standard library and test.hpp.
#include <chrono>
#include <cstdlib>
#include <fstream>
#include <string>
#include "../src/p2p.hpp"
#include "test.hpp"
#ifndef _WIN32
#include <sys/stat.h>
#include <unistd.h>
#endif

using namespace p2p;
using ms = std::chrono::milliseconds;

namespace {
long long elapsed_ms(std::chrono::steady_clock::time_point t0) {
  return std::chrono::duration_cast<ms>(std::chrono::steady_clock::now() - t0).count();
}
}  // namespace

TEST(tool_limits_match_the_other_nodes) {
  CHECK_EQ(kToolTimeoutMs, 5000);
  CHECK_EQ(kToolMaxOutput, size_t{1} << 20);
}

TEST(tool_missing_or_empty_reports_nothing) {
  CHECK_EQ(run_tool({"p2pnode-no-such-tool-6f1c"}), "");
  CHECK_EQ(run_tool({}), "");
  CHECK_EQ(run_tool({""}), "");
}

#ifndef _WIN32
TEST(tool_success_returns_stdout) {
  CHECK_EQ(run_tool({"sh", "-c", "echo 'GPU A, 8192, 4096, 7, 40'"}), "GPU A, 8192, 4096, 7, 40\n");
}

TEST(tool_failure_reports_nothing) {
  CHECK_EQ(run_tool({"sh", "-c", "echo partial; exit 3"}), "");
}

TEST(tool_argument_is_never_shell_parsed) {
  // SECURITY: `echo` gets the text as one literal argument; a shell would have run the second command (CWE-78).
  CHECK_EQ(run_tool({"echo", "a; echo injected"}), "a; echo injected\n");
}

TEST(tool_slow_is_stopped_at_the_limit) {
  auto t0 = std::chrono::steady_clock::now();
  CHECK_EQ(run_tool({"sleep", "30"}, 300), "");
  CHECK(elapsed_ms(t0) < 3000);
}

TEST(tool_slow_with_early_output_reports_nothing) {
  CHECK_EQ(run_tool({"sh", "-c", "echo early; exec sleep 30"}, 300), "");
}

TEST(tool_output_is_bounded) {
  CHECK_EQ(run_tool({"sh", "-c", "head -c 3000000 /dev/zero"}).size(), kToolMaxOutput);
}

TEST(tool_grandchild_holding_the_pipe_does_not_block) {
  auto t0 = std::chrono::steady_clock::now();
  (void)run_tool({"sh", "-c", "sleep 30 & echo hi"});
  CHECK(elapsed_ms(t0) < 4000);
}

namespace {
// A private folder with one stand-in tool, put first on PATH for the duration of a test; restored on scope exit.
struct FakeTool {
  std::string dir, file, old_path;
  explicit FakeTool(const std::string& name, const std::string& script) {
    char tmpl[] = "/tmp/p2pnode-tool-XXXXXX";
    char* d = mkdtemp(tmpl);  // SECURITY: 0700, unique (CWE-377)
    if (!d) throw std::runtime_error("mkdtemp failed");
    dir = d;
    file = dir + "/" + name;
    std::ofstream(file) << "#!/bin/sh\n" << script << "\n";
    chmod(file.c_str(), 0700);
    const char* p = getenv("PATH");
    old_path = p ? p : "";
    setenv("PATH", (dir + ":" + old_path).c_str(), 1);
  }
  ~FakeTool() {
    setenv("PATH", old_path.c_str(), 1);
    // Remove the stand-in and the folder without a shell.
    unlink(file.c_str());
    rmdir(dir.c_str());
  }
};
}  // namespace

TEST(gpu_probe_reads_a_stand_in_nvidia_smi) {
  FakeTool t("nvidia-smi", "echo 'Fake GPU, 8192, 6144, 12, 41'");
  auto g = query_gpus();
  CHECK_EQ(g.size(), size_t{1});
  CHECK_EQ(g[0].model, "Fake GPU");
  CHECK_EQ(g[0].vendor, "nvidia");
}

TEST(gpu_probe_does_not_hang_on_a_stuck_nvidia_smi) {
  FakeTool t("nvidia-smi", "exec sleep 60");
  auto t0 = std::chrono::steady_clock::now();
  CHECK(query_gpus().empty());
  auto took = elapsed_ms(t0);
  CHECK(took >= kToolTimeoutMs - 500);
  CHECK(took < kToolTimeoutMs + 3000);
}
#else
TEST(tool_windows_success_returns_stdout) {
  std::string out = run_tool({"cmd", "/d", "/c", "echo gpu"});
  CHECK_EQ(out.substr(0, 3), "gpu");
}

TEST(tool_windows_slow_is_stopped_at_the_limit) {
  auto t0 = std::chrono::steady_clock::now();
  CHECK_EQ(run_tool({"ping", "-n", "30", "127.0.0.1"}, 300), "");
  CHECK(elapsed_ms(t0) < 3000);
}

TEST(tool_windows_failure_reports_nothing) {
  CHECK_EQ(run_tool({"cmd", "/d", "/c", "exit 3"}), "");
}
#endif
