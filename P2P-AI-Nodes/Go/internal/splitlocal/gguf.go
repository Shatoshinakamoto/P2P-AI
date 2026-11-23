package splitlocal

// gguf.go -- reads a GGUF model's architecture and transformer layer count, so the person only picks the file.
//
// Purpose: `p2psplit init` needs the layer count to plan the split (head [0, K), tail [K, N)). The stage programs
//   check it against the file again before they load anything, so this is a convenience, not a security check.
// Inputs / trust boundaries: the model file is untrusted input (anyone can publish a GGUF). Only the header and the
//   key/value section are read; tensor data is never touched.
// Security controls: every length is bounded before it is used (CWE-400, CWE-789): at most 1 Mi keys, keys up to
//   64 KiB, string values up to 16 MiB, arrays up to 64 Mi elements, nesting depth 2; reads go through a bufio
//   reader with io.ReadFull, so a short file is an error, not a panic (CWE-125). Version 1 files (32-bit lengths)
//   are refused rather than guessed at.
// Dependencies: Go standard library only.

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	maxKVs        = 1 << 20
	maxKeyBytes   = 64 << 10
	maxStrBytes   = 16 << 20
	maxArrayItems = 64 << 20
)

// GGUF value types (llama.cpp gguf.h).
const (
	tU8 = iota
	tI8
	tU16
	tI16
	tU32
	tI32
	tF32
	tBool
	tString
	tArray
	tU64
	tI64
	tF64
)

// fixedSize is the size in bytes of each fixed-width value type; 0 for strings and arrays.
var fixedSize = map[uint32]int64{tU8: 1, tI8: 1, tU16: 2, tI16: 2, tU32: 4, tI32: 4, tF32: 4, tBool: 1, tU64: 8, tI64: 8, tF64: 8}

// ModelInfo is what init needs from the file.
type ModelInfo struct {
	Arch   string // general.architecture, for example "qwen2" or "qwen3moe"
	Layers int    // <arch>.block_count
}

type ggufReader struct{ r *bufio.Reader }

func (g *ggufReader) u32() (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(g.r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

func (g *ggufReader) u64() (uint64, error) {
	var b [8]byte
	if _, err := io.ReadFull(g.r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b[:]), nil
}

// str reads a length-prefixed string of at most max bytes (SECURITY: bounded allocation, CWE-789).
func (g *ggufReader) str(max uint64) (string, error) {
	n, err := g.u64()
	if err != nil {
		return "", err
	}
	if n > max {
		return "", errors.New("gguf: string too long")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(g.r, b); err != nil {
		return "", err
	}
	return string(b), nil
}

func (g *ggufReader) skip(n int64) error {
	_, err := g.r.Discard(int(n))
	return err
}

// value reads one value of type t. It returns the value as uint64 when t is an unsigned or signed integer that fits,
// and as a string for strings; other values are skipped. depth bounds nested arrays.
func (g *ggufReader) value(t uint32, depth int) (num uint64, isNum bool, s string, err error) {
	switch t {
	case tU8, tI8, tBool:
		var b [1]byte
		_, err = io.ReadFull(g.r, b[:])
		return uint64(b[0]), t != tBool, "", err
	case tU16, tI16:
		var b [2]byte
		_, err = io.ReadFull(g.r, b[:])
		return uint64(binary.LittleEndian.Uint16(b[:])), true, "", err
	case tU32, tI32:
		v, e := g.u32()
		if t == tI32 && int32(v) < 0 {
			return 0, false, "", e
		}
		return uint64(v), true, "", e
	case tU64, tI64:
		v, e := g.u64()
		if t == tI64 && int64(v) < 0 {
			return 0, false, "", e
		}
		return v, true, "", e
	case tF32:
		return 0, false, "", g.skip(4)
	case tF64:
		return 0, false, "", g.skip(8)
	case tString:
		s, err = g.str(maxStrBytes)
		return 0, false, s, err
	case tArray:
		if depth >= 2 {
			return 0, false, "", errors.New("gguf: arrays nested too deep")
		}
		et, e := g.u32()
		if e != nil {
			return 0, false, "", e
		}
		n, e := g.u64()
		if e != nil {
			return 0, false, "", e
		}
		if n > maxArrayItems {
			return 0, false, "", errors.New("gguf: array too long")
		}
		if sz, ok := fixedSize[et]; ok {
			return 0, false, "", g.skip(int64(n) * sz)
		}
		for i := uint64(0); i < n; i++ {
			if _, _, _, e := g.value(et, depth+1); e != nil {
				return 0, false, "", e
			}
		}
		return 0, false, "", nil
	default:
		return 0, false, "", fmt.Errorf("gguf: unknown value type %d", t)
	}
}

// ReadModelInfo reads the architecture and layer count from a GGUF v2 or v3 file.
//
// Errors: not a GGUF file, version 1, a damaged or oversized header, or no <arch>.block_count key.
func ReadModelInfo(path string) (ModelInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return ModelInfo{}, errors.New("cannot open the model file")
	}
	defer f.Close()
	g := &ggufReader{r: bufio.NewReaderSize(f, 1<<20)}
	var magic [4]byte
	if _, err := io.ReadFull(g.r, magic[:]); err != nil || string(magic[:]) != "GGUF" {
		return ModelInfo{}, errors.New("not a GGUF model file")
	}
	ver, err := g.u32()
	if err != nil || ver < 2 || ver > 3 {
		return ModelInfo{}, errors.New("unsupported GGUF version (need 2 or 3)")
	}
	if _, err := g.u64(); err != nil { // tensor count, not needed
		return ModelInfo{}, errors.New("damaged GGUF header")
	}
	kvs, err := g.u64()
	if err != nil || kvs > maxKVs {
		return ModelInfo{}, errors.New("damaged GGUF header")
	}
	blocks := map[string]uint64{}
	info := ModelInfo{}
	for i := uint64(0); i < kvs; i++ {
		key, err := g.str(maxKeyBytes)
		if err != nil {
			return ModelInfo{}, errors.New("damaged GGUF key list")
		}
		t, err := g.u32()
		if err != nil {
			return ModelInfo{}, errors.New("damaged GGUF key list")
		}
		n, isNum, s, err := g.value(t, 0)
		if err != nil {
			return ModelInfo{}, errors.New("damaged GGUF key list")
		}
		switch {
		case key == "general.architecture" && t == tString:
			info.Arch = s
		case isNum && strings.HasSuffix(key, ".block_count"):
			blocks[strings.TrimSuffix(key, ".block_count")] = n
		}
	}
	n, ok := blocks[info.Arch]
	if info.Arch == "" || !ok || n < 2 || n > 4096 {
		return ModelInfo{}, errors.New("the model file names no usable layer count (general.architecture and <arch>.block_count)")
	}
	info.Layers = int(n)
	return info, nil
}
