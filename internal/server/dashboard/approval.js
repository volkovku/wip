const approvePlan = document.querySelector('#approve-plan')
const approvalMessage = document.querySelector('#approval-message')

approvePlan.addEventListener('click', async () => {
  approvePlan.disabled = true
  const revision = '?revision=' + approvePlan.dataset.revision
  try {
    const response = await fetch(location.pathname + '/approve' + revision, {
      method: 'POST',
      headers: {'X-Wip-Approve': approvePlan.dataset.approval},
      redirect: 'error'
    })
    if (response.status === 204) {
      location.replace(location.pathname + revision)
      return
    }
    if (response.status === 409 || response.status === 422) {
      approvalMessage.textContent = await response.text()
      return
    }
    if (response.status === 404) {
      approvalMessage.textContent = 'Session or plan no longer available.'
      return
    }
    throw new Error()
  } catch {
    approvalMessage.textContent = 'Approval could not be confirmed. Refresh and check the decision.'
  }
})
