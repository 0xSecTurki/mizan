import { useEffect, useState } from 'react'
import { useTween } from '../lib/tween'

interface Props {
  sizes: [string, number][]
  inputBytes: number
  chars: number
  mode: string
  roundTrip: boolean
  compressTime: number
  decompressTime: number
  epoch: number
}

const modes: Record<string, string> = { micro: 'مجهري', stream: 'تدفّقي', bypass: 'مخزّن كما هو' }

function duration(ms: number): string {
  return ms < 1 ? `${Math.round(ms * 1000)} ميكروثانية` : `${ms.toFixed(1)} ملّي ثانية`
}

function Balance({ ratio }: { ratio: number }) {
  const angle = 16 * Math.max(0, 1 - ratio)
  return (
    <svg viewBox="0 0 96 72" className="h-[72px] w-24 shrink-0 max-sm:h-[54px] max-sm:w-[72px]" aria-hidden>
      <rect x="46" y="20" width="4" height="44" fill="#1E2124" />
      <rect x="32" y="62" width="32" height="5" rx="2.5" fill="#1E2124" />
      <g className="beam" style={{ transform: `rotate(${angle}deg)` }}>
        <rect x="8" y="17" width="80" height="4" rx="2" fill="#1E2124" />
        <path d="M8 21 l-7 17 h14z" fill="none" stroke="#1E2124" strokeWidth="1.3" />
        <rect x="0" y="37" width="16" height="4" rx="2" fill="#A8231B" />
        <path d="M88 21 l-7 17 h14z" fill="none" stroke="#1E2124" strokeWidth="1.3" />
        <rect x="80" y="37" width="16" height="4" rx="2" fill="#8B9096" />
      </g>
      <circle cx="48" cy="19" r="4" fill="#A8231B" />
    </svg>
  )
}

export default function ResultCard({ sizes, inputBytes, chars, mode, roundTrip, compressTime, decompressTime, epoch }: Props) {
  const mizan = sizes.find(([n]) => n === 'ميزان')![1]
  const shownIn = useTween(inputBytes)
  const shownOut = useTween(mizan)
  const saved = useTween(inputBytes ? 100 * (1 - mizan / inputBytes) : 0)
  const bpc = useTween(chars ? (8 * mizan) / chars : 0)
  const rows = [...sizes].sort((a, b) => a[1] - b[1])
  const widest = Math.max(...rows.map(([, n]) => n), 1)
  const [grown, setGrown] = useState(false)
  useEffect(() => {
    const id = setTimeout(() => setGrown(true), 30)
    return () => clearTimeout(id)
  }, [])

  return (
    <div className="card">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <div className="text-muted">
          UTF-8
          <b className="block text-[44px] leading-none font-semibold text-ink tabular-nums max-sm:text-[34px]">
            {Math.round(shownIn)}
            <small className="mr-1 text-base font-medium text-muted">بايت</small>
          </b>
        </div>
        <div className="text-muted">
          ميزان
          <b className="block text-[44px] leading-none font-semibold text-rubric tabular-nums max-sm:text-[34px]">
            {Math.round(shownOut)}
            <small className="mr-1 text-base font-medium text-muted">بايت</small>
          </b>
        </div>
        <div className="mr-auto">
          <Balance ratio={grown && inputBytes ? mizan / inputBytes : 1} />
        </div>
      </div>

      <dl className="my-4 flex flex-wrap gap-x-6 gap-y-2 border-y border-rule py-3 text-sm text-muted">
        <div>
          <dt>أصغر بـ</dt>
          <dd className="text-xl font-semibold text-ink tabular-nums">{saved.toFixed(1)}٪</dd>
        </div>
        <div>
          <dt>بت لكل حرف</dt>
          <dd className="text-xl font-semibold text-ink tabular-nums">{bpc.toFixed(2)}</dd>
        </div>
        <div>
          <dt>الوضع</dt>
          <dd className="text-xl font-semibold text-ink">{modes[mode] ?? mode}</dd>
        </div>
      </dl>

      <ol className="flex flex-col gap-2">
        {rows.map(([name, bytes], i) => (
          <li key={name} className="grid grid-cols-[104px_1fr_44px] items-center gap-3 text-sm max-sm:grid-cols-[86px_1fr_40px]">
            <span className={name === 'ميزان' ? 'font-semibold text-rubric' : 'text-muted'} dir="auto">
              {name}
            </span>
            <span className="h-2.5 overflow-hidden rounded-full">
              <span
                className={`bar block h-full rounded-full ${name === 'ميزان' ? 'bg-rubric' : 'bg-[#c5cac6]'}`}
                style={{ inlineSize: grown ? `${(100 * bytes) / widest}%` : '0%', transitionDelay: `${i * 70}ms` }}
              />
            </span>
            <span className={`text-start tabular-nums ${name === 'ميزان' ? 'font-semibold text-rubric' : ''}`}>{bytes}</span>
          </li>
        ))}
      </ol>

      <div className={`mt-4 flex items-center gap-2 text-sm font-medium ${roundTrip ? 'text-verd' : 'text-rubric'}`}>
        {roundTrip ? (
          <>
            <svg key={epoch} className="check" width="18" height="18" viewBox="0 0 18 18" aria-hidden>
              <path d="M3 9.5l4 4 8-9" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
            فُكّ الضغط فطابق الأصل بايتاً ببايت
          </>
        ) : (
          'لم يطابق الناتج الأصل. أبلغ عن هذا النص لإصلاحه.'
        )}
      </div>
      <p className="mt-1 text-xs text-muted">
        الضغط {duration(compressTime)}، فك الضغط {duration(decompressTime)}
      </p>
    </div>
  )
}
