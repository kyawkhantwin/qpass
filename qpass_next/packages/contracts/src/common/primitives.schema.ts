import { z } from "zod"

export const idSchema = z.uuid()
export const timestampSchema = z.iso.datetime({ offset: true })
export const dateSchema = z.iso.date()
export const countSchema = z.number().int().nonnegative()
export const timezoneSchema = z.string().min(1).max(100).refine((value) => {
  try {
    new Intl.DateTimeFormat("en", { timeZone: value })
    return true
  } catch {
    return false
  }
}, "Select a valid timezone.")
