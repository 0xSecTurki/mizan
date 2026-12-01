//go:build js && wasm

// Command wasm exposes mizan to JavaScript as a global object:
//
//	mizan.compress(Uint8Array) -> Uint8Array
//	mizan.decompress(Uint8Array) -> {ok: true, data: Uint8Array} | {ok: false, error: string}
//	mizan.inspect(Uint8Array) -> report object (see mizan.Report)
//	mizan.info() -> {tablesBytes: number, ready: boolean}
//
// It calls globalThis.onMizanReady, if defined, once the object is ready.
package main

import (
	"syscall/js"

	"github.com/0xSecTurki/mizan"
)

func bytesFrom(v js.Value) []byte {
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

func bytesTo(b []byte) js.Value {
	u := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u, b)
	return u
}

func compress(_ js.Value, args []js.Value) any {
	return bytesTo(mizan.Compress(bytesFrom(args[0])))
}

func decompress(_ js.Value, args []js.Value) any {
	out, err := mizan.Decompress(bytesFrom(args[0]))
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "data": bytesTo(out)}
}

func strings(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

func ints(list []int) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

func inspect(_ js.Value, args []js.Value) any {
	r, err := mizan.Inspect(bytesFrom(args[0]))
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	tokens := make([]any, len(r.Tokens))
	for i, t := range r.Tokens {
		tokens[i] = map[string]any{
			"start": t.Start, "end": t.End, "text": t.Text, "kind": t.Kind,
			"tier": t.Tier, "bits": t.Bits, "detail": t.Detail,
			"prefix": t.Prefix, "pattern": t.Pattern, "root": t.Root, "suffix": t.Suffix,
			"rootAt": ints(t.RootAt), "pieces": strings(t.Pieces),
		}
	}
	return map[string]any{
		"mode": r.Mode, "bypass": r.Bypass, "diacritics": r.Diacritics,
		"inputBytes": r.InputBytes, "outputBytes": r.OutputBytes, "chars": r.Chars,
		"diacriticBits": r.DiacriticBits, "diacriticMarks": r.DiacriticMarks,
		"tokens": tokens,
	}
}

func info(_ js.Value, _ []js.Value) any {
	return map[string]any{"tablesBytes": mizan.TablesSize(), "ready": mizan.Ready() == nil}
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("compress", js.FuncOf(compress))
	api.Set("decompress", js.FuncOf(decompress))
	api.Set("inspect", js.FuncOf(inspect))
	api.Set("info", js.FuncOf(info))
	js.Global().Set("mizan", api)
	if cb := js.Global().Get("onMizanReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}
	select {}
}
