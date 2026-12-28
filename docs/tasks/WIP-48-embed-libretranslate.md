# WIP-48 — Select Google Translate or embedded LibreTranslate in configuration

Use embedded LibreTranslate by default for all dashboard sessions. Use Google Translate only when the server owner explicitly selects it in the `wip` configuration. Ship a single executable that can translate between English and Russian in both directions from the first offline start.

## Acceptance criteria

- Verify that both a missing configuration file and an omitted provider setting select LibreTranslate with zero Google requests. Test both explicit choices and confirm that removing the Google setting restores local translation. Document the default, valid values and how to apply changes.
- Keep Original as the initial view and identify the selected provider before any text is sent. Translate only on request.
- Embed [LibreTranslate](https://github.com/LibreTranslate/LibreTranslate), its [Argos Translate](https://github.com/argosopentech/argos-translate) runtime, both [EN → RU and RU → EN models](https://docs.libretranslate.com/guides/supported_languages/), sentence segmentation data, native libraries and all other required assets in the `wip` binary. Require no separate installation, running translation service, Docker, system Python or downloads.
- Copy only the binary to a clean Linux environment with empty data directories and external networking disabled. Start without a configuration file, translate an uncached English plan in the dashboard and test an uncached Russian passage through the same provider in reverse. Verify meaningful translations in both directions before and after restart.
- Never send text to Google when LibreTranslate is selected. An invalid provider, missing model or local failure must leave the original readable and report the problem without switching providers.
- Preserve the [single-executable build](../STACK.md#build-and-distribution). Pin and verify bundled artifacts, document their licenses and redistribution requirements, and report installed size, any runtime extraction and first translation latency. Update installation and privacy guidance for both modes.

See the [configuration guide](../TRANSLATION.md#choose-a-translation-provider) and [offline release checks](../TRANSLATION.md).

Next, verify cache isolation across providers, models and language directions in [WIP-47](WIP-47-cache-plan-translations.md).

[Implementation plan](../TASKS.md) · [Browser workflow](../WORKFLOW.md#read-a-plan-in-russian)
