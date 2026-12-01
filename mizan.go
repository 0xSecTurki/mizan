// Package mizan implements lossless compression for Arabic text.
//
// Words are coded by their morphology where possible (prefix, pattern, root
// and suffix), otherwise as phrases, subwords or single letters, using a
// static model embedded in the package. The resulting symbols are entropy
// coded with rANS. Inputs of 1 KiB or more also use back-references to
// earlier tokens.
//
// Any input round-trips exactly, including input that is not valid UTF-8.
// Input that would not shrink is stored as is behind a one-byte header, so
// the output is at most len(src)+1 bytes.
//
// All functions are safe for concurrent use.
package mizan

import "github.com/0xSecTurki/mizan/internal/codec"

var (
	// ErrCorruptedStream is returned when a compressed stream is truncated,
	// malformed or fails an integrity check.
	ErrCorruptedStream = codec.ErrCorrupted

	// ErrUnsupportedVersion is returned for streams written by a different
	// format version.
	ErrUnsupportedVersion = codec.ErrUnsupportedVersion
)

// Compress returns the compressed form of src.
func Compress(src []byte) []byte {
	return codec.AppendCompress(make([]byte, 0, len(src)/2+16), src)
}

// AppendCompress appends the compressed form of src to dst and returns the
// extended slice. With sufficient capacity in dst it does not allocate.
func AppendCompress(dst, src []byte) []byte {
	return codec.AppendCompress(dst, src)
}

// Decompress returns the original bytes of a stream produced by Compress.
func Decompress(src []byte) ([]byte, error) {
	return codec.AppendDecompress(nil, src)
}

// AppendDecompress appends the original bytes of src to dst and returns the
// extended slice. On error dst is returned unchanged. With sufficient
// capacity in dst it does not allocate.
func AppendDecompress(dst, src []byte) ([]byte, error) {
	return codec.AppendDecompress(dst, src)
}

// TablesSize returns the size in bytes of the embedded static model.
func TablesSize() int { return codec.TablesSize() }

// Ready reports whether the embedded model loaded successfully. When it did
// not, Compress stores its input verbatim.
func Ready() error { return codec.Ready() }

// Report describes how an input is coded token by token.
type Report = codec.Report

// TokenReport describes the coding of one token.
type TokenReport = codec.TokenReport

// Inspect compresses src and reports, for every token, its tier, its
// morphological or subword decomposition and its cost in bits. It is a
// diagnostic path, separate from Compress, intended for tooling.
func Inspect(src []byte) (Report, error) { return codec.Inspect(src) }
