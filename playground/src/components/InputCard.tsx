import { samples } from '../presets'

interface Props {
  text: string
  sample: number
  onText: (text: string) => void
  onSample: (i: number) => void
}

const encoder = new TextEncoder()

function letters(n: number): string {
  const r = n % 100
  if (r >= 3 && r <= 10) return `${n} أحرف`
  if (r >= 11) return `${n} حرفاً`
  return `${n} حرف`
}

export default function InputCard({ text, sample, onText, onSample }: Props) {
  return (
    <div className="card">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <span className="ml-1 text-sm text-muted">جرّب:</span>
        {samples.map((s, i) => (
          <button
            key={s.name}
            onClick={() => onSample(i)}
            aria-pressed={sample === i}
            className={`rounded-full border px-3 py-1 text-sm transition-colors ${
              sample === i ? 'border-ink bg-ink text-sheet' : 'border-rule hover:border-ink'
            }`}
          >
            {s.name}
          </button>
        ))}
        <button
          onClick={() => onSample(-1)}
          aria-pressed={sample === -1}
          className={`rounded-full border px-3 py-1 text-sm transition-colors ${
            sample === -1 ? 'border-ink bg-ink text-sheet' : 'border-rule hover:border-ink'
          }`}
        >
          نصك أنت
        </button>
      </div>
      <textarea
        id="input"
        value={text}
        onChange={(e) => onText(e.target.value)}
        dir="auto"
        spellCheck={false}
        placeholder="اكتب أو الصق نصاً عربياً هنا"
        aria-label="النص المراد ضغطه"
        className="min-h-48 w-full resize-y rounded-xl border-[1.5px] border-rule bg-white px-4 py-3 font-naskh text-[25px] leading-[1.9] outline-none transition-[border-color,box-shadow] placeholder:text-[#a6abb0] focus:border-lapis focus:shadow-[0_0_0_4px_rgba(44,74,122,0.12)] max-sm:min-h-40 max-sm:text-[21px]"
      />
      <div className="mt-2 flex items-center justify-between text-sm text-muted">
        <span className="tabular-nums">
          {letters([...text].length)}، {encoder.encode(text).length} بايت
        </span>
        <button onClick={() => onText('')} className="hover:text-ink">
          مسح
        </button>
      </div>
    </div>
  )
}
