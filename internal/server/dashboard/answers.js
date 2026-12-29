const answerForm = document.querySelector('#plan-answers')
const groups = [...answerForm.querySelectorAll('fieldset')]
const submit = answerForm.querySelector('#submit-answers')
const recommend = answerForm.querySelector('#select-recommended')
const feedback = answerForm.querySelector('#answers-status')
const revision = '?revision=' + answerForm.dataset.revision
const target = location.pathname + '/answers' + revision
let submitting = false

function validate() {
  let message = ''
  for (const group of groups) {
    const choice = group.querySelector('input:checked')
    const field = group.querySelector('input[type=text]')
    const custom = choice?.value === 'other'
    const blank = custom && !field.value.trim()
    const long = custom && new TextEncoder().encode(field.value).length > 2048
    field.required = custom
    field.setAttribute('aria-invalid', String(blank || long))
    if (blank) message = 'Enter an Other answer for question ' + group.dataset.question + '.'
    else if (long) message = 'Keep each Other answer within 2048 bytes.'
    else if (!choice && !message) message = 'Choose one answer per question.'
  }
  submit.disabled = submitting || !!message
  feedback.textContent = message
}

for (const group of groups) {
  const other = group.querySelector('input[type=text]')
  const selectOther = () => {
    group.querySelector('[value=other]').checked = true
    validate()
  }
  other.addEventListener('click', selectOther)
  other.addEventListener('input', selectOther)
}
answerForm.addEventListener('input', validate)
recommend.disabled = !answerForm.querySelector('[data-recommended]')
recommend.addEventListener('click', () => {
  for (const choice of answerForm.querySelectorAll('[data-recommended]')) choice.checked = true
  validate()
})

answerForm.addEventListener('submit', async event => {
  event.preventDefault()
  if (submitting || submit.disabled) return
  const answers = groups.map(group => {
    const choice = group.querySelector('input:checked')
    const question_id = Number(group.dataset.question)
    return choice.value === 'other'
      ? {question_id, text: group.querySelector('input[type=text]').value}
      : {question_id, option_id: Number(choice.value)}
  })
  submitting = true
  submit.disabled = recommend.disabled = true
  for (const group of groups) group.disabled = true
  feedback.textContent = 'Submitting answers…'
  let message = 'Submission could not be confirmed. Retry or refresh to check the round.'
  try {
    const response = await fetch(target, {
      method: 'POST',
      headers: {'Content-Type': 'application/json', 'X-Wip-Answers': answerForm.dataset.answers},
      body: JSON.stringify({answers}),
      redirect: 'error'
    })
    if (!answerForm.isConnected) return
    if (response.status === 204) {
      feedback.textContent = 'Answers submitted.'
      location.replace(location.pathname + revision)
      return
    }
    if (response.status === 409 || response.status === 404) {
      feedback.textContent = 'This round has changed. Refresh the plan.'
      return
    }
    if (response.status === 400 || response.status === 413) message = await response.text()
  } catch {
    // A lost response can follow a committed submission.
  }
  if (!answerForm.isConnected) return
  submitting = false
  for (const group of groups) group.disabled = false
  recommend.disabled = !answerForm.querySelector('[data-recommended]')
  validate()
  feedback.textContent = message
})
validate()
