# WIP-46 — Handle long plans and translation failures

Bound the [translation requests](../ARCHITECTURE.md#browser-access). Display a complete result only after every batch succeeds.

## Acceptance criteria

- Translate repeated paragraphs and Unicode across the request limit. Verify order, exact separators and complete characters.
- Exercise offline, timeout, rate limit, malformed, oversized and incomplete responses. Retain the original and allow an explicit retry.
- Use a narrow viewport and keyboard. Switch back to Original during a delayed request. Ignore its late result, avoid duplicate requests and reuse completed translations in the open page. [WIP-47](WIP-47-cache-plan-translations.md) extends reuse across visits.

[Implementation plan](../TASKS.md) · [Browser workflow](../WORKFLOW.md#read-a-plan-in-russian)
