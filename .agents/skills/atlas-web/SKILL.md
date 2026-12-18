---
name: atlas-web
description: Change the embedded Atlas Panel UI, localization, dialogs, client-side navigation, or Playwright browser coverage.
---

# Change or test the embedded Atlas UI

[Türkçe](SKILL.tr.md)

Find the view in [web/js/views](../../../web/js/views/) or the shared interface in [index.html](../../../web/index.html) and [app.js](../../../web/js/app.js). Use the [engineering map](../../../docs/engineering-map.md#browser-lifecycle) to find the related HTTP endpoint.

- Keep paths and imports compatible with the embedding rules and use the existing vendored components. Check the actual HTML and static asset routes for an asset or import change.
- Use the existing localization helpers and add new keys to English and Turkish together. Test controls using accessible roles and labels where possible.
- Follow how the view is mounted and unmounted. For dialogs, asynchronous previews or navigation changes, check focus, stale responses and cleanup when the view changes. For terminal changes, check socket teardown and reconnect behavior.
- Use the existing Playwright fixture and disposable accounts. A failed request expected by a test needs the existing narrowly scoped exception with a matching assertion. Preserve the checks for unexpected errors.

Run `go test ./web` for locale and embed checks. Run the relevant browser file with `npm test -- <file>` from `e2e/`. Use the [E2E guide](../../../e2e/README.en.md) to choose between the pinned Chromium and installed Chrome. Verify desktop or narrow layouts and both languages when those behaviors change.
