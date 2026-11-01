# CMakeLists.txt -- P2P GPU distributed AI model network runtime.
#
# Purpose: builds the C++20 runtime library (p2pgpu_runtime), the unit/integration test
#   binary (test_runtime) and the smoke demo. Works with MinGW/MSVC/GCC/Clang.
# Security: CM-6/SA-15 hardened flags applied when the toolchain supports them
#   (stack protector, FORTIFY, PIE/RELRO on ELF, warnings-as-errors for OUR code only).
#   Third-party sources are fetched at PINNED tags/commits (SLSA / NIST SP 800-161);
#   override with -DP2PGPU_FETCH_DEPS=OFF to use system packages instead.
# Dependencies: zstd v1.5.7, lz4 v1.10.0, libsodium (via libsodium-cmake pinned commit),
#   optional OpenSSL (mTLS) found via find_package -- the mTLS transport is skipped if absent.
cmake_minimum_required(VERSION 3.20)
project(p2pgpu_runtime LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

option(P2PGPU_FETCH_DEPS "Fetch zstd/lz4/libsodium from pinned upstream sources" ON)
option(P2PGPU_WERROR "Treat warnings in project code as errors" ON)
option(P2PGPU_ENABLE_MTLS "Build the OpenSSL mTLS transport when OpenSSL is found" ON)
option(P2PGPU_ENABLE_VULKAN "Detect Vulkan devices if the Vulkan SDK/loader is found" ON)
option(P2PGPU_ENABLE_CUDA "Detect NVIDIA devices if the CUDA Toolkit is found" ON)
option(P2PGPU_ENABLE_HIP "Detect AMD devices if HIP/ROCm is found" ON)

include(CheckCXXCompilerFlag)
include(FetchContent)

# ---- Dependencies -------------------------------------------------------------------
if(P2PGPU_FETCH_DEPS)
  set(ZSTD_BUILD_PROGRAMS OFF CACHE BOOL "" FORCE)
  set(ZSTD_BUILD_TESTS OFF CACHE BOOL "" FORCE)
  set(ZSTD_BUILD_SHARED OFF CACHE BOOL "" FORCE)
  set(ZSTD_BUILD_STATIC ON CACHE BOOL "" FORCE)
  # Tarball URLs + SHA-256 pins (no git submodule/sh dependency; SLSA-style integrity).
  FetchContent_Declare(zstd  # v1.5.7
    URL https://github.com/facebook/zstd/archive/ac66b19e6bd6b83238bf008eecc1298105298532.tar.gz
    URL_HASH SHA256=566EA800F5DF33B0B76E3FB2B93F95FFB58E82449074341B11FF2882B10CBC64
    SOURCE_SUBDIR build/cmake DOWNLOAD_EXTRACT_TIMESTAMP TRUE)
  set(LZ4_BUILD_CLI OFF CACHE BOOL "" FORCE)
  set(LZ4_BUILD_LEGACY_LZ4C OFF CACHE BOOL "" FORCE)
  set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)
  set(BUILD_STATIC_LIBS ON CACHE BOOL "" FORCE)
  FetchContent_Declare(lz4  # v1.10.0
    URL https://github.com/lz4/lz4/archive/ebb370ca83af193212df4dcbadcc5d87bc0de2f0.tar.gz
    URL_HASH SHA256=EB1A93E934D4FD29DF6E2061BA0BF447568561764D758F4A5662C0E29370FFA9
    SOURCE_SUBDIR build/cmake DOWNLOAD_EXTRACT_TIMESTAMP TRUE)
  set(SODIUM_DISABLE_TESTS ON CACHE BOOL "" FORCE)
  # libsodium-cmake expects the libsodium sources in its libsodium/ subdir (a git submodule).
  FetchContent_Declare(sodium_cmake
    URL https://github.com/robinlinden/libsodium-cmake/archive/9b2848dfc1b917a9410f0de9d81059b26cbfaa8d.tar.gz
    URL_HASH SHA256=DFE8E7A8291A940A41C2EF73CC94B36981C28769A726892225EB27960CB443DD
    SOURCE_DIR ${CMAKE_BINARY_DIR}/_deps/sodium-wrapper DOWNLOAD_EXTRACT_TIMESTAMP TRUE)
  FetchContent_Declare(sodium_upstream  # libsodium 1.0.20
    URL https://github.com/jedisct1/libsodium/releases/download/1.0.20-RELEASE/libsodium-1.0.20.tar.gz
    URL_HASH SHA256=EBB65EF6CA439333C2BB41A0C1990587288DA07F6C7FD07CB3A18CC18D30CE19
    SOURCE_DIR ${CMAKE_BINARY_DIR}/_deps/sodium-wrapper/libsodium DOWNLOAD_EXTRACT_TIMESTAMP TRUE)
  FetchContent_MakeAvailable(zstd lz4)
  if(NOT TARGET sodium)
    FetchContent_GetProperties(sodium_cmake)
    if(NOT sodium_cmake_POPULATED)
      cmake_policy(PUSH)
      if(POLICY CMP0169)
        cmake_policy(SET CMP0169 OLD)
      endif()
      FetchContent_Populate(sodium_cmake)
      FetchContent_Populate(sodium_upstream)
      cmake_policy(POP)
    endif()
    add_subdirectory(${CMAKE_BINARY_DIR}/_deps/sodium-wrapper ${CMAKE_BINARY_DIR}/_deps/sodium-build EXCLUDE_FROM_ALL)
  endif()
  set(P2PGPU_ZSTD_TARGET libzstd_static)
  set(P2PGPU_LZ4_TARGET lz4_static)
  set(P2PGPU_SODIUM_TARGET sodium)
  # Fetched libs expose include dirs only in their own tree; add them explicitly.
  set(P2PGPU_EXTRA_INCLUDES ${zstd_SOURCE_DIR}/lib ${lz4_SOURCE_DIR}/lib
    ${CMAKE_BINARY_DIR}/_deps/sodium-wrapper/libsodium/src/libsodium/include)
else()
  find_package(zstd CONFIG REQUIRED)
  find_package(lz4 CONFIG REQUIRED)
  find_package(unofficial-sodium CONFIG REQUIRED)
  set(P2PGPU_ZSTD_TARGET zstd::libzstd)
  set(P2PGPU_LZ4_TARGET lz4::lz4)
  set(P2PGPU_SODIUM_TARGET unofficial-sodium::sodium)
endif()

set(P2PGPU_MTLS OFF)
if(P2PGPU_ENABLE_MTLS)
  find_package(OpenSSL QUIET)
  if(OpenSSL_FOUND OR OPENSSL_FOUND)
    set(P2PGPU_MTLS ON)
  else()
    message(STATUS "OpenSSL not found: mTLS transport NOT built (plain TCP is DEV ONLY)")
  endif()
endif()

# ---- Library ------------------------------------------------------------------------
set(P2PGPU_SOURCES
  runtime/src/gguf.cpp runtime/src/llama_adapter.cpp runtime/src/tcp_channel.cpp
  runtime/src/cluster_planner.cpp runtime/src/prompt_verifier.cpp runtime/src/compression.cpp
  runtime/src/ed25519_verifier.cpp runtime/src/control_plane.cpp runtime/src/gguf_cpu_backend.cpp
  runtime/src/backend_registry.cpp)
if(P2PGPU_MTLS)
  list(APPEND P2PGPU_SOURCES runtime/src/mtls_transport.cpp)
endif()

add_library(p2pgpu_runtime STATIC ${P2PGPU_SOURCES})
target_include_directories(p2pgpu_runtime PUBLIC runtime/include)
target_include_directories(p2pgpu_runtime PRIVATE ${P2PGPU_EXTRA_INCLUDES})
target_compile_definitions(p2pgpu_runtime PUBLIC HAVE_ZSTD HAVE_LZ4 HAVE_SODIUM)
target_link_libraries(p2pgpu_runtime PUBLIC ${P2PGPU_ZSTD_TARGET} ${P2PGPU_LZ4_TARGET} ${P2PGPU_SODIUM_TARGET})
if(P2PGPU_MTLS)
  target_compile_definitions(p2pgpu_runtime PUBLIC HAVE_OPENSSL)
  target_link_libraries(p2pgpu_runtime PUBLIC OpenSSL::SSL OpenSSL::Crypto)
endif()
if(WIN32)
  target_link_libraries(p2pgpu_runtime PUBLIC ws2_32)
endif()

# Optional GPU SDK detection (enumeration only; no GPU kernels yet). Each is OFF-safe: if the SDK is
# absent the define is not set and the runtime reports "sdk-not-compiled". Use -DP2PGPU_ENABLE_<X>=OFF to skip.
if(P2PGPU_ENABLE_VULKAN)
  find_package(Vulkan QUIET)
  if(Vulkan_FOUND)
    target_compile_definitions(p2pgpu_runtime PUBLIC P2PGPU_HAVE_VULKAN)
    target_link_libraries(p2pgpu_runtime PUBLIC Vulkan::Vulkan)
  endif()
endif()
if(P2PGPU_ENABLE_CUDA)
  find_package(CUDAToolkit QUIET)
  if(CUDAToolkit_FOUND)
    target_compile_definitions(p2pgpu_runtime PUBLIC P2PGPU_HAVE_CUDA)
    target_link_libraries(p2pgpu_runtime PUBLIC CUDA::cudart)
  endif()
endif()
if(P2PGPU_ENABLE_HIP)
  find_package(hip CONFIG QUIET)
  if(hip_FOUND)
    target_compile_definitions(p2pgpu_runtime PUBLIC P2PGPU_HAVE_HIP __HIP_PLATFORM_AMD__)
    target_link_libraries(p2pgpu_runtime PUBLIC hip::host)
  endif()
endif()
message(STATUS "GPU SDKs: Vulkan=${Vulkan_FOUND} CUDA=${CUDAToolkit_FOUND} HIP=${hip_FOUND} (detection only; CPU is the sole compute backend)")

# ---- Hardening / warnings (project code only) ----------------------------------------
function(p2pgpu_harden target)
  if(MSVC)
    target_compile_options(${target} PRIVATE /W4 /GS)
    if(P2PGPU_WERROR)
      target_compile_options(${target} PRIVATE /WX)
    endif()
    return()
  endif()
  target_compile_options(${target} PRIVATE -Wall -Wextra -Wpedantic)
  if(P2PGPU_WERROR)
    target_compile_options(${target} PRIVATE -Werror)
  endif()
  check_cxx_compiler_flag(-fstack-protector-strong HAS_SSP)
  if(HAS_SSP)
    target_compile_options(${target} PRIVATE -fstack-protector-strong)
  endif()
  if(NOT WIN32 AND CMAKE_BUILD_TYPE MATCHES "Rel")
    target_compile_definitions(${target} PRIVATE _FORTIFY_SOURCE=3)
  endif()
  if(NOT WIN32 AND NOT APPLE)
    target_link_options(${target} PRIVATE -Wl,-z,relro,-z,now)
  endif()
endfunction()

p2pgpu_harden(p2pgpu_runtime)

if(NOT CMAKE_BUILD_TYPE AND NOT CMAKE_CONFIGURATION_TYPES)
  set(CMAKE_BUILD_TYPE Release)
endif()

# ---- Executables --------------------------------------------------------------------
add_executable(test_runtime runtime/tests/test_runtime.cpp)
target_link_libraries(test_runtime PRIVATE p2pgpu_runtime)
p2pgpu_harden(test_runtime)

add_executable(test_integration runtime/tests/test_integration.cpp)
target_link_libraries(test_integration PRIVATE p2pgpu_runtime)
p2pgpu_harden(test_integration)
add_executable(test_backend runtime/tests/test_backend.cpp)
target_link_libraries(test_backend PRIVATE p2pgpu_runtime)
p2pgpu_harden(test_backend)
add_executable(interop_tool runtime/src/interop_tool.cpp)
target_link_libraries(interop_tool PRIVATE p2pgpu_runtime)
p2pgpu_harden(interop_tool)
add_executable(smoke runtime/src/smoke_main.cpp)
target_link_libraries(smoke PRIVATE p2pgpu_runtime)
p2pgpu_harden(smoke)

enable_testing()
add_test(NAME runtime_unit COMMAND test_runtime)
add_test(NAME integration COMMAND test_integration)
add_test(NAME backend_selection COMMAND test_backend)
add_test(NAME smoke_two_stage COMMAND smoke)
find_package(Python3 COMPONENTS Interpreter)
if(Python3_FOUND)
  add_test(NAME interop_python COMMAND ${Python3_EXECUTABLE} ${CMAKE_SOURCE_DIR}/tools/interop_test.py $<TARGET_FILE:interop_tool>)
endif()
