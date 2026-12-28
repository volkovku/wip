# WIP-47 — Cache plan translations across visits and restarts

Save successful translations in the server's private SQLite database. A reader who selects Russian for the same plan again should be able to read it even when the translation service is offline or rate-limited.

## Acceptance criteria

- Open the original by default. Translate a synthetic plan once, then select Russian in another tab, after a reload and after a server restart. Verify identical output and zero additional provider calls. Keep successful entries without a time limit.
- Match the session, numbered revision, source text, language pair, [provider](WIP-48-embed-libretranslate.md), model version where applicable and translation format. Never reuse a result across incompatible entries. Changing the approval status alone reuses unchanged prose. Changed feedback never shows an earlier translation.
- Check access, origin and the displayed decision before using the cache. Render translated text with current metadata through the escaped plan template. Preserve literal examples, code, paths and links. Keep workflow state, exports and command history unchanged.
- Share one translation across concurrent requests for the same input. Closing one tab must not cancel the other tab's result. Store only complete, validated text. Exercise HTTP 429, cancellation, partial responses and corrupt entries. Keep the original readable and allow an explicit retry.
- Test the [database migration](../STACK.md#persistence) on fresh and populated stores, including rollback on failure. Document retention, backup and upgrade behavior.

See the [storage format](../STACK.md#persistence) and [upgrade and backup guidance](../INSTALL.md#files-and-offline-backup).

[Implementation plan](../TASKS.md) · [Browser workflow](../WORKFLOW.md#read-a-plan-in-russian)
