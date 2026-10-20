# CLAUDE.md — Atlas Panel proje talimatları

Bu dosya bu depoda çalışan AI/agent oturumları içindir. Adımlar arasında bağlam
kaybı yaşanmaması için güncel durumu, mimariyi ve kilitli kararları taşır.
Adım özetleri: **Step 1 = servis yönetimi**, **Step 2 = test altyapısı + depo
dosyaları**, **Step 3 = rescue + undo/redo API + SQLite + argon2id + doküman
hizası** (ilk üçü tamam, ikisi ağ nedeniyle bekliyor).

## Proje nedir

Atlas Panel, Linux sunucular için Go ile yazılmış web tabanlı yönetim paneli
(komutsuz yönetim: servisler, dosyalar, terminal vb. — tasarım belgesi §8).
Kaynak: `github.com/atlas-panel/atlas`, **Go 1.26** (bağımlılık yok; standart
kütüphane yeterli, Step 3'te `modernc.org/sqlite` eklenecek).

Tasarım belgesi (tek doğruluk kaynağı):
`Server Panel – Proje Tasarım Belgesi (1).md`
Önemli bölümler: §4 mimari, §7 root modu, §8.4 sunucu yönetimi, §9 denetim
kaydı, §10 geri alma, §17 yol haritası, §18 çalışma kuralı.

## Doğrulama komutları

```sh
go build ./... && go vet ./... && go test ./...
gofmt -l .        # çıktısı boş olmalı
go test -race ./...
node --check /tmp/app-check.mjs   # app.js için (web/js/app.js'i .mjs kopyala)
```

- **macOS socket kısıtı**: Unix socket'li testlerde yol 104 karakteri
  aşmamalı — `os.MkdirTemp("", "atlas-")` kullan (kalıcı `/var/folders/...`
  yolları `bind: invalid argument` verir).
- systemd olmayan ortamlarda (geliştirme macOS) systemd çağrıları
  **enjekte edilebilir `Runner`** ile test edilir; prod kodu `ExecRunner`
  kullanır ve `LC_ALL=C` zorlar.

## Mimari (§4)

İki süreç:
- **Panel** (zayıf yetkili, `internal/server`): HTTPS + API + gömülü UI.
- **Helper** (root, `cmd/atlas-panel helper` + `internal/services`): Unix
  socket üzerinden yalnızca **tipli** istekleri kabul eder, HMAC-SHA256 ile
  imzalanır (`internal/ipc`).
- Panel asla root'la doğrudan çalışmaz; isteğe `RequestMeta.RootMode` ekler.
  **Helper bağımsız olarak `req.RootMode`'u denetler** — aksiyonlarda root
  zorunlu (polkit alternatifi yok, panel 403 döner).

## Paket haritası

| Paket | Görev |
| --- | --- |
| `cmd/atlas-panel` | `main`: `runPanel()`, `helper`, `version`, `runRescue()` (kurtarma); undo reverser bağlantısı |
| `internal/models` | Paylaşılan tipler (`UndoEntry`, `Session`, `ServiceUnit`, event kodları) |
| `internal/ipc` | Tipli protokol + imzalama + client/server (Unix socket) |
| `internal/services` | systemctl sarmalayıcı: `Manager.List/Show/Action`, `ValidUnitName/ValidAction/InverseAction`, `Runner` enjeksiyonu, `Register()` IPC bağlantısı |
| `internal/undo` | Geri alma motoru: kayıt (`Record*`), yüksek seviye API (`PreviewByAuditLog`, `PreviewSince`, `UndoByAuditLog` strateji: cancel/cascade/force, `Redo`), `Actor`+izin, `ConflictError` |
| `internal/server` | HTTP uçları: auth/setup/login, `root.go` (`/api/root/start|end`), `services.go` (`/api/services*`), `audit_undo.go` (`/api/audit`, `/api/undo/preview|undo`, `/api/redo`), middleware, ratelimit, TLS |
| `internal/rootmode` | Zaman sınırlı root oturumu (parola + opsiyonel TOTP, 5/15 dk lockout paylaşımı) |
| `internal/audit` | Zincirleme denetim kaydı (`LogEntry`, durum: success/failure/denied) |
| `internal/auth`, `internal/db`, `internal/config` | Parola/oturum (argon2id PHC + PBKDF2 legacy), SQLite deposu + data-dir kilidi (`db.go` + `migrate.go`), YAML/`ATLAS_*` env yapılandırma |
| `web` | `//go:embed` ile UI (düz ES module + JSON locale; framework yok; Etkinlik/undo görünümü dahil) |

## Çalışma durumu (checkpoint)

### ✅ Step 1 TAMAM (build + vet + test + race + canlı smoke ile doğrulanmış)

- **Modeller/IPC**: `ServiceUnit`; `TypeServiceList/TypeServiceAction`,
  `ServiceList/ServiceAction Request|Response` (`Before/After/Reversible`).
- **`internal/services`**: `List` (list-units + list-unit-files birleşimi),
  `Show` (`systemctl show --property`), `Action` (before/after durumu);
  birim adı regex + `-` ile başlayan adlar reddedilir (`--now`, `-x` dahil).
- **Undo**: `RecordServiceToggle` **giriş ID'si döndürür** (sunucu `undo_id`
  olarak kullanır); yalnız start/stop/enable/disable kaydedilir (restart
  reddedilir, §10); durum gerçekten değiştiyse kaydedilir; başarısız reverser
  girişi tekrar denenebilir tutar.
- **Root modu**: `POST /api/root/start` (yeniden parola + opsiyonel TOTP,
  lockout, audit `ROOT_MODE_START/END`) ve `/api/root/end`.
- **Servis uçları**: `GET /api/services` (sadece auth), `POST
  /api/services/action` (auth + CSRF + doğrulama 400 + root yoksa 403 +
  denied audit + başarıda before/after parametreli audit + geri alınabilirse
  undo kaydı).
- **UI**: `view-services` (badge'li liste, 5 aksiyon butonu, root uyarısı),
  dashboard'da root-mode geri sayım/başlat/bitir, en+tr anahtarları,
  `web/embed_test.go` (locale paritesi + `data-i18n` + `t()` kapsaması).

### ✅ Step 2 TAMAM (gofmt + vet + test + race ile doğrulanmış)

- [x] `internal/{audit,auth,db,undo,rootmode,config}` için testler
      (`undo` Step 1'de vardı; ayrıca `ipc.LoadKey` testi eklendi)
- [x] `go test -race ./...` tam koşu temiz
- [x] README (Türkçe) + `config.example.yaml`
- [x] `.gitignore` + `git init` + ilk commit (`main`; yerel kimlik:
      Atlas Panel Dev <atlas-panel@localhost>)
- [x] `scripts/build.sh`, `scripts/install.sh` (root zorunlu, Linux-only)
- [x] systemd birimleri: `atlas-panel.service` (harden'lı, atlas-panel
      kullanıcısı), `atlas-panel-helper.service` (root, Requires+After panel;
      setgid socket dizini `/var/run/atlas-panel` install.sh ile yaratılır)

Step 2 testlerinin yakalayıp düzelttiği production hataları:

- `audit.VerifyRange` zincir ortasından başlayınca **panic + yanlış GENESIS
  karşılaştırması** → ilk girişin PrevHash'i store'daki gerçek öncüsüyle
  kontrol ediliyor; hata mesajları `trunc16` ile kısa girdiye karşı güvenli.
- Helper artık `ipc.LoadKey` (salt-okunur) kullanır: önce başlarsa anahtarı
  root olarak yaratıp zayıf yetkili paneli kilitleyemez; key yokken hata ile
  çıkar, systemd `Restart=on-failure` panel anahtarı yazana kadar dener.
- `ValidateTOTP` yapıştırılan koddaki baş/son boşlukları trim eder.

Kurulum düzeni notu: socket `/var/run/atlas-panel/atlas-panel.sock`
(setgid, root:atlas-panel 2770) — helper 0660 socket'i panel grubunu devralır;
her iki birimde de `ATLAS_SOCKET_PATH` aynı kalmalı.

### 🟡 Step 3 — bağımlılıksız çekirdek TAMAM; ağ bekleniyor

Tamamlanan (gofmt + vet + test + race ile doğrulanmış):

- [x] `atlas-panel rescue` komutu (`runRescue`, `--yes`/TTY onayı, 24 karakter
      tek seferlik parola, 10 kurtarma kodu, TOTP kapatma, oturum + aktif root
      oturumu sonlandırma, `RECOVERY_RESET` audit girdisi; test:
      `cmd/atlas-panel/rescue_test.go`)
- [x] Data-dir kilidi (`internal/db/lock.go`): `data/panel.lock` üzerinde
      non-blocking exclusive flock; panel yaşam boyu, rescue işlem boyunca
      tutar — panel çalışırken rescue reddedilir, ikinci panel örneği
      imkânsız (test: `internal/db/lock_test.go`,
      `TestRunRescueRefusesWhilePanelRunning`)
- [x] Undo yüksek seviye API: `Actor`/izin (`ErrForbidden`), `ConflictError`,
      `PreviewByAuditLog`, `PreviewSince`, `UndoByAuditLog` (strateji
      cancel/cascade/force), `Redo`; `db.Store`'a `DeleteUserSessions`,
      `GetAuditLogByID`, `GetUndoEntryByAuditLog`, `MarkRedone`
      (test: `internal/undo/engine_api_test.go`)
- [x] HTTP uçları (`internal/server/audit_undo.go`): `GET /api/audit`
      (superuser her şeyi, normal kullanıcı yalnız kendi izini), `POST
      /api/undo/preview`, `POST /api/undo`, `POST /api/redo`; çakışıksa **409
      + conflict gövdesi**, servis toggle'da aktif root oturumu kapısı **403**
      (test: `internal/server/audit_undo_test.go`)
- [x] Dokümanlar: tasarım belgesi §17 güncelleme notu, README (rescue +
      yeni uçlar), bu dosya
- [x] UI (P2): Etkinlik görünümü (`GET /api/audit`, sayfalama, satır bazlı
      Geri al/Yinele), geri alma onay diyaloğu (`/api/undo/preview` →
      çakışma stratejisi cancel/cascade/force, `root_required` uyarısı,
      409/403 yansıması), servis aksiyonu sonrası hızlı geri alma bardı;
      servis yanıtına `audit_id` eklendi (`services.go`,
      `services_flow_test.go`); en+tr parite anahtarları — `node --check` +
      `go test ./web/` ile doğrulandı

### ✅ Step A–D — ağ adımları tamam (tek commit öncesi son kontrol: H)

- [x] A: `go get golang.org/x/crypto@v0.58.0 modernc.org/sqlite@v1.60.1` +
      `go mod tidy` (go.mod + go.sum; kararsız ağda cache-tabanlı retry)
- [x] B: argon2id (t=3, m=64MiB, p=4) PHC formatında —
      `internal/auth/crypto.go` (`HashPasswordArgon2id`, PHC parse/verify,
      `NeedsRehash`); resmi argon2 referans vektörleriyle KAT testi
      (`crypto_test.go`); `CreateSuperuser` + `rescue` artık argon2id
      yazıyor; PBKDF2 hash'leri login'de sessizce yükseltiliyor
      (`auth_login.go` rehash-on-login, test:
      `TestLoginRehashesLegacyHash`); timing-equalizer dummy hash argon2id
- [x] C: SQLite store (`modernc.org/sqlite`, CGO yok) — aynı imzalar:
      `internal/db/{db,schema,users,sessions,audits,undo,snippets}.go`;
      şema `docs/sqlite-schema.sql`; zamanlar sabit-genişlik UTC RFC3339
      (sözlüksel karşılaştırma kronolojik); mevcut `db_test.go` aynen geçiyor
- [x] D: `data/db/*.json` → SQLite otomatik göç (`migrate.go`,
      `migration.go`, `chain.go`; tetikleyici `schema_version` + JSON
      varlığı; `.bak.<RFC3339>` yedeği; tek transaction; zincir
      aynen taşınır + commit öncesi satır-sayı/zincir doğrulaması; blob
      envanteri; idempotent — `schema_version`; test:
      `migrate_test.go`: taze kurulum damgası, tam kopya, bozuk JSON
      reddi + düzelt-tekrar-dene, kurcalanmış zincir reddi)
- [x] H: canlı smoke — `rescue --yes` eski PBKDF2 anlık görüntüsü üzerinde
      göçü doğruladı (schema_version=1, `.bak` dosyaları, 2 girişli zincir
      aynen + RECOVERY_RESET eklendi=3); rescue parolası argon2id yazıyor;
      gerçek PBKDF2 girişi panelde login ile argon2id'e yükseldi (session
      oluştu, yeni login `success`); `rescue` çalışan panel varken kilit
      reddini veriyor; doküman son hizası (README/CLAUDE.md SQLite +
      argon2id notları), tek commit

### ✅ Vendor + kabuk onarımı — 20 Eki (frontend P2 devam)

- [x] `web/index.html` bozuk kayıt **onarıldı** ve design-pack kabuğuna göre
      yeniden yazıldı: sidebar (dashboard/files/terminal/services/activity/
      accounts), topbar (`#page-title`, `#btn-theme`, `#tp-root-pill`,
      `#btn-root-toggle`, `#btn-logout`), `<main>` + **`#view-container`**
      (router'ın mount noktası — önce yoktu, UI ölüydü), bottom bar (compact),
      root banner + root/undo modalları, inline **import map** + `xterm.css`.
- [x] Vendor (build adımı yok, runtime indirme yok): `scripts/vendor-prepare.mjs`
      `registry.npmjs.org`'dan indirdi — `@xterm/xterm` **6.0.0** (ESM `.mjs`),
      `@xterm/addon-fit` 0.11.0, `@xterm/addon-web-links` 0.12.0, `codemirror`
      **6.0.2** + `@codemirror/lang-{html,javascript,css,json}` ve transitive
      kapanım (toplam **27 paket**, ~3 MB, `.map/.cjs/.ts` arındırılmış) →
      `web/vendor/{xterm,cm}` + `import-map.json` + `MANIFEST.json` (sha256).
      Doküman: `docs/vendor-prepare.md`. Not: npm `npmmirror` aynası bozuk
      (ECONNRESET) — araç doğrudan `registry.npmjs.org` kullanır.
- [x] Go entegrasyonu: `web/embed.go` `//go:embed … vendor`;
      `internal/server/server.go` statik ön ek listesine `vendor` eklendi
      (yoksa `/vendor/*` 404).
- [x] `views/terminal.js`: gerçek `Terminal` + `FitAddon` + `WebLinksAddon`
      (tema renkleri `--tmb/--tmt/--tmg`); PTY backend'i (`internal/terminal`
      hâlâ boş) olmadığı için "bağlantısız konsol" durumu.
      `views/files.js`: CodeMirror 6 smoke (`basicSetup` + `lang-html`,
      CSS-değişken temasi) — dosya backend'i (`internal/filemanager`) yok.
- [x] `web/embed_test.go`: vendor dosya varlık listesi +
      **`TestImportMapTargetsExist`** (import map ↔ embed FS ↔ index.html
      inline senkronu); yeni locale anahtarları `files.backendPending`,
      `terminal.backendPending` (en+tr).
- [x] Doğrulama: `gofmt`/`vet`/`build` temiz, `go test ./...` tamamen geçti,
      `node --check` tüm JS; **canlı smoke**: panel temp dizinde, tüm
      `/vendor/...` yolları **200**, index `view-container` + import map
      içeriyor.

### Göç algoritması (D için hazır tarif — uygulayıcı notu)

`migrate.go` içinde, `db.Init` SQLite deposuna taşındığında otomatik çalışır;
hem panel hem rescue aynı yolu kullanır (data-dir kilidi zaten iki süreci
dışlar). Adımlar:

1. **Tetikleme**: `data/atlas.db` yoksa/var ama `schema_version` boşsa **ve**
   `data/db/users.json` (veya başka koleksiyon dosyası) varsa göç yap; ikisi
   de yoksa tamamen yeni kurulum (tablo oluştur, `schema_version = 1`); sadece
   db varsa atla.
2. **Yedek**: göçten önce her `data/db/*.json` → aynı dizine
   `*.json.bak.<RFC3339>` kopyalanır (ham dosyalar commit'e kadar asla
   silinmez/değiştirilmez).
3. **Tek transaction**: `BEGIN IMMEDIATE` → `docs/sqlite-schema.sql`
   şemasını uygula → sırayla içe aktar: `users`, `sessions`,
   `root_sessions`, `undo_entries`, `audit_logs`, `snippets` →
   `schema_version = 1` INSERT → `COMMIT`. Hata → `ROLLBACK`, JSON dosyalar
   olduğu gibi kalır, yeniden denenir (idempotent).
4. **Kopyalama kuralları**: alanlar birebir taşınır; `[]string`/`map[string]string`
   alanlar JSON olarak yazılır; `time.Time` RFC3339Nano UTC; bool → 0/1.
   `audit_logs.seq/prev_hash/hash` **aynen** kopyalanır — zincir asla yeniden
   hesaplanmaz; `auditSeq = MAX(seq)` geri yüklenir.
5. **Doğrulama**: commit öncesi satır sayıları JSON uzunluklarıyla
   karşılaştırılır; `audit_logs` için zincir doğrulaması (`VerifyRange`
   mantığı) çalıştırılır; uyuşmazlık → rollback + net hata.
6. **Sonrası**: başarılı göçte JSON dosyaları `.bak.<ts>` ile kalır (bir sonraki
   açılışta silinmez; admin siler). Blob içeriği `data/undo/` layout'unda
   aynen kalır; `blobs` tablosu dizin taramasıyla doldurulur.
7. **Rollback planı**: SQLite bozulursa `.bak.<ts>` dosyaları `data/db/`'e
   geri kopyalanıp binary eski sürüme düşürülebilir (audit zinciri korunur).

## Kilitli tasarım kararları

- Durum değişikliği için **root modu zorunlu** — polkit yok; panel 403 döner.
- Girdi doğrulama hatası → **400**; helper erişilemez → **502/503**.
- **Restart geri alınamaz** (`InverseAction` → boş); undo yalnızca gerçekten
  değişen durumlar için yazılır.
- Audit kaydı **önce** yazılır; undo girişi audit ID'ye referans verir.
- Undo API sözleşmesi: çakışma → **409 + `conflict` gövdesi** (zaten
  geri alınmışsa da 409); izin yok → **403** (`denied` audit girdisiyle);
  servis toggle undo/redo'su **aktif root oturumu** ister (403). Stratejiler:
  cancel (varsayılan), cascade (sonraki entry'ler önce), force (üzerine yaz).
- Redo kapsamı bilinçli kısıtlı: `service_toggle`, `file_create`
  (after-blob), `file_delete`, `file_rename`; `modify`/`chmod`/`chown`
  `ErrRedoUnsupported` → **400** (modify geri alınamaz çünkü yeni içerik
  bilinmiyor).
- Root modu süresi dolan istekler yeniden parola ister (login lockout ile
  5/15 dk paylaşılır).
- **Data-dir kilidi**: `data/panel.lock` exclusive flock — panel yaşam boyu,
  rescue işlem boyunca tutar. Panel çalışırken rescue reddedilir; ikinci panel
  örneği açılmaz. Gerekçe: iki süreç aynı depoya (`data/atlas.db`) yazar;
  eşzamanlı iki yazıcı birbirinin değişikliklerini siler (oturum iadesi,
  audit kaybı, eski parola hash'i).
- UI framework'süz: düz ES module, `data-i18n` + `t(key, fallback)`; **en↔tr
  anahtar paritesi zorunlu** (`web/embed_test.go` bunu korur — yeni anahtar
  ekle iki dile de).
- Kod yorumları İngilizce; kullanıcıyla Türkçe iletişim.

## Kodlama kuralları

- HTTP hataları: `writeError(w, sabitKod, "mesaj")`; mesajlar İngilizce.
- Her durum değişiminde `s.auditLog(r, audit.LogEntry{...})` — durum
  `success`/`failure`/`denied`.
- HTTP uçları `s.withAuth(s.csrf(...))` sarmalayıcılarıyla sarılır.
- UI'da yeni metin `web/locales/en.json` **ve** `tr.json`'a eklenir; test
  `t(key, fallback)` çağrılarını da tarar.
- `gofmt` temiz; `go vet` temiz; commit öncesi `go test ./...` zorunlu.

## Ortam notları (bu makine)

- Geliştirme macOS: systemd/`systemctl` yok → canlı smoke'ta servis uçları
  helper yokken **503** döner (beklenen); tam sistem doğrulaması Linux'ta.
- Panelli smoke test: `ATLAS_DATA_DIR`/`ATLAS_SOCKET_PATH`/`ATLAS_LISTEN_ADDR`
  env ile geçici dizinde çalıştır; ilk kurulum tek kullanımlık token stdout'a
  basılır; API'ler `-k` (self-signed TLS) ile.

