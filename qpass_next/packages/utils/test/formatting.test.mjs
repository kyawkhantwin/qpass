import { strict as assert } from "node:assert"
import { test } from "node:test"
import { branchClockFormatter, branchDateFormatter } from "../src/date.ts"
import { formatDuration } from "../src/duration.ts"

test("uses the branch timezone across midnight with a half-hour offset", () => {
  const instant = new Date("2026-12-03T19:00:00Z")
  assert.equal(branchClockFormatter("Asia/Yangon").format(instant), "01:30:00")
  assert.equal(branchDateFormatter("Asia/Yangon").format(instant), "Friday 4 December")
})

test("formats elapsed service time, including shifts over 24 hours", () => {
  assert.equal(formatDuration(90_061.9), "25:01:01")
  assert.equal(formatDuration(-1), "00:00:00")
  assert.equal(formatDuration(Number.NaN), "00:00:00")
})
