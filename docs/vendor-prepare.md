# Vendor hazırlığı — xterm.js + CodeMirror 6 (pinned)

[English](vendor-prepare.en.md)

Tasarım kuralı: **runtime'da indirme yok, build adımı yok** (`AGENTS.md`).
Tarayıcıda çalışacak kütüphaneler bir kez indirilip `web/vendor/` altına
commit edilir; binary'ye `//go:embed` ile gömülür.

## Kullanım

```sh
node scripts/vendor-prepare.mjs    # registry.npmjs.org'dan indirir + import map üretir
```

Araç yalnızca **hazırlık** içindir (projenin build adımı hâlâ yoktur); yalnızca
pinned sürümler değiştirildiğinde yeniden çalıştırılır. `npm` kullanılmaz — bu
makinedeki `registry.npmmirror.com` aynası güvenilmezdir (`ECONNRESET`);
araç doğrudan `registry.npmjs.org`'a `https` ile gider, sürüm/tarball
metadata'sını okur, sha256 hesaplar.

## İndirilen paketler (pinned)

| Paket | Sürüm | Nereye |
| --- | --- | --- |
| `@xterm/xterm` | 6.0.0 | `web/vendor/xterm/{xterm.mjs,xterm.css,LICENSE-xterm}` |
| `@xterm/addon-fit` | 0.11.0 | `web/vendor/xterm/addon-fit.mjs` |
| `@xterm/addon-web-links` | 0.12.0 | `web/vendor/xterm/addon-web-links.mjs` |
| `codemirror` | 6.0.2 | `web/vendor/cm/codemirror/…` |
| `@codemirror/lang-html` | 6.4.12 | `web/vendor/cm/@codemirror/lang-html/…` |
| `@codemirror/lang-javascript` | 6.2.5 | `web/vendor/cm/@codemirror/lang-javascript/…` |
| `@codemirror/lang-css` | 6.3.1 | `web/vendor/cm/@codemirror/lang-css/…` |
| `@codemirror/lang-json` | 6.0.2 | `web/vendor/cm/@codemirror/lang-json/…` |

CodeMirror kök paketlerinden sonra **transitive kapanım** registry
metadata'sından çözümlenir (7 çekirdek `@codemirror/*`, `@lezer/{common,lr,highlight,css,html,javascript,json}`, `@codemirror/streamparser`, `style-mod`, `w3c-keyname`, `crelt`, `@marijn/find-cluster-break`) — toplam ~27 paket.
Çözümlemede `^`-aralıkları için "latest" kullanılır; **çözümlenen kesin
sürümler ve tarball sha256 değerleri** `web/vendor/MANIFEST.json`'a yazılır,
böylece kurulum tekrarlanabilir.

## Çıktılar

```
web/vendor/
├── xterm/            xterm.mjs, addon-fit.mjs, addon-web-links.mjs, xterm.css, LICENSE-*
├── cm/<paket>/…      ham ESM (package/ ön eki ayıklanır; .map/.cjs/.ts arındırılır)
├── import-map.json   tarayıcı import map'i (kaynak hakikat)
└── MANIFEST.json     ad + sürüm + sha256 listesi
```

## Import map'i index.html'e gömme

Tarayıcılar `<script type="importmap" src="…">` **desteklemez**; harita
**inline** olmalıdır. `import-map.json` güncellendikten sonra içeriği
`web/index.html` içindeki `<script type="importmap">` bloğuna aynen kopyalanır
(üretimde dosya yolları `/vendor/…` prefixedir).

## Doğrulama kapıları

- `node scripts/vendor-prepare.mjs` → `OK: … packages vendored`
- import map'teki **her** yol `web/` altında mevcut olmalı
  (`web/embed_test.go` `TestImportMapTargetsExist` ile otomatik denetler)
- `go build ./... && go vet ./... && go test ./...` ve `gofmt -l .` temiz
- `node --check` tüm `web/js/**/*.js`

## Sürüm güncelleme

1. `scripts/vendor-prepare.mjs` içindeki `XTERM_PKGS` / `CM_ROOTS` sabitlerini
   güncelleyin.
2. Aracı yeniden çalıştırın; `MANIFEST.json` farkını commit'e dahil edin.
3. `import-map.json` farkını `web/index.html`'e taşıyın.
4. Doğrulama kapılarını çalıştırın.
