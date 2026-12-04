import { create } from "zustand"
import type { ConnectionStatus } from "./client"

type RealtimeStatusState = { status: ConnectionStatus }

export const useRealtimeStatus = create<RealtimeStatusState>(() => ({ status: "IDLE" }))

export function setRealtimeStatus(status: ConnectionStatus) {
  useRealtimeStatus.setState({ status })
}
