export interface Token {
  start: number
  end: number
  text: string
  kind: string
  tier: number
  bits: number
  detail: string
  prefix: string
  pattern: string
  root: string
  suffix: string
  pieces: string[]
  rootAt: number[]
}

export interface Report {
  mode: string
  bypass: boolean
  diacritics: boolean
  inputBytes: number
  outputBytes: number
  chars: number
  diacriticBits: number
  diacriticMarks: number
  tokens: Token[]
}

export interface Mizan {
  compress(src: Uint8Array): Uint8Array
  decompress(src: Uint8Array): { ok: true; data: Uint8Array } | { ok: false; error: string }
  inspect(src: Uint8Array): Report | { error: string }
  info(): { tablesBytes: number; ready: boolean }
}

declare global {
  interface Window {
    mizan?: Mizan
    onMizanReady?: () => void
    Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> }
  }
}

let loading: Promise<Mizan> | undefined

export function loadMizan(): Promise<Mizan> {
  loading ??= new Promise<Mizan>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = 'wasm_exec.js'
    script.onerror = () => reject(new Error('could not load wasm_exec.js'))
    script.onload = async () => {
      try {
        const go = new window.Go()
        window.onMizanReady = () => resolve(window.mizan!)
        const { instance } = await WebAssembly.instantiateStreaming(fetch('mizan.wasm'), go.importObject)
        void go.run(instance)
      } catch (err) {
        reject(err)
      }
    }
    document.head.appendChild(script)
  })
  return loading
}

export function time(fn: () => void): number {
  const start = performance.now()
  let n = 0
  let now = start
  do {
    fn()
    n++
    now = performance.now()
  } while (now - start < 5 && n < 1000)
  return (now - start) / n
}
