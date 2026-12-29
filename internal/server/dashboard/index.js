const statusText = document.querySelector('[role="status"]')
function setStatus(text) {
  statusText.textContent = text
  statusText.classList.toggle("bg-green-lt", text === "Live")
  statusText.classList.toggle("bg-secondary-lt", text !== "Live")
}
function localTimestamp(date) {
  const twoDigits = value => String(value).padStart(2, "0")
  const year = String(date.getFullYear()).padStart(4, "0")
  const day = [year, twoDigits(date.getMonth() + 1), twoDigits(date.getDate())].join("-")
  const clock = [date.getHours(), date.getMinutes(), date.getSeconds()].map(twoDigits).join(":")
  return day + " " + clock
}

function localize(main) {
  for (const time of main.querySelectorAll('time')) {
    time.textContent = localTimestamp(new Date(time.dateTime))
  }
}

document.addEventListener("click", event => {
  if (event.target.closest("a[href='#shared']")) document.getElementById("shared").open = true
})

function selectedProjects(main) {
  return new Set(Array.from(main.querySelectorAll("#projects input:checked"), input => input.value))
}

let approving = false

function updateSelection(main) {
  const rows = main.querySelectorAll('[data-session-id]')
  const selected = []
  for (const row of rows) {
    const input = row.querySelector('input')
    if (row.closest('[hidden]')) input.checked = false
    input.disabled = approving
    const button = row.querySelector('button')
    if (button) button.disabled = approving || !button.dataset.approval
    if (input.checked) selected.push(row)
  }
  const count = main.querySelector('#selected-count')
  if (count) {
    count.textContent = selected.length + ' selected'
    for (const button of main.querySelectorAll('#session-actions button')) {
      button.disabled = approving || !selected.length
    }
  }
  return selected
}

async function approveRows(rows, bulk) {
  if (approving) return
  approving = true
  const main = document.querySelector('main')
  main.querySelector('#action-result').textContent = 'Approving…'
  updateSelection(main)
  let approved = 0
  let skipped = 0
  const failures = []
  for (const row of rows) {
    const {sessionId} = row.dataset
    const {revision, approval} = row.querySelector('button')?.dataset ?? {}
    // Keep the original decision, but recheck the current selection after
    // each await. A refresh may have replaced the row or cleared its checkbox.
    const current = document.getElementById('select-' + sessionId)
    const currentApproval = current?.closest('[data-session-id]').querySelector('button')?.dataset.approval
    if (!approval || currentApproval !== approval || current.closest('[hidden]') || (bulk && !current.checked)) {
      skipped++
      continue
    }
    const url = '/dashboard/session/' + sessionId + '/plan/approve?revision=' + revision
    let message = 'Unconfirmed. Refresh and check the decision.'
    try {
      const response = await fetch(url, {
        method: 'POST', headers: {'X-Wip-Approve': approval}, redirect: 'error'
      })
      if (response.status === 204) {
        approved++
        continue
      }
      if (response.status === 404) message = 'Session or plan no longer available.'
      if (response.status === 409 || response.status === 422) message = await response.text()
    } catch {
      // The server may have committed before the connection failed.
    }
    failures.push(sessionId + ' r' + revision + ' · ' + message)
  }
  const summary = approved + ' approved, ' + skipped + ' skipped'
  document.querySelector('#action-result').textContent = failures.length
    ? [summary + ', ' + failures.length + ' failed or unconfirmed', ...failures].join('\n')
    : summary
  approving = false
  updateSelection(document.querySelector('main'))
  refresh()
}

function filterProjects(main, selected) {
  const controls = main.querySelector("#projects")
  if (controls) {
    controls.hidden = false
    for (const input of controls.querySelectorAll("input")) {
      input.checked = selected.has(input.value)
    }
    // A project may disappear while the index is open.
    selected = selectedProjects(main)
    for (const group of main.querySelectorAll("[data-project]")) {
      group.hidden = selected.size > 0 && !selected.has(group.dataset.project)
    }
  } else {
    selected.clear()
  }
  updateSelection(main)
  // Keep the filter on return from confirmation. Live updates use the DOM.
  try {
    sessionStorage.setItem("projects", JSON.stringify([...selected]))
  } catch {
    // Storage can be disabled.
  }
}

const initial = document.querySelector("main")
localize(initial)
if (initial.querySelector("#projects")) {
  let selected = new Set()
  try {
    selected = new Set(JSON.parse(sessionStorage.getItem("projects")))
  } catch {
    // Start with all projects if storage is unavailable.
  }
  filterProjects(initial, selected)
}
document.addEventListener("click", event => {
  if (event.target.id === "clear-projects") filterProjects(event.target.closest("main"), new Set())
  const button = event.target.closest('button')
  if (button?.disabled) return
  if (button?.id === 'approve-selected') approveRows(updateSelection(button.closest('main')), true)
  if (button?.dataset.approval) approveRows([button.closest('[data-session-id]')], false)
})
const session = document.body.dataset.session
// Turn numbered deep links into stable ID positions. Once Previous reaches
// a full first page it should follow new activity again.
function pinPage() {
  const timeline = document.getElementById("timeline")
  if (!timeline) return
  const url = new URL(location.href)
  if (timeline.dataset.top !== "0" && Number(url.searchParams.get("page")) > 1) {
    url.searchParams.delete("page")
    url.searchParams.set("at", timeline.dataset.top)
  } else if (timeline.hasAttribute("data-latest") && url.searchParams.has("newer")) {
    url.searchParams.delete("newer")
  } else {
    return
  }
  history.replaceState(null, "", url)
}
pinPage()
document.addEventListener("change", event => {
  if (event.target.matches('[data-session-id] input')) updateSelection(event.target.closest('main'))
  if (event.target.matches("#projects input")) {
    const main = event.target.closest("main")
    filterProjects(main, selectedProjects(main))
  }
  if (event.target.id === "task-filter" || event.target.id === "page-size") event.target.form.requestSubmit()
})

const events = new EventSource('/dashboard/events' + (session ? '?session=' + session : ''))
let pending = false
let loading = false
let retry

function update(main) {
  const previous = document.querySelector("main")
  // An expanded task above the history can grow even on an older page.
  const historyList = previous.querySelector("#timeline")
  const reading = previous.querySelector("#prev-page") && historyList.getBoundingClientRect().top <= 0
  const anchor = reading && Array.from(historyList.querySelectorAll("article[id]")).find(row => row.getBoundingClientRect().bottom > 0)
  const top = anchor && anchor.getBoundingClientRect().top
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
  if (!session) {
    for (const input of previous.querySelectorAll('[data-session-id] input:checked')) {
      const next = main.querySelector('#' + input.id)
      if (next && next.dataset.decision === input.dataset.decision) next.checked = true
    }
    main.querySelector('#action-result').textContent = previous.querySelector('#action-result').textContent
    filterProjects(main, selectedProjects(previous))
  }
  previous.replaceWith(main)
  if (anchor) {
    const row = document.getElementById(anchor.id)
    // Finish the correction before the next refresh samples the anchor.
    if (row) scrollBy({top: row.getBoundingClientRect().top - top, behavior: "instant"})
  }
  pinPage()
  if (!focusInMain) return
  if (focus.id) {
    let target = document.getElementById(focus.id)
    if (!session && (!target || target.disabled || target.closest('[hidden]'))) {
      // When a decision disables a row or the toolbar, keep keyboard
      // navigation close to the session that prompted the change.
      const input = focus.closest('[data-session-id]')?.querySelector('input') ??
        previous.querySelector('[data-session-id] input:checked')
      const row = focus.closest('[data-session-id]')
      const link = row && document.getElementById('questions-' + row.dataset.sessionId)
      const sessionLink = row && focus.id.startsWith('questions-') ? main.querySelector('a[href="/dashboard/session/' + row.dataset.sessionId + '"]') : null
      target = link ?? sessionLink ?? (input && document.getElementById(input.id))
      if (!target || target.disabled || target.closest('[hidden]')) {
        target = main.querySelector('#clear-projects') ?? main
      }
    }
    target?.focus({preventScroll: true})
  }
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
      if (session && response.status === 404) {
        events.close()
        location.replace("/dashboard/")
        return
      }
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
    if (events.readyState === EventSource.OPEN) setStatus("Live")
  } catch {
    if (events.readyState === EventSource.OPEN) setStatus("Retrying")
    retry = setTimeout(refresh, 2000)
  } finally {
    loading = false
  }
}

events.onmessage = refresh
events.onerror = () => { setStatus("Disconnected") }
