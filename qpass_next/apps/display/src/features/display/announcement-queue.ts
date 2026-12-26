const MAX_SPEECH_MS = 12_000
const femaleEnglishVoice =
  /\b(samantha|aria|jenny|zira|sonia|libby|hazel|susan|karen|moira|tessa|veena|serena|salli|joanna|amy|emma|female)\b/i

export function ticketAnnouncement(number: string, counter: string) {
  const digits = ["zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"]
  const spoken = [...number.toUpperCase()]
    .map((character) => (/^[0-9]$/.test(character) ? digits[Number(character)] : character))
    .join(" ")
  const destination = /^counter\b/i.test(counter) ? counter : `counter ${counter}`
  return `Ticket ${spoken}, please come to ${destination}.`
}

export function createAnnouncementQueue(options: {
  isMuted: () => boolean
  chime: () => void
  onSpeechError?: () => void
}) {
  type Announcement = {
    message: string
    queuedAt: number
    ticketId?: string
    valid?: () => boolean
    beforeSpeak?: () => void
    afterSpeak?: () => void
  }
  const pending: Announcement[] = []
  let active: Announcement | undefined
  let running = false
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function next() {
    if (running || options.isMuted()) return
    let announcement = pending.shift()
    while (announcement && (performance.now() - announcement.queuedAt > 30_000 || announcement.valid?.() === false)) {
      announcement = pending.shift()
    }
    if (!announcement) return
    active = announcement
    running = true
    announcement.beforeSpeak?.()
    try {
      options.chime()
    } catch {
      // Speech can still work when the audio context cannot play the chime.
    }
    if (!("speechSynthesis" in window) || !("SpeechSynthesisUtterance" in window)) {
      options.onSpeechError?.()
      finish()
      return
    }

    const current = generation
    const utterance = new SpeechSynthesisUtterance(announcement.message)
    utterance.lang = "en"
    const voice = window.speechSynthesis
      .getVoices()
      .find(
        (candidate) =>
          /^en(?:[-_]|$)/i.test(candidate.lang) &&
          !/\b(?:male|non-female)\b/i.test(candidate.name) &&
          femaleEnglishVoice.test(candidate.name),
      )
    if (voice) {
      utterance.voice = voice
      utterance.lang = voice.lang
    }
    utterance.rate = 0.85
    utterance.pitch = 1.05
    let retriedWithDefault = false
    function complete() {
      if (current !== generation || !running) return
      generation += 1
      clearTimeout(timer)
      finish()
    }
    utterance.onend = complete
    utterance.onerror = () => {
      if (current !== generation) return
      if (voice && !retriedWithDefault) {
        retriedWithDefault = true
        utterance.voice = null
        utterance.lang = "en"
        try {
          window.speechSynthesis.speak(utterance)
          return
        } catch {
          // Let the operator know that both voice choices failed.
        }
      }
      options.onSpeechError?.()
      complete()
    }
    timer = setTimeout(() => {
      if (current !== generation) return
      utterance.onend = null
      utterance.onerror = null
      window.speechSynthesis.cancel()
      options.onSpeechError?.()
      complete()
    }, MAX_SPEECH_MS)
    try {
      window.speechSynthesis.speak(utterance)
    } catch {
      options.onSpeechError?.()
      complete()
    }
  }

  function finish() {
    const announcement = active
    active = undefined
    running = false
    announcement?.afterSpeak?.()
    next()
  }

  return {
    discard(ticketId: string) {
      for (let index = pending.length - 1; index >= 0; index--) {
        if (pending[index]?.ticketId === ticketId) pending.splice(index, 1)
      }
    },
    enqueue(message: string, callbacks?: Omit<Announcement, "message" | "queuedAt">) {
      if (options.isMuted()) return
      pending.push({ message, queuedAt: performance.now(), ...callbacks })
      next()
    },
    clear() {
      generation += 1
      clearTimeout(timer)
      pending.length = 0
      active?.afterSpeak?.()
      active = undefined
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
      if (!context || context.state === "closed") return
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
      tone.onended = () => {
        tone.disconnect()
        volume.disconnect()
      }
    },
    close() {
      if (context && context.state !== "closed") void context.close().catch(() => undefined)
      context = undefined
    },
  }
}
