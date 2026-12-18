# Prepare pinned xterm.js and CodeMirror 6 dependencies

[Türkçe](vendor-prepare.md)

The browser needs no runtime downloads or frontend build. Commit assets under `web/vendor/` for Go to embed with `//go:embed`.

## Usage

```sh
node scripts/vendor-prepare.mjs
```

Run only when changing pins. The script queries registry.npmjs.org over HTTPS for versions and tarballs and computes SHA-256 directly. It avoids npm mirror configuration after ECONNRESET errors with registry.npmmirror.com.

## Pinned downloads

| Package | Version | Destination |
| --- | --- | --- |
| `@xterm/xterm` | 6.0.0 | `web/vendor/xterm/{xterm.mjs,xterm.css,LICENSE-xterm}` |
| `@xterm/addon-fit` | 0.11.0 | `web/vendor/xterm/addon-fit.mjs` |
| `@xterm/addon-web-links` | 0.12.0 | `web/vendor/xterm/addon-web-links.mjs` |
| `codemirror` | 6.0.2 | `web/vendor/cm/codemirror/…` |
| `@codemirror/lang-html` | 6.4.12 | `web/vendor/cm/@codemirror/lang-html/…` |
| `@codemirror/lang-javascript` | 6.2.5 | `web/vendor/cm/@codemirror/lang-javascript/…` |
| `@codemirror/lang-css` | 6.3.1 | `web/vendor/cm/@codemirror/lang-css/…` |
| `@codemirror/lang-json` | 6.0.2 | `web/vendor/cm/@codemirror/lang-json/…` |

Registry metadata resolves about 27 packages including seven core @codemirror modules, @lezer/{common,lr,highlight,css,html,javascript,json}, @codemirror/streamparser, style-mod, w3c-keyname, crelt and @marijn/find-cluster-break. Caret ranges use the latest resolution. Review exact versions and tarball SHA-256 values in `web/vendor/MANIFEST.json`.

## Outputs and import map

- `web/vendor/xterm/` contains xterm.mjs, addon-fit.mjs, addon-web-links.mjs, xterm.css and license files.
- `web/vendor/cm/<package>/` contains raw ESM without the package/ prefix, .map, .cjs or .ts files.
- Copy `web/vendor/import-map.json` verbatim into the inline `<script type="importmap">` block of `web/index.html`. Use /vendor/ paths. Browsers require inline import maps here.

## Checks and updates

1. Edit XTERM_PKGS or CM_ROOTS in `scripts/vendor-prepare.mjs`, rerun the script and expect `OK: … packages vendored`.
2. Commit the manifest changes and synchronize the inline map. TestImportMapTargetsExist in web/embed_test.go checks that all targets exist under web/.
3. Run `go build ./... && go vet ./... && go test ./...`, check `gofmt -l .` for unexpected output and run `node --check` on all web/js modules.
