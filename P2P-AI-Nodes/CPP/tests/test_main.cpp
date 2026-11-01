#include <iostream>
#include "test.hpp"

int main(int argc, char** argv) {
  std::string filter = argc > 1 ? argv[1] : "";
  int pass = 0, fail = 0;
  for (auto& t : registry()) {
    if (!filter.empty() && t.name.find(filter) == std::string::npos) continue;
    try {
      t.fn();
      std::cout << "[ OK ] " << t.name << "\n";
      pass++;
    } catch (const std::exception& e) {
      std::cout << "[FAIL] " << t.name << ": " << e.what() << "\n";
      fail++;
    }
  }
  std::cout << "tests: " << pass + fail << " pass: " << pass << " fail: " << fail << "\n";
  return fail ? 1 : 0;
}
