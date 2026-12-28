const original = document.querySelector('#original')
const russian = document.querySelector('#russian')
const status = document.querySelector('#translation-status')
const controls = document.querySelector('nav')
const source = [...document.body.childNodes].filter(node => node !== controls)
let translated
let pending

function show(nodes, translated) {
  for (const node of [...document.body.childNodes]) {
    if (node !== controls) node.remove()
  }
  document.body.append(...nodes)
  document.body.lang = translated ? 'ru' : 'en'
  original.setAttribute('aria-pressed', String(!translated))
  russian.setAttribute('aria-pressed', String(translated))
  status.textContent = translated ? 'Machine translation by Google Translate' : ''
}

original.addEventListener('click', () => {
  pending?.abort()
  pending = undefined
  russian.disabled = false
  show(source, false)
})

russian.addEventListener('click', async () => {
  if (pending) return
  if (translated) {
    show(translated, true)
    return
  }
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
      status.textContent = 'Plan decision changed. Refresh the preview before translating.'
      return
    }
    if (!response.ok) throw new Error()
    // The local server renders the escaped plan with the same template as the original.
    const html = await response.json()
    if (pending !== request) return
    const preview = new DOMParser().parseFromString(html, 'text/html')
    if (!preview.querySelector('header h1')) throw new Error()
    translated = [...preview.body.childNodes]
    show(translated, true)
  } catch {
    if (pending === request) status.textContent = 'Translation unavailable. Try again.'
  } finally {
    if (pending === request) {
      pending = undefined
      russian.disabled = false
    }
  }
})
russian.disabled = false
