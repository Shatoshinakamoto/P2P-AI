// fuzz_replay_main.cpp -- regression driver for the fuzz targets, built with any compiler.
//
// Purpose: run a fuzz target without libFuzzer, so every ctest build (GCC, MinGW, Clang) exercises the decoders
//   with hostile input. It feeds, in order:
//     1. the target's seeds (p2pgpu_fuzz_seeds);
//     2. every prefix of each seed (truncation) and every single-bit flip of its first 1024 bytes;
//     3. --mutations N deterministic random mutations per seed (default 2000; fixed PRNG seed, so a failure
//        reproduces exactly);
//     4. any files and directories named on the command line (a saved libFuzzer corpus or crash file).
//   `--write-seeds DIR` writes the seeds as files instead, to start a libFuzzer corpus.
//   Every operator new in the process is checked against an allocation limit (default 16 MiB, set with
//   --max-alloc-mb): one request over it aborts, the way libFuzzer's -malloc_limit_mb does under ASan. Inputs
//   are at most 1 MiB, so a decoder that asks for more than that at once is sizing memory from an unchecked
//   length field (CWE-789).
// Usage: fuzz_<target> [--mutations N] [--max-alloc-mb N] [--write-seeds DIR] [FILE|DIR]...
//   Exit 0 when every input passed; a failed FUZZ_CHECK, the allocation limit or a sanitizer aborts the process.
// Inputs / trust boundary: the files given are test inputs from the developer (regular files up to 1 MiB are
//   read; anything else is skipped). The PRNG is std::mt19937_64 with a fixed seed: test-input generation
//   only, never used for anything secret (CWE-338 does not apply).
// Security: see fuzz_harness.hpp.
// Dependencies: C++17 standard library (filesystem, random).
#include <algorithm>
#include <atomic>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <new>
#include <random>
#include <string>

#include "fuzz_harness.hpp"

// ---- Allocation guard ----------------------------------------------------------------------------------------
// Replacement global operator new/delete (C++ [new.delete.single]; the array, nothrow and sized forms fall back to
// these by default). Only the replay binaries link this file, never the runtime library or the production
// binaries. operator new is used by std::vector, std::string and every container, so a reserve() or resize()
// sized by a hostile length field shows up here even when the memory is never touched.
// SECURITY: catches allocation driven by untrusted lengths before it can exhaust memory (CWE-770, CWE-789).
namespace {
std::atomic<std::size_t> g_alloc_limit{std::size_t{16} << 20};
}  // namespace

void* operator new(std::size_t n) {
  const std::size_t limit = g_alloc_limit.load(std::memory_order_relaxed);
  if (n > limit) {
    std::fprintf(stderr, "fuzz-replay: one allocation of %zu bytes is over the %zu-byte limit (CWE-789)\n", n,
                 limit);
    std::abort();
  }
  if (void* p = std::malloc(n == 0 ? 1 : n)) return p;
  throw std::bad_alloc();
}
void operator delete(void* p) noexcept { std::free(p); }
void operator delete(void* p, std::size_t) noexcept { std::free(p); }

namespace {

size_t g_runs = 0;

void run(const std::vector<uint8_t>& in) {
  // libFuzzer never passes a null pointer; mirror that for empty inputs.
  static const uint8_t kEmpty = 0;
  LLVMFuzzerTestOneInput(in.empty() ? &kEmpty : in.data(), in.size());
  ++g_runs;
}

// Byte values that tend to hit edge cases in length and type fields.
constexpr uint8_t kInteresting[] = {0x00, 0x01, 0x02, 0x7f, 0x80, 0xfe, 0xff, 0x10, 0x20, 0x40};

std::vector<uint8_t> mutate(const std::vector<uint8_t>& seed, std::mt19937_64& rng) {
  std::vector<uint8_t> m = seed;
  const int rounds = 1 + static_cast<int>(rng() % 4);
  for (int k = 0; k < rounds; ++k) {
    const size_t n = m.size();
    const size_t at = n ? static_cast<size_t>(rng() % n) : 0;
    switch (rng() % 7) {
      case 0:  // overwrite one byte with a random value
        if (n) m[at] = static_cast<uint8_t>(rng());
        break;
      case 1:  // overwrite one byte with an interesting value
        if (n) m[at] = kInteresting[rng() % sizeof(kInteresting)];
        break;
      case 2:  // insert a random byte
        m.insert(m.begin() + static_cast<std::ptrdiff_t>(at), static_cast<uint8_t>(rng()));
        break;
      case 3:  // delete a run of up to 8 bytes
        if (n) m.erase(m.begin() + static_cast<std::ptrdiff_t>(at),
                       m.begin() + static_cast<std::ptrdiff_t>(std::min(n, at + 1 + rng() % 8)));
        break;
      case 4: {  // write a 32-bit "huge length" (big- or little-endian) over 4 bytes
        if (n >= 4) {
          const size_t p = static_cast<size_t>(rng() % (n - 3));
          const uint32_t v = (rng() & 1) ? 0xffffffffu : static_cast<uint32_t>(rng());
          std::memcpy(&m[p], &v, 4);
        }
        break;
      }
      case 5: {  // duplicate a chunk (repeated fields, overlong arrays)
        if (n) {
          const size_t len = std::min<size_t>(n - at, 1 + rng() % 32);
          std::vector<uint8_t> chunk(m.begin() + static_cast<std::ptrdiff_t>(at),
                                     m.begin() + static_cast<std::ptrdiff_t>(at + len));
          m.insert(m.begin() + static_cast<std::ptrdiff_t>(at), chunk.begin(), chunk.end());
        }
        break;
      }
      default:  // truncate at a random point
        m.resize(at);
        break;
    }
  }
  return m;
}

bool read_file(const std::filesystem::path& p, std::vector<uint8_t>& out) {
  std::error_code ec;
  if (!std::filesystem::is_regular_file(p, ec) || std::filesystem::file_size(p, ec) > (1u << 20)) return false;
  std::ifstream f(p, std::ios::binary);
  out.assign(std::istreambuf_iterator<char>(f), std::istreambuf_iterator<char>());
  return static_cast<bool>(f) || f.eof();
}

}  // namespace

int main(int argc, char** argv) {
  size_t mutations = 2000;
  std::vector<std::filesystem::path> paths;
  for (int i = 1; i < argc; ++i) {
    const std::string a = argv[i];
    if (a == "--mutations" && i + 1 < argc) {
      mutations = static_cast<size_t>(std::strtoull(argv[++i], nullptr, 10));
    } else if (a == "--max-alloc-mb" && i + 1 < argc) {
      const unsigned long long mb = std::strtoull(argv[++i], nullptr, 10);
      // Bounded so the shift cannot overflow; 0 or junk falls back to the 16 MiB default.
      g_alloc_limit.store(mb >= 1 && mb <= 4096 ? static_cast<std::size_t>(mb) << 20 : std::size_t{16} << 20);
    } else if (a == "--write-seeds" && i + 1 < argc) {
      const std::filesystem::path dir = argv[++i];
      std::filesystem::create_directories(dir);
      size_t k = 0;
      for (const auto& s : p2pgpu_fuzz_seeds()) {
        std::ofstream f(dir / ("seed-" + std::to_string(k++)), std::ios::binary);
        f.write(reinterpret_cast<const char*>(s.data()), static_cast<std::streamsize>(s.size()));
      }
      std::printf("fuzz-replay: wrote %zu seeds to %s\n", k, dir.string().c_str());
      return 0;
    } else {
      paths.emplace_back(a);
    }
  }

  const auto seeds = p2pgpu_fuzz_seeds();
  std::mt19937_64 rng(0x5eedf00dULL);  // fixed: a failure must reproduce exactly
  for (const auto& s : seeds) {
    run(s);
    for (size_t len = 0; len < s.size(); ++len) run(std::vector<uint8_t>(s.begin(), s.begin() + static_cast<std::ptrdiff_t>(len)));
    for (size_t i = 0; i < std::min<size_t>(s.size(), 1024); ++i)
      for (int b = 0; b < 8; ++b) {
        auto f = s;
        f[i] ^= static_cast<uint8_t>(1u << b);
        run(f);
      }
    for (size_t k = 0; k < mutations; ++k) run(mutate(s, rng));
  }
  for (const auto& p : paths) {
    std::error_code ec;
    std::vector<uint8_t> in;
    if (std::filesystem::is_directory(p, ec)) {
      for (const auto& e : std::filesystem::recursive_directory_iterator(p, ec))
        if (read_file(e.path(), in)) run(in);
    } else if (read_file(p, in)) {
      run(in);
    }
  }
  std::printf("fuzz-replay: %zu seeds, %zu inputs, all passed\n", seeds.size(), g_runs);
  return 0;
}
