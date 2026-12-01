import { useState } from 'react'
import type { Mizan } from '../lib/mizan'

function toHex(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join(' ')
}

function toBase64(b: Uint8Array): string {
  return btoa(String.fromCharCode(...b))
}

function parse(s: string): Uint8Array | null {
  const t = s.trim()
  if (!t) return null
  const hex = t.replace(/0x/gi, '').replace(/[\s,]/g, '')
  if (/^([0-9a-f]{2})+$/i.test(hex)) return Uint8Array.from(hex.match(/../g)!, (h) => parseInt(h, 16))
  try {
    return Uint8Array.from(atob(t.replace(/\s/g, '')), (c) => c.charCodeAt(0))
  } catch {
    return null
  }
}

const summary = 'cursor-pointer select-none py-1 font-semibold marker:text-muted'

export default function Bytes({ data, mizan }: { data: Uint8Array; mizan: Mizan }) {
  const [base64, setBase64] = useState(false)
  const [copied, setCopied] = useState(false)
  const [packed, setPacked] = useState('')
  const [result, setResult] = useState<{ text: string } | { error: string } | null>(null)
  const shown = base64 ? toBase64(data) : toHex(data)

  const copy = () => {
    void navigator.clipboard.writeText(shown).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    })
  }

  const decode = () => {
    const bytes = parse(packed)
    if (!bytes) return setResult({ error: 'أدخل البايتات بصيغة ست عشرية (مثل 02 0a ff) أو Base64.' })
    const r = mizan.decompress(bytes)
    if (!r.ok) return setResult({ error: 'هذه البايتات ليست مخرجات ميزان صالحة، أو أنها ناقصة.' })
    setResult({ text: new TextDecoder().decode(r.data) })
  }

  return (
    <div className="card flex flex-col gap-3">
      <details>
        <summary className={summary}>البايتات المضغوطة ({data.length})</summary>
        <div className="mt-3 flex flex-wrap items-center gap-2 text-sm">
          <button
            onClick={() => setBase64(false)}
            aria-pressed={!base64}
            className={`rounded-full border px-3 py-0.5 ${!base64 ? 'border-ink bg-ink text-sheet' : 'border-rule'}`}
          >
            ست عشري
          </button>
          <button
            onClick={() => setBase64(true)}
            aria-pressed={base64}
            className={`rounded-full border px-3 py-0.5 ${base64 ? 'border-ink bg-ink text-sheet' : 'border-rule'}`}
          >
            Base64
          </button>
          <button onClick={copy} className="mr-auto text-lapis hover:underline">
            {copied ? 'نُسخت' : 'نسخ'}
          </button>
        </div>
        {base64 ? (
          <p dir="ltr" className="mt-3 rounded-xl bg-white p-4 font-hex text-[13px] leading-7 break-all">
            {shown}
          </p>
        ) : (
          <p dir="ltr" className="hex mt-3 flex flex-wrap gap-x-[1ch] rounded-xl bg-white p-4 font-hex text-[13px] leading-7">
            {Array.from(data, (x, i) => (
              <span key={i} style={{ animationDelay: `${Math.min(i, 120) * 12}ms` }}>
                {x.toString(16).padStart(2, '0')}
              </span>
            ))}
          </p>
        )}      </details>

      <details className="border-t border-rule pt-3">
        <summary className={summary}>فك ضغط بايتات</summary>
        <textarea
          value={packed}
          onChange={(e) => setPacked(e.target.value)}
          dir="ltr"
          rows={3}
          spellCheck={false}
          placeholder="02 0a 02 b3 36 92 09 2a 30 00"
          aria-label="البايتات المضغوطة"
          className="mt-3 w-full rounded-xl border-[1.5px] border-rule bg-white p-3 font-hex text-[13px] outline-none focus:border-lapis"
        />
        <button onClick={decode} className="mt-2 rounded-full bg-ink px-4 py-1.5 text-sm text-sheet hover:bg-lapis">
          فك الضغط
        </button>
        {result &&
          ('error' in result ? (
            <p className="mt-3 text-sm text-rubric">{result.error}</p>
          ) : (
            <p dir="auto" className="mt-3 rounded-xl bg-white p-4 font-naskh text-xl leading-loose whitespace-pre-wrap">
              {result.text}
            </p>
          ))}
      </details>
    </div>
  )
}
