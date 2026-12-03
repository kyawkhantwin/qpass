export function branchClockFormatter(timeZone: string) {
  return new Intl.DateTimeFormat("en-GB", {
    timeZone, hour: "2-digit", minute: "2-digit", second: "2-digit",
  })
}

export function branchDateFormatter(timeZone: string) {
  return new Intl.DateTimeFormat("en-GB", {
    timeZone, weekday: "long", month: "long", day: "numeric",
  })
}
