{
  const pad = n => String(n).padStart(2, '0')
  function tick() {
    const now = Date.now()
    for (const badge of document.querySelectorAll('[data-since]')) {
      const seconds = Math.max(0, Math.floor((now - Number(badge.dataset.since)) / 1000))
      const minutes = Math.floor(seconds / 60)
      const hours = Math.floor(minutes / 60)
      const elapsed = hours ? hours + 'h ' + pad(minutes % 60) + 'm ' + pad(seconds % 60) + 's'
        : minutes ? minutes + 'm ' + pad(seconds % 60) + 's' : seconds + 's'
      badge.textContent = badge.hasAttribute('data-work-time') ? elapsed : badge.textContent.split(' · ')[0] + ' · ' + elapsed
    }
  }
  tick()
  setInterval(tick, 1000)

  // A full plan stays on its displayed revision and in the selected language.
  // Refresh only its progress, including when a cached translation is shown.
  const id = document.currentScript.dataset.session
  if (id) {
    const revision = document.getElementById('russian').dataset.revision
    const events = new EventSource('/dashboard/events?session=' + id)
    let request
    let retry
    async function refresh() {
      clearTimeout(retry)
      request?.abort()
      const current = new AbortController()
      request = current
      try {
        const response = await fetch(location.pathname + '?revision=' + revision, {signal: current.signal})
        if (current !== request) return
        if (response.status === 404) {
          events.close()
          location.replace("/dashboard/")
          return
        }
        if (!response.ok) throw new Error()
        const page = new DOMParser().parseFromString(await response.text(), 'text/html')
        if (current !== request) return
        for (const badge of document.querySelectorAll('[data-progress]')) {
          const updated = page.querySelector('[data-progress="' + badge.dataset.progress + '"]')
          if (updated) badge.replaceWith(updated)
        }
        tick()
      } catch {
        if (current === request) retry = setTimeout(refresh, 2000)
      }
    }
    events.onmessage = refresh
    new MutationObserver(refresh).observe(document.body, {childList: true})
  }
}
