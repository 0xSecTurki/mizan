# Rebuilding the model

The model in `internal/codec/tables.bin` is built from Wikimedia dumps by
the trainer in `internal/codec/train_*_test.go`, which `go test` runs when a
command follows `-args` (see `TestMain`). All steps run in Docker; the
corpus is kept in the `mizan-corpus` volume.

```sh
docker compose -f docker/compose.yaml run --rm corpus    # download the dumps, about 500 MB
docker compose -f docker/compose.yaml run --rm extract   # dumps -> plain-text records
docker compose -f docker/compose.yaml run --rm train     # build tables.bin and print an evaluation
docker compose -f docker/compose.yaml run --rm bench     # regenerate docs/benchmarks.md
docker compose -f docker/compose.yaml run --rm pgo       # refresh the PGO profiles in cmd/*/default.pgo
```

## Data

| Dump | Content | Used for training |
|---|---|---|
| arwiki (first part) | Arabic Wikipedia | 150 MB |
| arwikinews | Arabic Wikinews | 18 MB |
| arwikibooks | Arabic Wikibooks | 8 MB |
| arzwiki | Egyptian Arabic Wikipedia | 60 MB |

`extract` removes wiki markup, drops pages shorter than 1200 bytes after
cleaning (most bot-generated stubs), and caps repeated lines. Pages whose
title hash is divisible by 20 go to a test split, which training never reads
and the benchmark uses.

## Steps

1. Count words, word pairs, punctuation and diacritic clusters.
2. Learn 2048 subwords with byte-pair merges over word types.
3. Choose 16 prefixes, 32 suffixes, 128 patterns and up to 8192 roots by
   hard EM over the words that are not already single subwords. Pattern
   letters other than root slots are restricted to the letters سألتمونيها,
   hamza forms, ة and ى.
4. Choose 1024 word pairs by the bits they save over coding both words.
5. Run the encoder over a sample, re-rank every vocabulary by use, replace
   rarely used subwords with frequent whole words, and fit the frequency
   tables. This is repeated three times because each step changes the
   encoder's choices.

`eval` reports bits per character on the test split for short chunks and
whole documents.
