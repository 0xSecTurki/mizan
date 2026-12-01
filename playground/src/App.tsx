import { useDeferredValue, useEffect, useMemo, useRef, useState } from 'react'
import InputCard from './components/InputCard'
import ResultCard from './components/ResultCard'
import WordMap from './components/WordMap'
import Bytes from './components/Bytes'
import { loadMizan, time, type Mizan } from './lib/mizan'
import { compressedSizes, loadCodecs, type Codecs } from './lib/competitors'
import { samples } from './presets'

const repo = 'https://github.com/0xSecTurki/mizan'
const encoder = new TextEncoder()

function analyze(mizan: Mizan, codecs: Codecs | null, text: string) {
  const input = encoder.encode(text)
  const packed = mizan.compress(input)
  const back = mizan.decompress(packed)
  const report = mizan.inspect(input)
  if ('error' in report) return null
  return {
    input,
    packed,
    report,
    roundTrip: back.ok && back.data.length === input.length && back.data.every((b, i) => b === input[i]),
    sizes: [['UTF-8', input.length], ['ميزان', packed.length], ...(codecs ? compressedSizes(input, codecs) : [])] as [
      string,
      number,
    ][],
    compressTime: time(() => mizan.compress(input)),
    decompressTime: time(() => mizan.decompress(packed)),
  }
}

function Step({ n, title, hint }: { n: number; title: string; hint?: string }) {
  return (
    <h2 className="step">
      <i>{n}</i>
      {title}
      {hint && <span>{hint}</span>}
    </h2>
  )
}

export default function App() {
  const [mizan, setMizan] = useState<Mizan | null>(null)
  const [codecs, setCodecs] = useState<Codecs | null>(null)
  const [failed, setFailed] = useState(false)
  const [text, setText] = useState('')
  const [source, setSource] = useState('')
  const [sample, setSample] = useState(0)
  const [epoch, setEpoch] = useState(0)
  const typing = useRef(0)
  const settled = useDeferredValue(source)

  const type = (i: number) => {
    clearInterval(typing.current)
    setSample(i)
    const chars = [...samples[i].text]
    let n = 0
    typing.current = window.setInterval(() => {
      n = Math.min(chars.length, n + 3)
      setText(chars.slice(0, n).join(''))
      if (n === chars.length) {
        clearInterval(typing.current)
        setSource(samples[i].text)
        setEpoch((e) => e + 1)
      }
    }, 16)
  }

  useEffect(() => {
    loadMizan().then(setMizan, () => setFailed(true))
    loadCodecs().then(setCodecs)
    type(0)
    return () => clearInterval(typing.current)
  }, [])

  const edit = (t: string) => {
    clearInterval(typing.current)
    setText(t)
    setSource(t)
    setSample(-1)
  }

  const pick = (i: number) => {
    if (i >= 0) return type(i)
    edit('')
    document.getElementById('input')?.focus()
  }

  const result = useMemo(
    () => (mizan && settled ? analyze(mizan, codecs, settled) : null),
    [mizan, codecs, settled],
  )

  return (
    <div className="mx-auto max-w-[1120px] px-[clamp(16px,4vw,40px)] pt-7 pb-16">
      <header className="mb-7 flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-wrap items-end gap-x-5 gap-y-2">
          <h1 className="title font-naskh text-[clamp(54px,8vw,84px)] leading-[0.9] font-bold">ميزان</h1>
          <p className="rise max-w-[34ch] pb-2 text-muted" style={{ animationDelay: '0.7s' }}>
            ضغط النصوص العربية
          </p>
        </div>
        <nav className="flex gap-5 pb-2 font-medium text-muted">
          <a className="hover:text-ink" href={repo}>
            GitHub
          </a>
          <a className="hover:text-ink" href={`${repo}#readme`}>
            التوثيق
          </a>
        </nav>
      </header>

      <div className="grid items-start gap-[18px] md:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
        <section>
          <Step n={1} title="النص" hint="اكتب أو الصق أي نص عربي" />
          <InputCard text={text} sample={sample} onText={edit} onSample={pick} />
        </section>

        <section className="md:sticky md:top-4">
          <Step n={2} title="النتيجة" />
          {failed ? (
            <div className="card text-rubric">تعذّر تحميل ملف WebAssembly. أعد تحميل الصفحة.</div>
          ) : result ? (
            <ResultCard
              sizes={result.sizes}
              inputBytes={result.input.length}
              chars={result.report.chars}
              mode={result.report.mode}
              roundTrip={result.roundTrip}
              compressTime={result.compressTime}
              decompressTime={result.decompressTime}
              epoch={epoch}
            />
          ) : (
            <div className="card text-muted">{mizan && !text ? 'اكتب نصاً لترى حجمه بعد الضغط.' : 'جارٍ التحميل…'}</div>
          )}
        </section>
      </div>

      {mizan && result && !result.report.bypass && (
        <section className="mt-7">
          <Step n={3} title="كيف خُزّنت كل كلمة" hint="المس أي كلمة" />
          <WordMap report={result.report} input={result.input} epoch={epoch} />
        </section>
      )}

      {mizan && result && (
        <section className="mt-7">
          <Step n={result.report.bypass ? 3 : 4} title="البايتات" />
          <Bytes data={result.packed} mizan={mizan} />
        </section>
      )}
    </div>
  )
}
