import { Fragment, useEffect, useState, type CSSProperties, type ReactNode } from 'react'
import type { Report, Token } from '../lib/mizan'

const decoder = new TextDecoder()

const tiers: Record<string, { color: string; name: string }> = {
  morph: { color: 'var(--color-rubric)', name: 'جذر ووزن' },
  bpe: { color: 'var(--color-verd)', name: 'مقطع معروف' },
  bigram: { color: 'var(--color-violet)', name: 'عبارة من كلمتين' },
  match: { color: 'var(--color-lapis)', name: 'تكرار لما سبق' },
}
const other = { color: 'var(--color-graph)', name: 'أرقام وحروف ورموز' }

const kinds: Record<string, string> = {
  letters: 'حروف مفردة',
  latin: 'حروف لاتينية',
  number: 'رقم',
  punct: 'علامة ترقيم',
  raw: 'رمز نادر',
}

function isMark(c: number): boolean {
  return (
    (c >= 0x610 && c <= 0x61a) ||
    (c >= 0x64b && c <= 0x65f) ||
    c === 0x670 ||
    (c >= 0x6d6 && c <= 0x6ed && c !== 0x6dd && c !== 0x6de && c !== 0x6e9)
  )
}

function rooted(text: string, at: number[]): ReactNode {
  if (!at.length) return text
  const out: ReactNode[] = []
  let letter = -1
  let run = ''
  let red = false
  const flush = () => {
    if (run) out.push(red ? <span key={out.length} className="root">{run}</span> : run)
    run = ''
  }
  for (const ch of text) {
    if (!isMark(ch.codePointAt(0)!)) {
      letter++
      const r = at.includes(letter)
      if (r !== red) {
        flush()
        red = r
      }
    }
    run += ch
  }
  flush()
  return out
}

function gap(src: Uint8Array, from: number, to: number): ReactNode {
  if (to <= from) return null
  const lines = decoder.decode(src.subarray(from, to)).split('\n')
  return lines.map((l, i) => (
    <Fragment key={i}>
      {i > 0 && <br />}
      {l}
    </Fragment>
  ))
}

function Detail({ t }: { t: Token }) {
  const bits = `${t.bits.toFixed(1)} بت`
  if (t.kind === 'morph') {
    return (
      <>
        <span className="font-naskh text-2xl">{t.text}</span>
        <span className="inline-flex flex-wrap items-baseline gap-x-2 font-naskh text-xl">
          {t.prefix && <span>{t.prefix}</span>}
          {t.prefix && <span>+</span>}
          <span>{t.pattern}</span>
          {t.suffix && <span>+</span>}
          {t.suffix && <span>{t.suffix}</span>}
          <span className="mx-1 font-ui text-sm text-muted">والجذر</span>
          <span className="text-rubric">{t.root}</span>
        </span>
        <span className="text-muted">{bits}</span>
      </>
    )
  }
  let what = tiers[t.kind]?.name ?? kinds[t.kind] ?? t.kind
  if (t.kind === 'bpe' && t.pieces.length > 1) what = `مقاطع معروفة: ${t.pieces.join(' + ')}`
  if (t.kind === 'match') what = 'تكرار لكلمات سبقت في النص'
  return (
    <>
      <span className="font-naskh text-2xl" dir="auto">
        {t.text}
      </span>
      <span>{what}</span>
      <span className="text-muted">{bits}</span>
    </>
  )
}

interface Props {
  report: Report
  input: Uint8Array
  epoch: number
}

export default function WordMap({ report, input, epoch }: Props) {
  const [picked, setPicked] = useState(-1)
  const [settled, setSettled] = useState(-1)
  const cascade = settled !== epoch
  useEffect(() => {
    setPicked(-1)
    const id = setTimeout(() => setSettled(epoch), 3500)
    return () => clearTimeout(id)
  }, [epoch])
  const chosen = report.tokens[picked]
  const used = new Set(report.tokens.map((t) => (tiers[t.kind] ? t.kind : 'other')))

  let prev = 0
  const words = report.tokens.map((t, i) => {
    const before = gap(input, prev, t.start)
    prev = t.end
    if (!t.text.trim()) {
      return (
        <Fragment key={`${i}-${t.start}`}>
          {before}
          {gap(input, t.start, t.end)}
        </Fragment>
      )
    }
    const tier = tiers[t.kind] ?? other
    return (
      <Fragment key={`${i}-${t.start}`}>
        {before}
        <span
          role="button"
          tabIndex={0}
          aria-pressed={picked === i}
          onClick={() => setPicked(picked === i ? -1 : i)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault()
              setPicked(picked === i ? -1 : i)
            }
          }}
          className="word"
          style={{ '--tier': tier.color, animationDelay: cascade ? `${Math.min(i, 60) * 45}ms` : '0ms' } as CSSProperties}
        >
          {rooted(t.text, t.rootAt ?? [])}
        </span>
      </Fragment>
    )
  })

  return (
    <div className="card">
      <ul className="mb-4 flex flex-wrap gap-x-5 gap-y-1 text-sm text-muted">
        {[...Object.entries(tiers), ['other', other] as const]
          .filter(([k]) => used.has(k))
          .map(([k, v]) => (
            <li key={k} className="flex items-center gap-2">
              <i className="inline-block h-[3px] w-5 rounded-full" style={{ background: v.color }} />
              {v.name}
            </li>
          ))}
      </ul>

      <p key={epoch} className="font-naskh text-[26px] leading-[2.4] max-sm:text-[22px]" dir="auto">
        {words}
        {gap(input, prev, input.length)}
      </p>

      <div
        className={`mt-4 flex min-h-14 flex-wrap items-center gap-x-5 gap-y-1 rounded-xl px-4 py-2 text-sm transition-colors ${
          chosen ? 'bg-white' : 'bg-transparent text-muted'
        }`}
        aria-live="polite"
      >
        {chosen ? <Detail t={chosen} /> : 'المس أي كلمة لترى كيف خُزّنت وكم بتاً كلّفت.'}
      </div>

      {used.has('morph') && (
        <p className="mt-3 text-sm leading-relaxed text-muted">
          الأوزان مكتوبة بالميزان الصرفي: الفاء والعين واللام مكان حروف الجذر الأول والثاني والثالث، فكلمة «عزيز» على وزن
          «فعيل» من الجذر «ع ز ز». يتعلّم ميزان أوزانه من النصوص، فقد يختلف تقسيم بعض الكلمات عمّا في كتب الصرف.
        </p>
      )}
      {report.diacritics && (
        <p className="mt-2 text-sm text-muted">
          الحركات ({report.diacriticMarks}) تُخزَّن منفصلة عن الحروف وكلّفت {report.diacriticBits.toFixed(0)} بتاً.
        </p>
      )}
    </div>
  )
}
