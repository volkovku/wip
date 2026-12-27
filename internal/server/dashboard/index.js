const statusText = document.querySelector('[role="status"]')
const dates = new Intl.DateTimeFormat('en', {
  dateStyle: 'medium', timeStyle: 'long'
})

function localize(main) {
  for (const time of main.querySelectorAll('time')) {
    time.textContent = dates.format(new Date(time.dateTime))
  }
}

document.addEventListener("click", event => {
  if (event.target.closest("a[href='#shared']")) document.getElementById("shared").open = true
})

localize(document.querySelector('main'))
const session = document.body.dataset.session
document.addEventListener("change", event => {
  if (event.target.id === "task-filter") event.target.form.requestSubmit()
})

const events = new EventSource('/dashboard/events' + (session ? '?session=' + session : ''))
let pending = false
let loading = false
let retry

function update(main) {
  const previous = document.querySelector("main")
  const focus = document.activeElement
  const focusedDetails = focus.closest("details")?.id
  const focusInMain = previous.contains(focus)
  const focusedLink = focus.closest("a")?.href
  for (const details of previous.querySelectorAll("details[open]")) {
    const next = main.querySelector("#" + details.id)
    if (next) next.open = true
  }
  for (const select of previous.querySelectorAll("select")) {
    const next = main.querySelector("#" + select.id)
    if (next && Array.from(next.options).some(option => option.value === select.value)) next.value = select.value
  }
  previous.replaceWith(main)
  if (!focusInMain) return
  if (focus.id) document.getElementById(focus.id)?.focus({preventScroll: true})
  if (focusedDetails && !focusedLink) document.getElementById(focusedDetails)?.querySelector("summary").focus({preventScroll: true})
  if (focusedLink) {
    const owner = focus.closest("[id]")
    const scope = owner ? document.getElementById(owner.id) : main
    Array.from(scope?.querySelectorAll("a") ?? []).find(link => link.href === focusedLink)?.focus({preventScroll: true})
  }
}

async function refresh() {
  pending = true
  if (loading) return
  clearTimeout(retry)
  loading = true
  try {
    while (pending) {
      pending = false
      const response = await fetch(location.href, {cache: 'no-store'})
      if (!response.ok) throw new Error()
      const page = new DOMParser().parseFromString(await response.text(), 'text/html')
      const main = page.querySelector('main')
      localize(main)
      if (page.body.dataset.session !== session) throw new Error()
      if (!pending) {
        update(main)
        document.title = page.title
      }
    }
    if (events.readyState === EventSource.OPEN) statusText.textContent = 'Live'
  } catch {
    if (events.readyState === EventSource.OPEN) statusText.textContent = 'Retrying'
    retry = setTimeout(refresh, 2000)
  } finally {
    loading = false
  }
}

events.onmessage = refresh
events.onerror = () => { statusText.textContent = 'Disconnected' }
