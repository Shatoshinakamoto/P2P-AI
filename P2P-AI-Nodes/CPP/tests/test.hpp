// Minimal self-registering test harness (no external test framework dependency).
#pragma once
#include <functional>
#include <stdexcept>
#include <string>
#include <vector>
#include <sstream>

struct TestCase { std::string name; std::function<void()> fn; };
inline std::vector<TestCase>& registry() { static std::vector<TestCase> r; return r; }
struct Reg { Reg(const char* n, std::function<void()> f) { registry().push_back({n, f}); } };

#define TEST(n) static void n(); static Reg reg_##n(#n, n); static void n()
#define CHECK(c) do { if (!(c)) { std::ostringstream o_; o_ << __FILE__ << ":" << __LINE__ << " CHECK failed: " #c; throw std::runtime_error(o_.str()); } } while (0)
#define CHECK_EQ(a, b) do { auto&& x_ = (a); auto&& y_ = (b); if (!(x_ == y_)) { std::ostringstream o_; o_ << __FILE__ << ":" << __LINE__ << " CHECK_EQ failed: " #a " == " #b; throw std::runtime_error(o_.str()); } } while (0)
