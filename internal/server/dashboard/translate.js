const original = document.querySelector('#original')
const russian = document.querySelector('#russian')
const status = document.querySelector('#translation-status')
const controls = document.querySelector('nav')
const source = [...document.body.childNodes].filter(node => node !== controls)
const form = controls.querySelector("#plan-answers")
const labels = new Map(Array.from(form?.querySelectorAll("[data-copy]") ?? [], el => [el.dataset.copy, el.textContent]))
let pending

function show(nodes, translated) {
  if (form) {
    for (const el of form.querySelectorAll("[data-copy]")) {
      const selector = '[data-copy="' + el.dataset.copy + '"]'
      const copy = nodes.find(node => node.matches?.(selector) || node.querySelector?.(selector))
      el.textContent = (copy?.matches(selector) ? copy : copy?.querySelector(selector))?.textContent ?? labels.get(el.dataset.copy)
    }
    nodes = nodes.filter(node => !node.matches?.("[data-question-copy],header,[data-copy=context]"))
  }
  for (const node of [...document.body.childNodes]) {
    if (node !== controls) node.remove()
  }
  document.body.append(...nodes)
  document.body.lang = translated ? 'ru' : 'en'
  original.setAttribute('aria-pressed', String(!translated))
  russian.setAttribute('aria-pressed', String(translated))
  status.textContent = translated ? 'Machine translation by ' + russian.dataset.provider : ''
}

original.addEventListener('click', () => {
  pending?.abort()
  pending = undefined
  russian.disabled = !russian.dataset.provider
  show(source, false)
})

russian.addEventListener('click', async () => {
  if (pending) return
  const request = new AbortController()
  pending = request
  russian.disabled = true
  status.textContent = 'Translating…'
  try {
    const response = await fetch(location.pathname + '?revision=' + russian.dataset.revision, {
      method: 'POST',
      signal: request.signal,
      headers: {'X-Wip-Translate': 'ru', 'X-Wip-Decision': russian.dataset.decision},
      redirect: 'error'
    })
    if (pending !== request) return
    if (response.status === 409) {
      status.textContent = 'Plan decision or provider changed. Refresh the preview before translating.'
      return
    }
    if (!response.ok) throw new Error()
    // The local server renders the escaped plan with the same template as the original.
    const html = await response.json()
    if (pending !== request) return
    const preview = new DOMParser().parseFromString(html, 'text/html')
    if (!preview.querySelector('header h1')) throw new Error()
    show([...preview.body.childNodes], true)
  } catch {
    if (pending === request) status.textContent = 'Translation unavailable. Try again.'
  } finally {
    if (pending === request) {
      pending = undefined
      russian.disabled = false
    }
  }
})
if (russian.dataset.provider) russian.disabled = false
