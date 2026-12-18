# Third-party notices

[Türkçe](THIRD_PARTY_NOTICES.tr.md)

Atlas includes third-party source and browser assets. Their original copyright and license terms continue to apply. Preserve those notices when redistributing source or bundled builds. Atlas's first-party [MIT license](LICENSE) does not replace any upstream license text or copyright notice.

| Component | Version inventory | License locations |
| --- | --- | --- |
| Go dependencies | [go.mod](go.mod), [vendor/modules.txt](vendor/modules.txt) | Each dependency's `LICENSE` and any other notices under [vendor/](vendor/) |
| CodeMirror, Lezer and browser helpers | [Browser manifest](web/vendor/MANIFEST.json) | Package `LICENSE` files under [web/vendor/cm/](web/vendor/cm/) |
| xterm.js | [Browser manifest](web/vendor/MANIFEST.json) | [xterm](web/vendor/xterm/LICENSE-xterm), [fit addon](web/vendor/xterm/LICENSE-addon-fit), [web-links addon](web/vendor/xterm/LICENSE-addon-web-links) |

The vendoring workflow is documented in [vendor preparation](docs/vendor-prepare.en.md). When updating dependencies, review their package contents and retain required notices. A first-party license decision must not be used to replace upstream terms.
