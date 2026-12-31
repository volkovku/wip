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

localize(document.querySelector("main"))

// Statistics is a snapshot. On reload keep the selected page and offer a
// keyboard route back when the browser drops the previously focused link.
if (performance.getEntriesByType("navigation")[0]?.type === "reload" && document.activeElement === document.body) {
  document.getElementById("stats-session")?.focus({preventScroll: true})
}
