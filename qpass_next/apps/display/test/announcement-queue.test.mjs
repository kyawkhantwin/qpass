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
  let visibleTicket
  const visibleDuringSpeech = []
  let errors = 0
  globalThis.SpeechSynthesisUtterance = class {
    constructor(text) { this.text = text }
  }
  globalThis.window = {
    SpeechSynthesisUtterance: globalThis.SpeechSynthesisUtterance,
    speechSynthesis: {
      getVoices() { return [] },
      speak(utterance) {
        spoken.push(utterance)
        visibleDuringSpeech.push(visibleTicket)
      },
      cancel() { cancelled += 1 },
    },
  }

  const queue = createAnnouncementQueue({
    isMuted: () => muted,
    chime: () => { chimes += 1 },
    onSpeechError: () => { errors += 1 },
  })
  const enqueue = (number) => queue.enqueue("Ticket " + number, {
    beforeSpeak: () => { visibleTicket = number },
    afterSpeak: () => { visibleTicket = undefined },
  })
  context.after(() => {
    queue.clear()
    if (originalWindow === undefined) delete globalThis.window
    else globalThis.window = originalWindow
    if (originalUtterance === undefined) delete globalThis.SpeechSynthesisUtterance
    else globalThis.SpeechSynthesisUtterance = originalUtterance
  })

  enqueue("A001")
  enqueue("A002")
  enqueue("A003")
  assert.deepEqual(spoken.map((item) => item.text), ["Ticket A001"])
  spoken[0].onend()
  assert.deepEqual(spoken.map((item) => item.text), ["Ticket A001", "Ticket A002"])
  assert.deepEqual(visibleDuringSpeech, ["A001", "A002"])
  spoken[1].onerror()
  assert.equal(errors, 1)
  assert.equal(spoken[2].text, "Ticket A003")
  assert.equal(visibleTicket, "A003")
  muted = true
  queue.clear()
  spoken[2].onend()
  enqueue("A004")
  assert.equal(visibleTicket, undefined)
  assert.equal(spoken.length, 3)
  assert.equal(chimes, 3)
  assert.equal(cancelled, 1)

  muted = false
  for (let index = 0; index < 24; index++) enqueue("B" + index)
  for (let index = 0; index < 24; index++) {
    assert.equal(spoken.length, index + 4)
    assert.equal(visibleTicket, "B" + index)
    spoken[index + 3].onend()
  }
  enqueue("C001")
  queue.enqueue("cancelled", { ticketId: "cancelled" })
  queue.enqueue("already served", { valid: () => false })
  queue.enqueue("recall", { ticketId: "C001" })
  queue.discard("cancelled")
  spoken.at(-1).onend()
  assert.equal(spoken.at(-1).text, "recall")
  spoken.at(-1).onend()
})
