import { ApiError } from "@qms/api-client/core/error"
import { queueNotificationSchema, type QueueNotification } from "@qms/contracts/realtime/event.schema"

export type ConnectionStatus = "IDLE" | "CONNECTING" | "CONNECTED" | "RECONNECTING" | "DISCONNECTED" | "AUTH_REQUIRED"

type ConnectionOptions = {
  branchId: string
  websocketUrl: string
  issueTicket: (signal: AbortSignal) => Promise<string>
  onStatus: (status: ConnectionStatus) => void
  onEvent: (event: QueueNotification) => void
}

export function createRealtimeConnection(options: ConnectionOptions) {
  const url = new URL(options.websocketUrl)
  const secure = url.protocol === "wss:"
  if ((!secure && (url.protocol !== "ws:" || location.protocol === "https:")) || url.username || url.password || url.hash || url.search) {
    throw new TypeError("Invalid WebSocket endpoint")
  }

  let running = false
  let generation = 0
  let attempts = 0
  let socket: WebSocket | undefined
  let request: AbortController | undefined
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let openTimer: ReturnType<typeof setTimeout> | undefined
  let heartbeatTimer: ReturnType<typeof setTimeout> | undefined
  const seen = new Map<string, number>()

  function cancelConnection() {
    generation += 1
    clearTimeout(retryTimer)
    clearTimeout(openTimer)
    clearTimeout(heartbeatTimer)
    request?.abort()
    request = undefined
    socket?.close()
    socket = undefined
  }

  function retry() {
    if (!running) return
    options.onStatus(navigator.onLine ? "RECONNECTING" : "DISCONNECTED")
    if (!navigator.onLine) return
    const delay = Math.min(30_000, 1_000 * 2 ** Math.min(attempts++, 5))
    retryTimer = setTimeout(() => void connect(), Math.round(delay * (0.5 + Math.random() * 0.5)))
  }

  async function connect() {
    if (!running || !navigator.onLine) return
    cancelConnection()
    const current = generation
    const controller = new AbortController()
    request = controller
    options.onStatus(attempts ? "RECONNECTING" : "CONNECTING")

    try {
      const ticket = await options.issueTicket(controller.signal)
      if (!running || current !== generation) return
      request = undefined

      const endpoint = new URL(url)
      endpoint.searchParams.set("ticket", ticket)
      const active = new WebSocket(endpoint)
      socket = active
      openTimer = setTimeout(() => active.close(), 10_000)

      active.onopen = () => {
        if (socket !== active || current !== generation) return
        clearTimeout(openTimer)
        attempts = 0
        options.onStatus("CONNECTED")
      }
      active.onclose = () => {
        if (socket !== active || current !== generation) return
        clearTimeout(openTimer)
        clearTimeout(heartbeatTimer)
        socket = undefined
        retry()
      }
      active.onmessage = (message) => {
        if (socket !== active || current !== generation || typeof message.data !== "string" || message.data.length > 65_536) return
        let input: unknown
        try {
          input = JSON.parse(message.data)
        } catch {
          return
        }
        if (input && typeof input === "object" && "type" in input && input.type === "heartbeat") {
          if ("timeout_ms" in input && typeof input.timeout_ms === "number" && input.timeout_ms > 0) {
            clearTimeout(heartbeatTimer)
            heartbeatTimer = setTimeout(() => {
              console.warn("realtime.heartbeat.missed", { branchId: options.branchId })
              active.close()
            }, Math.min(2_147_483_647, input.timeout_ms))
          }
          return
        }
        const parsed = queueNotificationSchema.safeParse(input)
        if (!parsed.success || parsed.data.branch_id !== options.branchId) return

        const now = Date.now()
        const event = parsed.data
        if ((seen.get(event.event_id) ?? 0) > now) {
          console.debug("realtime.event.duplicate", { branchId: options.branchId, eventId: event.event_id })
          return
        }
        seen.delete(event.event_id)
        while (seen.size >= 512) {
          const oldest = seen.keys().next()
          if (!oldest.done) seen.delete(oldest.value)
        }
        seen.set(event.event_id, now + 300_000)
        options.onEvent(event)
      }
    } catch (error) {
      if (!running || current !== generation) return
      request = undefined
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
        stop()
        options.onStatus("AUTH_REQUIRED")
        return
      }
      retry()
    }
  }

  function handleOffline() {
    cancelConnection()
    options.onStatus("DISCONNECTED")
  }

  function handleOnline() {
    void connect()
  }

  function start() {
    if (running) return
    running = true
    window.addEventListener("offline", handleOffline)
    window.addEventListener("online", handleOnline)
    if (navigator.onLine) void connect()
    else options.onStatus("DISCONNECTED")
  }

  function stop() {
    if (!running) return
    running = false
    cancelConnection()
    window.removeEventListener("offline", handleOffline)
    window.removeEventListener("online", handleOnline)
    attempts = 0
    seen.clear()
    options.onStatus("IDLE")
  }

  return { start, stop }
}
