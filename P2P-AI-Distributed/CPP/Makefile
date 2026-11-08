# Makefile -- builds runtime tests and smoke demo with hardened flags (CLAUDE.md section 3).
# Flags: -fstack-protector-strong, _FORTIFY_SOURCE=3, PIE, full RELRO/now, -Wall -Wextra -Werror.
# Optional libraries: -lsodium (Ed25519), -lssl -lcrypto (mTLS), -lzstd (compression).
#   Define HAVE_ZSTD/HAVE_LZ4/HAVE_SODIUM/HAVE_OPENSSL via CXXFLAGS when libraries are available.
CXX      ?= g++
ifeq ($(OS),Windows_NT)
# PE/COFF linkers do not implement ELF PIE/RELRO flags or glibc fortify.
# Retain compiler diagnostics and stack protection; request Windows ASLR/DEP.
CXXFLAGS := -std=c++20 -O2 -Wall -Wextra -Wpedantic -Werror -fstack-protector-strong \
            -Iruntime/include
LDFLAGS  := -Wl,--dynamicbase,--nxcompat
else
CXXFLAGS := -std=c++20 -O2 -Wall -Wextra -Wpedantic -Werror -fstack-protector-strong \
            -D_FORTIFY_SOURCE=3 -fPIE -Iruntime/include
LDFLAGS  := -pie -Wl,-z,relro,-z,now
endif
BUILD    := build

# Optional production crypto/compression libraries (uncomment when installed):
# CXXFLAGS += -DHAVE_SODIUM -DHAVE_OPENSSL -DHAVE_ZSTD -DHAVE_LZ4
# LDFLAGS  += -lsodium -lssl -lcrypto -lzstd -llz4

.PHONY: all test smoke clean crypto-test
all: $(BUILD)/test_runtime $(BUILD)/smoke
$(BUILD)/test_runtime: runtime/tests/test_runtime.cpp runtime/src/gguf.cpp runtime/src/llama_adapter.cpp runtime/src/tcp_channel.cpp runtime/src/cluster_planner.cpp runtime/src/prompt_verifier.cpp runtime/src/compression.cpp runtime/src/ed25519_verifier.cpp runtime/src/mtls_transport.cpp $(wildcard runtime/include/p2pgpu/*.hpp)
	@mkdir -p $(BUILD) && $(CXX) $(CXXFLAGS) $^ -o $@ $(LDFLAGS)
$(BUILD)/smoke: runtime/src/smoke_main.cpp runtime/src/gguf.cpp runtime/src/llama_adapter.cpp runtime/src/tcp_channel.cpp runtime/src/cluster_planner.cpp runtime/src/prompt_verifier.cpp runtime/src/compression.cpp runtime/src/ed25519_verifier.cpp runtime/src/mtls_transport.cpp $(wildcard runtime/include/p2pgpu/*.hpp)
	@mkdir -p $(BUILD) && $(CXX) $(CXXFLAGS) $^ -o $@ $(LDFLAGS)
crypto-test: $(BUILD)/test_runtime ; ./$(BUILD)/test_runtime
test: $(BUILD)/test_runtime ; ./$(BUILD)/test_runtime
smoke: $(BUILD)/smoke ; ./$(BUILD)/smoke
clean: ; rm -rf $(BUILD)
