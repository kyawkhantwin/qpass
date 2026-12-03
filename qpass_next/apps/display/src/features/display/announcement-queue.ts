const MAX_PENDING = 16
const MAX_SPEECH_MS = 12_000

export function createAnnouncementQueue(options: { isMuted: () => boolean; chime: () => void }) {
  const pending: string[] = []
  let running = false
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function next() {
    if (running || options.isMuted()) return
    const message = pending.shift()
    if (!message) return
    options.chime()
    if (!("speechSynthesis" in window)) {
      next()
      return
    }

    running = true
    const current = generation
    const utterance = new SpeechSynthesisUtterance(message)
    utterance.lang = "en"
    function complete() {
      if (current !== generation || !running) return
      generation += 1
      clearTimeout(timer)
      running = false
      next()
    }
    utterance.onend = complete
    utterance.onerror = complete
    timer = setTimeout(() => {
      if (current !== generation) return
      utterance.onend = null
      utterance.onerror = null
      window.speechSynthesis.cancel()
      complete()
    }, MAX_SPEECH_MS)
    window.speechSynthesis.speak(utterance)
  }

  return {
    enqueue(message: string) {
      if (options.isMuted()) return
      if (pending.length >= MAX_PENDING) pending.shift()
      pending.push(message)
      next()
    },
    clear() {
      generation += 1
      clearTimeout(timer)
      pending.length = 0
      running = false
      if ("speechSynthesis" in window) window.speechSynthesis.cancel()
    },
  }
}

export function createChime() {
  let context: AudioContext | undefined
  return {
    async unlock() {
      if (!("AudioContext" in window)) return
      context ??= new AudioContext()
      await context.resume()
    },
    play() {
      if (!context || context.state !== "running") return
      const tone = context.createOscillator()
      const volume = context.createGain()
      const start = context.currentTime
      tone.frequency.setValueAtTime(660, start)
      tone.frequency.setValueAtTime(880, start + 0.13)
      volume.gain.setValueAtTime(0.055, start)
      volume.gain.exponentialRampToValueAtTime(0.001, start + 0.3)
      tone.connect(volume)
      volume.connect(context.destination)
      tone.start(start)
      tone.stop(start + 0.3)
      tone.onended = () => { tone.disconnect(); volume.disconnect() }
    },
    close() {
      if (context && context.state !== "closed") void context.close().catch(() => undefined)
      context = undefined
    },
  }
}
