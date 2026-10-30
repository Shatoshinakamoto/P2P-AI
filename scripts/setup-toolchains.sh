#!/usr/bin/env bash
set -euo pipefail

case "$(uname -s)" in
  Linux)
    if command -v apt-get >/dev/null 2>&1; then
      sudo apt-get update
      sudo apt-get install -y build-essential cmake ninja-build pkg-config libssl-dev libzstd-dev liblz4-dev libsodium-dev golang-go rustup nodejs npm python3 python3-pip
    elif command -v dnf >/dev/null 2>&1; then
      sudo dnf install -y gcc-c++ make cmake ninja-build pkgconf-pkg-config openssl-devel libzstd-devel lz4-devel libsodium-devel golang rustup nodejs npm python3 python3-pip
    else
      echo "Unsupported Linux package manager; install Go, rustup, GCC, CMake, Ninja, and native libraries manually." >&2
      exit 2
    fi
    rustup toolchain install stable --profile minimal
    rustup default stable
    ;;
  Darwin)
    command -v brew >/dev/null 2>&1 || { echo "Install Homebrew first: https://brew.sh" >&2; exit 2; }
    brew install go rustup-init cmake ninja pkg-config openssl zstd lz4 libsodium node python
    rustup-init -y --profile minimal
    "$HOME/.cargo/bin/rustup" toolchain install stable --profile minimal
    "$HOME/.cargo/bin/rustup" default stable
    ;;
  MINGW*|MSYS*|CYGWIN*)
    echo "Use scripts/setup-toolchains.ps1 in PowerShell on Windows." >&2
    exit 2
    ;;
  *)
    echo "Unsupported operating system: $(uname -s)" >&2
    exit 2
    ;;
esac

export PATH="$HOME/.cargo/bin:$PATH"
for tool in go rustc cargo gcc g++ cmake ninja make pkg-config node npm python3; do
  command -v "$tool" >/dev/null || { echo "Missing required tool after setup: $tool" >&2; exit 1; }
done
go version
rustc --version
cargo --version
gcc --version | head -n 1
g++ --version | head -n 1
cmake --version | head -n 1
ninja --version
make --version | head -n 1
pkg-config --modversion openssl libzstd liblz4 libsodium
node --version
npm --version
python3 --version
