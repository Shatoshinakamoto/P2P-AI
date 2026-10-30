// smoke_main.cpp -- end-to-end in-process demo: plan an 80-layer model over two 24 GiB devices,
// run the two stages through real frame encode/decode, compare with single-backend execution.
// This is NOT real GPU inference and uses NO sockets (see docs/TEST_RESULTS.md for status).
#include <cstdio>
#include <cstring>
#include "p2pgpu/pipeline_planner.hpp"
#include "p2pgpu/stage_runner.hpp"
using namespace p2pgpu;

int main() {
  constexpr uint64_t GiB = 1ull << 30, MiB = 1ull << 20;
  PlannerInput in;
  in.layer_count = 80;
  in.weight_bytes_per_layer = 480 * MiB;
  in.kv_bytes_per_layer = 32 * MiB;
  in.runtime_overhead_bytes = 1 * GiB;
  in.devices = {{"peer-a", 0, 24 * GiB}, {"peer-b", 0, 24 * GiB}};
  in.link_latency_us = {300};
  auto plan = plan_pipeline(in);
  if (!plan.ok()) { std::printf("FAIL planner: %s\n", to_string(plan.error().code)); return 1; }
  for (const auto& s : plan.value())
    std::printf("stage%u=%u..%u peer=%s\n", s.index, s.layer_begin, s.layer_end - 1, s.peer_id.c_str());

  CpuBackend b0, b1, ref;
  StageRunner r0(b0, 7), r1(b1, 7);
  if (!r0.prepare(plan.value()[0]).ok() || !r1.prepare(plan.value()[1]).ok()) return 1;
  (void)ref.load_stage(0, 80);

  Activation a; a.desc = {DType::F32, {1, 4}}; a.data.resize(16);
  const float v[4] = {0.5f, 1.0f, -2.0f, 3.25f};
  std::memcpy(a.data.data(), v, 16);
  auto expect = ref.forward(a);
  auto f0 = encode_frame(MsgType::Activation, 7, 0, encode_activation(a).value());
  auto m = r0.handle(f0.value());
  if (!m.ok()) return 1;
  auto o = r1.handle(m.value());
  if (!o.ok()) return 1;
  auto fin = decode_activation(decode_frame(o.value()).value().payload);
  const bool same = fin.ok() && fin.value().data == expect.value().data;
  std::printf("%s: two-stage pipeline output %s single-backend output\n", same ? "PASS" : "FAIL",
              same ? "==" : "!=");
  return same ? 0 : 1;
}
