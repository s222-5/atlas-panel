# CLAUDE.md — Atlas Panel proje talimatları

Bu dosya bu depoda çalışan AI/agent oturumları içindir. Adımlar arasında bağlam
kaybı yaşanmaması için güncel durumu, mimariyi ve kilitli kararları taşır.
Adım özetleri: **Step 1 = servis yönetimi**, **Step 2 = test altyapısı + depo
dosyaları**, **Step 3 = SQLite + argon2id + doküman hizası**.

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
| `cmd/atlas-panel` | `main`: `runPanel()`, `helper`, `version`; undo reverser bağlantısı |
| `internal/models` | Paylaşılan tipler (`UndoEntry`, `Session`, `ServiceUnit`, event kodları) |
| `internal/ipc` | Tipli protokol + imzalama + client/server (Unix socket) |
| `internal/services` | systemctl sarmalayıcı: `Manager.List/Show/Action`, `ValidUnitName/ValidAction/InverseAction`, `Runner` enjeksiyonu, `Register()` IPC bağlantısı |
| `internal/undo` | Geri alma motoru: `RecordServiceToggle`, `SetServiceReverser`, `Undo` (`UndoServiceToggle`) |
| `internal/server` | HTTP uçları: auth/setup/login, `root.go` (`/api/root/start|end`), `services.go` (`/api/services*`), middleware, ratelimit, TLS |
| `internal/rootmode` | Zaman sınırlı root oturumu (parola + opsiyonel TOTP, 5/15 dk lockout paylaşımı) |
| `internal/audit` | Zincirleme denetim kaydı (`LogEntry`, durum: success/failure/denied) |
| `internal/auth`, `internal/db`, `internal/config` | Parola/oturum, JSON dosya deposu (Step 3'te SQLite), YAML/`ATLAS_*` env yapılandırma |
| `web` | `//go:embed` ile UI (düz ES module + JSON locale; framework yok) |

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

### ⬜ Step 3 (doküman hizası + kalıcılık)

- [ ] argon2id (t=3, m=64MiB, p=4) — `internal/auth/crypto.go`
- [ ] SQLite (`modernc.org/sqlite`); şema: `users`, `sessions`,
      `root_sessions`, `audit_logs`, `undo_entries`, `schema_version`
- [ ] `data/db/*.json` → otomatik göç (.bak yedeği; audit zincir hash'i korunur)
- [ ] Doküman güncellemeleri: §18/§17/§4
- [ ] `atlas-panel rescue` komutu
- [ ] Undo: `UndoByAuditLog`, `UndoSince` (preview/Redo/izin denetimi)
- [ ] Final canlı smoke

## Kilitli tasarım kararları

- Durum değişikliği için **root modu zorunlu** — polkit yok; panel 403 döner.
- Girdi doğrulama hatası → **400**; helper erişilemez → **502/503**.
- **Restart geri alınamaz** (`InverseAction` → boş); undo yalnızca gerçekten
  değişen durumlar için yazılır.
- Audit kaydı **önce** yazılır; undo girişi audit ID'ye referans verir.
- Root modu süresi dolan istekler yeniden parola ister (login lockout ile
  5/15 dk paylaşılır).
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

