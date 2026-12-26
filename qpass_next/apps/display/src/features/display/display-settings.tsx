"use client"

import { useSyncExternalStore, useRef, useState, type FormEvent } from "react"
import { Button } from "@qms/ui/components/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@qms/ui/components/dialog"
import { Input } from "@qms/ui/components/input"
import { Settings } from "@qms/ui/components/display-control-icons"

const defaults = { columns: 4, fontPercent: 100, counterFontPercent: 100, waitingLimit: 10, cardHeightPercent: 100, callingSeconds: 8, servingSeconds: 10, neverSleep: false }
export type DisplayOptions = typeof defaults

function positiveInteger(value: number | undefined, fallback: number) {
  return value !== undefined && Number.isSafeInteger(value) && value > 0 ? value : fallback
}

function parseOptions(value: Partial<DisplayOptions>) {
  return {
    columns: positiveInteger(value.columns, defaults.columns),
    fontPercent: positiveInteger(value.fontPercent, defaults.fontPercent),
    counterFontPercent: positiveInteger(value.counterFontPercent, defaults.counterFontPercent),
    waitingLimit: positiveInteger(value.waitingLimit, defaults.waitingLimit),
    cardHeightPercent: positiveInteger(value.cardHeightPercent, defaults.cardHeightPercent),
    callingSeconds: positiveInteger(value.callingSeconds, defaults.callingSeconds),
    servingSeconds: positiveInteger(value.servingSeconds, defaults.servingSeconds),
    neverSleep: value.neverSleep === true,
  }
}

function subscribeOptions(notify: () => void) {
  window.addEventListener("storage", notify)
  window.addEventListener("qpass-display-options", notify)
  return () => {
    window.removeEventListener("storage", notify)
    window.removeEventListener("qpass-display-options", notify)
  }
}

export function useDisplayOptions(branchId: string, view: "queue" | "service") {
  const key = `qpass-display-options:${branchId}:${view}`
  const [session, setSession] = useState<{ key: string; options: DisplayOptions }>()
  const stored = useSyncExternalStore(subscribeOptions, () => {
    try { return localStorage.getItem(key) } catch { return null }
  }, () => null)
  let options = defaults
  if (session?.key === key) options = session.options
  else if (stored) {
    try { options = parseOptions(JSON.parse(stored)) } catch { /* Ignore corrupt settings. */ }
  }

  function save(next: DisplayOptions) {
    try {
      localStorage.setItem(key, JSON.stringify(next))
      setSession(undefined)
      window.dispatchEvent(new Event("qpass-display-options"))
    } catch { setSession({ key, options: next }) }
  }
  return [options, save] as const
}

export function DisplaySettings({ options, save, view }: {
  options: DisplayOptions
  save: (options: DisplayOptions) => void
  view: "queue" | "service"
}) {
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    save(parseOptions({
      columns: Number(data.get("columns")),
      fontPercent: Number(data.get("fontPercent")),
      counterFontPercent: view === "service" ? Number(data.get("counterFontPercent")) : options.counterFontPercent,
      waitingLimit: view === "queue" ? Number(data.get("waitingLimit")) : options.waitingLimit,
      cardHeightPercent: view === "service" ? Number(data.get("cardHeightPercent")) : options.cardHeightPercent,
      callingSeconds: view === "service" ? Number(data.get("callingSeconds")) : options.callingSeconds,
      servingSeconds: view === "service" ? Number(data.get("servingSeconds")) : options.servingSeconds,
      neverSleep: options.neverSleep,
    }))
    setOpen(false)
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Button ref={trigger} size="icon" variant="ghost" className="size-7 min-h-0" aria-label="Display settings" title="Display settings" onClick={() => setOpen(true)}>
        <Settings aria-hidden="true" className="size-4" />
      </Button>
      <DialogContent onCloseAutoFocus={(event) => { event.preventDefault(); trigger.current?.focus() }}>
        <DialogTitle className="text-lg font-semibold">Display settings</DialogTitle>
        <DialogDescription className="mt-1 text-sm text-muted-foreground">
          Settings are saved for this display in this browser.
        </DialogDescription>
        <form onSubmit={submit} className="mt-4 grid gap-4">
          <div className="grid grid-cols-2 gap-3">
            <label className="grid gap-1.5 text-sm">Maximum columns
              <Input name="columns" type="number" min={1} required defaultValue={options.columns} />
            </label>
            <label className="grid gap-1.5 text-sm">Ticket font size (%)
              <Input name="fontPercent" type="number" min={1} required defaultValue={options.fontPercent} />
            </label>
            {view === "queue" && (
              <label className="grid gap-1.5 text-sm">Waiting ticket limit
                <span lang="my">ပြသမည့် တန်းစီလက်မှတ် အရေအတွက်</span>
                <Input name="waitingLimit" type="number" min={1} required defaultValue={options.waitingLimit} />
              </label>
            )}
            {view === "service" && <>
              <label className="grid gap-1.5 text-sm">Counter font size (%)
                <Input name="counterFontPercent" type="number" min={1} required defaultValue={options.counterFontPercent} />
              </label>
              <label className="grid gap-1.5 text-sm">Card height (%)
                <Input name="cardHeightPercent" type="number" min={1} required defaultValue={options.cardHeightPercent} />
              </label>
              <label className="grid gap-1.5 text-sm">Calling slide (seconds)
                <Input name="callingSeconds" type="number" min={1} required defaultValue={options.callingSeconds} />
              </label>
              <label className="grid gap-1.5 text-sm">Serving slide (seconds)
                <Input name="servingSeconds" type="number" min={1} required defaultValue={options.servingSeconds} />
              </label>
            </>}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => { save({ ...defaults, neverSleep: options.neverSleep }); setOpen(false) }}>Reset to defaults</Button>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
            <Button type="submit">{view === "queue" ? "Save as default" : "Save"}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
