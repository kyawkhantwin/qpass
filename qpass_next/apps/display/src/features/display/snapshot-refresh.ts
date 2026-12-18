export function createSnapshotRefresh(fetchSnapshot: () => Promise<unknown>, delay = 150) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let running = false
  let pending = false
  let disposed = false

  function request() {
    if (disposed) return
    pending = true
    if (timer !== undefined || running) return
    timer = setTimeout(run, delay)
  }

  async function run() {
    timer = undefined
    pending = false
    running = true
    try {
      await fetchSnapshot()
    } catch {
      // The query reports failures and retries through its normal recovery policy.
    } finally {
      running = false
      if (pending) request()
    }
  }

  return {
    request,
    dispose() {
      disposed = true
      clearTimeout(timer)
    },
  }
}
