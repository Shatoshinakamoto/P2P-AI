# gpu_option_configure.cmake -- run with: cmake -DSRC=<src> -DWORK=<scratch> -DGENERATOR=<gen> -P this
# Purpose: verify P2PGPU_LLAMA_CUDA / P2PGPU_LLAMA_HIP configure behaviour without a GPU build.
# Cases: (1) GPU option without WITH_LLAMA must fail; (2) each GPU option with WITH_LLAMA must either fail with
#   the explicit SDK message (SDK absent: the expected case on hosts without CUDA/ROCm) or, if the SDK IS present,
#   report SKIPPED (a real vendor build is not attempted here and must not be counted as passed).
# Security: fail-closed configuration (CWE-755) -- never a silent CPU downgrade. Scratch dir only; nothing fetched.
cmake_minimum_required(VERSION 3.20)

function(try_configure name out_rc out_text)
  set(dir "${WORK}/${name}")
  file(REMOVE_RECURSE "${dir}")
  file(MAKE_DIRECTORY "${dir}")
  execute_process(COMMAND ${CMAKE_COMMAND} -S "${SRC}" -B "${dir}" -G "${GENERATOR}" ${ARGN}
    RESULT_VARIABLE rc OUTPUT_VARIABLE o ERROR_VARIABLE e TIMEOUT 300)
  set(${out_rc} ${rc} PARENT_SCOPE)
  set(${out_text} "${o}\n${e}" PARENT_SCOPE)
endfunction()

set(failures 0)
set(skipped 0)

foreach(gpu CUDA HIP)
  # (1) requires WITH_LLAMA
  try_configure(nollama_${gpu} rc txt -DP2PGPU_LLAMA_${gpu}=ON)
  if(rc EQUAL 0 OR NOT txt MATCHES "requires -DP2PGPU_WITH_LLAMA=ON")
    message(SEND_ERROR "${gpu}: expected 'requires -DP2PGPU_WITH_LLAMA=ON' failure, rc=${rc}")
    math(EXPR failures "${failures}+1")
  endif()

  # (2) SDK present or explicit absence error
  try_configure(sdk_${gpu} rc txt -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_${gpu}=ON)
  if(NOT rc EQUAL 0)
    if(txt MATCHES "P2PGPU_LLAMA_${gpu}=ON but" AND txt MATCHES "not falling back")
      message(STATUS "${gpu}: SDK absent -> explicit configure failure (expected)")
    else()
      message(SEND_ERROR "${gpu}: configure failed without the explicit SDK message:\n${txt}")
      math(EXPR failures "${failures}+1")
    endif()
  else()
    message(STATUS "${gpu}: SDK present; vendor build not attempted by this test")
    math(EXPR skipped "${skipped}+1")
  endif()
endforeach()

# CUDA and HIP together are always rejected.
try_configure(both rc txt -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_CUDA=ON -DP2PGPU_LLAMA_HIP=ON)
if(rc EQUAL 0 OR NOT txt MATCHES "mutually exclusive")
  message(SEND_ERROR "CUDA+HIP: expected 'mutually exclusive' failure")
  math(EXPR failures "${failures}+1")
endif()

if(failures)
  message(FATAL_ERROR "${failures} configure expectation(s) failed")
endif()
if(skipped)
  message(STATUS "SKIPPED: ${skipped} SDK-present case(s) not exercised (no vendor build here)")
endif()
message(STATUS "gpu_option_configure: expectations met")
