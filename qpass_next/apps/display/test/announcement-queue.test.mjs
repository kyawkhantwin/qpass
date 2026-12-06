import { strict as assert } from "node:assert"
import { test } from "node:test"
import { createAnnouncementQueue } from "../src/features/display/announcement-queue.ts"

test("speaks calls in sequence and clears queued audio on mute", (context) => {
  const originalWindow = globalThis.window
  const originalUtterance = globalThis.SpeechSynthesisUtterance
  const spoken = []
  let chimes = 0
  let cancelled = 0
  let muted = false
  globalThis.SpeechSynthesisUtterance = class {
    constructor(text) { this.text = text }
  }
  globalThis.window = {
    SpeechSynthesisUtterance: globalThis.SpeechSynthesisUtterance,
    speechSynthesis: {
      getVoices() { return [] },
      speak(utterance) { spoken.push(utterance) },
      cancel() { cancelled += 1 },
    },
  }

  const queue = createAnnouncementQueue({ isMuted: () => muted, chime: () => { chimes += 1 } })
  context.after(() => {
    queue.clear()
    if (originalWindow === undefined) delete globalThis.window
    else globalThis.window = originalWindow
    if (originalUtterance === undefined) delete globalThis.SpeechSynthesisUtterance
    else globalThis.SpeechSynthesisUtterance = originalUtterance
  })

  queue.enqueue("Ticket A001")
  queue.enqueue("Ticket A002")
  queue.enqueue("Ticket A003")
  assert.deepEqual(spoken.map((item) => item.text), ["Ticket A001"])
  spoken[0].onend()
  assert.deepEqual(spoken.map((item) => item.text), ["Ticket A001", "Ticket A002"])
  muted = true
  queue.clear()
  spoken[1].onend()
  queue.enqueue("Ticket A004")
  assert.equal(spoken.length, 2)
  assert.equal(chimes, 2)
  assert.equal(cancelled, 1)
})
