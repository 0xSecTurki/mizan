# mizan

[![Go Reference](https://pkg.go.dev/badge/github.com/0xSecTurki/mizan.svg)](https://pkg.go.dev/github.com/0xSecTurki/mizan)
[![CI](https://github.com/0xSecTurki/mizan/actions/workflows/ci.yml/badge.svg)](https://github.com/0xSecTurki/mizan/actions/workflows/ci.yml)

Package mizan is a lossless compressor for Arabic text, written in Go with no
dependencies.

General-purpose compressors do badly on short Arabic text. Each Arabic letter
takes two bytes in UTF-8, and a short message has too little repetition for
LZ-based compressors, so gzip and Zstandard often return more bytes than they
were given. mizan instead uses a model of Arabic built from a corpus: most
words are coded as prefix, pattern, root and suffix, the rest as common
phrases, subwords or single letters, and the result is entropy coded with
rANS.

Output size as a percentage of the UTF-8 input, compressing each record on
its own ([details](docs/benchmarks.md)):

| Records | mizan | zstd -19, dictionary | brotli -q 11 | gzip -9 |
|---|---:|---:|---:|---:|
| 10,000 messages, 32-128 bytes | 27.8% | 57.5% | 83.2% | 115.9% |
| 5,000 texts, 128-512 bytes | 23.1% | 36.5% | 50.5% | 65.1% |
| 500 articles, 4-32 KB | 19.2% | 24.6% | 26.5% | 30.8% |
| 10 documents, 1-2 MB | 19.0% | 24.0% | 22.4% | 28.1% |

The test data is held-out Arabic Wikipedia, Wikinews and Egyptian Arabic
Wikipedia text. The Zstandard dictionary is 100 KB, trained on the same
corpus as mizan.

There is an in-browser demo at <https://0xsecturki.github.io/mizan/>.

## Install

```
go get github.com/0xSecTurki/mizan
```

Requires Go 1.22 or later.

## Usage

```go
packed := mizan.Compress([]byte("السلام عليكم ورحمة الله وبركاته"))

text, err := mizan.Decompress(packed)
if err != nil {
	// corrupted or truncated input
}
```

`AppendCompress` and `AppendDecompress` append to a caller-provided buffer
and do not allocate when it is large enough. All functions are safe for
concurrent use.

Any input can be compressed. Input that is not valid UTF-8, or that would not
get smaller, is stored with a one-byte header, so the output is never more
than one byte larger than the input. `Decompress` returns
`ErrCorruptedStream` for damaged input; it is fuzz-tested against arbitrary
bytes.

`Inspect` reports how each token of an input was coded and what it cost in
bits.

## Command-line tool

```
go install github.com/0xSecTurki/mizan/cmd/mizan@latest

mizan compress -o text.mzn text.txt
mizan decompress -o text.txt text.mzn
mizan inspect text.txt
mizan bench text.txt
```

## Performance

On an AMD Ryzen AI 7 445, single-threaded, the benchmark data compresses at
5-8 MB/s and decompresses at 43-61 MB/s. That is slower than gzip or
Zstandard. mizan is intended for cases where size matters more than speed,
such as storing or transmitting large numbers of short texts.

## Compatibility

The stream format is described in [docs/format.md](docs/format.md). It
depends on the model embedded in the package, so data compressed with one
version of mizan can only be decompressed by a version with the same model.
The format version is stored in every stream and checked by `Decompress`.
Until v1.0.0 the format may change between minor versions.

## Model

The model (`internal/codec/tables.bin`, 83 KB) was built from Arabic
Wikipedia, Egyptian Arabic Wikipedia, Arabic Wikinews and Arabic Wikibooks.
[docs/training.md](docs/training.md) describes how to rebuild it.

## Development

The repository includes Docker setups for everything, so neither Go nor Node
needs to be installed:

```
docker compose -f docker/compose.yaml run --rm test          # vet, tests, fuzzing, benchmarks
docker compose -f docker/compose.yaml up --build playground  # demo on http://localhost:8090
```

## License

MIT. The model is derived from Wikimedia content, which is available under
CC BY-SA 4.0.
