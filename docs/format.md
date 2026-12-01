# Stream format

This describes format version 2. The format depends on the model embedded in
the package (`internal/codec/tables.bin`): a stream can only be decoded with
the same model it was written with.

## Header

Every stream starts with one byte:

| Bits | Meaning |
|---|---|
| 7 | stream mode (input of 1024 bytes or more) |
| 6 | the input contains diacritics |
| 5 | stored: the input follows as is |
| 4-0 | format version (2) |

A stored stream is the header followed by the input. Empty input, input that
is not valid UTF-8, and input that would not get smaller are stored.

In stream mode the header is followed by the input length as an unsigned
LEB128 varint. The rest of the stream is a rANS stream.

## rANS stream

The coder uses 32-bit states, byte-wise renormalization and 12-bit
probabilities (M = 4096). Micro mode uses one state; stream mode uses two,
and symbol *i* is coded with state *i* mod 2. The stream starts with the
final state of each lane, 4 bytes little-endian each, followed by the
renormalization bytes in the order the decoder reads them.

Symbols are coded with static frequency tables. Which table is used for a
symbol depends on the previous symbols (the context); the full list of
tables is in `internal/codec/model_layout.go`.

### Raw bits

Large alphabets (subword, root, phrase and match ids, digit values, gaps
between diacritics) are split into a bucket symbol, coded with rANS, and
raw extra bits. The raw bits of the whole stream form one bit string, most
significant bit first:

- The first 30 bits per lane are stored in the encoder's initial states.
  The encoder starts each lane at `2^30 | bits`, and the decoder checks that
  each final state has that form and reads the bits back from it.
- The remaining bits are coded after all other symbols as uniform symbols of
  8 bits, plus one symbol for the last 1-7 bits.

Because no context depends on raw bits, the decoder reads all rANS symbols
first and the raw bits afterwards.

## Symbols

The symbols describe a sequence of tokens, then an end symbol, then the
diacritics if header bit 6 is set.

Each token starts with a class symbol: `1 + 2*class + gap`, where `gap` is 1
if the token is preceded by a single space. Symbol 0 ends the token list.

| Class | Payload |
|---|---|
| 0 phrase | bucketed phrase id |
| 1 morph | prefix, pattern, bucketed root, suffix |
| 2 subwords | bucketed piece ids, each with a flag for the last piece |
| 3 letters | letter symbols, ended by 0 |
| 4 Latin | ASCII letter symbols, ended by 0 |
| 5-7 number | digit count; the value as raw bits (ASCII, Arabic-Indic, Persian digits) |
| 8 punctuation | index into the punctuation list |
| 9 escaped rune | bit length of rune+1; the remaining bits as raw bits |
| 10 match | bucketed length and offset, both counted in tokens (stream mode only) |

A morph token is rebuilt as prefix + pattern with the root letters in its
slots + suffix. If the suffix is not empty, a final ة becomes ت and a final ى
becomes ي.

A match copies the text of `length` earlier tokens starting `offset` tokens
back. The gap of the first copied token is replaced by the match's own gap.

## Diacritics

Diacritics (U+0610-U+061A, U+064B-U+065F, U+0670 and most of U+06D6-U+06ED)
are removed before tokenization. Each maximal run of marks is a cluster,
stored as the number of base-text bytes since the previous cluster (minus
one) and either an index into a list of common clusters or the marks one by
one. The decoder reinserts the clusters into the base text.
