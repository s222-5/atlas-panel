# Atlas Panel

Linux sunucular için Go ile yazılmış, web tabanlı yönetim paneli. Komutsuz
(sc güdümlü) yönetim hedefiyle tasarlandı: servis yönetimi, dosya yönetimi,
terminal, kuyruk/job'lar ve geri alma (undo) motoru — tasarım belgesi §8.

Kaynak modül: `github.com/atlas-panel/atlas` — **bağımlılık yok** (Go standart
kütüphanesi; Step 3'te `modernc.org/sqlite` eklenecek). Tek dağıtılan dosya:
`atlas-panel` (panel + helper aynı binary, alt komutlarla).

## Mevcut durum

| Aşama | Kapsam | Durum |
| --- | --- | --- |
| Step 1 | Servis yönetimi (root modu, IPC, panel API/UI) | ✅ tamamlandı |
| Step 2 | Test altyapısı + depo dosyaları (README, scriptler, systemd) | ✅ tamamlandı |
| Step 3 | rescue + undo/redo API + SQLite + argon2id + doküman hizası | 🟡 devam — rescue/undo/redo/dokümanlar tamam; SQLite + argon2id bekliyor |

Ayrıntılı yol haritası: `Server Panel – Proje Tasarım Belgesi (1).md` §17.

## Mimari (§4) — iki süreç

```
  Tarayıcı (HTTPS)
        │
  ┌─────▼──────────────────────────┐
  │ atlas-panel  (zayıf yetkili)   │  internal/server
  │  API + gömülü UI + oturum      │  kullanıcı: atlas-panel
  └─────┬──────────────────────────┘
        │ Unix socket — tipli, HMAC-SHA256 imzalı istekler (internal/ipc)
  ┌─────▼──────────────────────────┐
  │ atlas-panel helper (root)      │  cmd/atlas-panel helper
  │  yalnızca systemctl sarmalayıcı│  internal/services
  └────────────────────────────────┘
```

- Panel **asla root ile çalışmaz**; durum değişikliği isteklerine
  `RequestMeta.RootMode` ekler ve **root modu** (süre sınırlı, parola +
  opsiyonel TOTP ile yeniden doğrulama) ister.
- Helper isteği **bağımsız** olarak denetler: `req.RootMode` yoksa aksiyon
  reddedilir (polkit alternatifi yok; panel bunu 403 olarak döner).
- IPC imzası `data/ipc.key` içindedir; anahtarı **panel yaratır**, helper
  yalnızca okur (helper önce başlasa bile dosya root'una geçmez).

## Gereksinimler

- **Derleme**: Go 1.26+
- **Kurulum/çalıştırma**: Linux + systemd (geliştirme: macOS'ta da çalışır;
  systemd/servis uçları test ortamında stub'lanır)

## Hızlı başlangıç (geliştirme)

```sh
scripts/build.sh          # → dist/atlas-panel (+ sürüm yazdırır)
go vet ./... && go test ./...   # doğrulama (gofmt -l . boş olmalı)

# Paneli geçici dizinde çalıştır (self-signed TLS):
ATLAS_DATA_DIR=/tmp/atlas-dev \
ATLAS_SOCKET_PATH=/tmp/atlas-dev/atlas-panel.sock \
ATLAS_LISTEN_ADDR=127.0.0.1:2024 \
./dist/atlas-panel
```

İlk çalıştırmada terminalde **tek kullanımlık kurulum token'ı** basılır
(6 kelimelik). Tarayıcıdan `https://127.0.0.1:2024` adresini açıp token +
parola + dil ile ilk süper kullanıcıyı oluşturun.

Helper'ı (opsiyonel, servis uçları için gerekli) ayrı bir terminalde aynı
env ile `./dist/atlas-panel helper` olarak çalıştırın; önce panelin `ipc.key`
yaratmasını bekler, yoksa hata ile çıkıp yeniden denenir.

## Kurtarma (superuser parolası unutulursa)

Erişimi kaybetmiş superuser'ın parolasını **sunucunun kendisinde** yenileyin
(UI yok):

```sh
sudo systemctl stop atlas-panel   # önce paneli durdurun
sudo atlas-panel rescue           # TTY'de "RESET" yazmanızı ister
sudo atlas-panel rescue --yes     # betik/otomasyon için
sudo systemctl start atlas-panel  # kurtarmadan sonra başlatın
```

Panel çalışırken bu komut **çalışmayı reddeder**: panel ve rescue aynı
depolamaya (`data/atlas.db`, eski kurulumlarda `data/db/*.json`) yazdığı için
iki yazar birbirinin değişikliklerini silebilir (yeni parola görünmez, iptal
edilen oturumlar geri gelir). Panel ve rescue, `data/panel.lock` üzerindeki
münhasır kilit sayesinde birbirini bekler (kilit süreç ölünce otomatik açılır;
kilitli ikinci panel örneği de imkânsızdır).

Komut şunları yapar: 24 karakterlik tek seferlik parola üretir (terminalde
**bir kez** basılır), TOTP'yi kapatır, kullanıcının tüm oturumlarını ve aktif
root oturumunu sonlandırır, 10 yeni kurtarma kodu üretir ve `RECOVERY_RESET`
denetim kaydını düşer. İlk girişten sonra parolanızı ve TOTP'yi yeniden
belirleyin.

## Geri alma (undo/redo) ve denetim kaydı

Her durum değişimi zincirleme denetim kaydına yazılır; geri alınabilir
aksiyonlar `undo_id` + `audit_id` döner.

UI'da **Etkinlik** (Activity) görünümü denetim izini sayfalı listeler;
satırdaki **Geri al** düğüsü önizlemeyi açar (çakışma varsa strateji seçimi:
iptal / yeni değişiklikleri de geri al / zorla), kök oturumu gerekiyorsa
uyarı gösterir ve **409**/**403** sunucu mesajını yansıtır. Başarılı geri
alımdan sonra satır **Yinele** (Redo) düğüsüne döner. Servis listesinde geri
alınabilir bir aksiyondan sonra alt barda hızlı **Geri al** belirir (servis
undo'su aktif root oturumu ister). API'den:

- `POST /api/undo/preview` — geri almadan önce ne olacağını gösterir:
  çakışıyorsa `conflict` (409 yerine önizlemede `conflict_type`), servis
  toggle'sa `root_required` (aktif root oturumu gerekir), yeniden
  uygulanabilirse `redoable`.
- `POST /api/undo` — onaylı geri alma. `strategy`: `cancel` (varsayılan;
  çakışma varsa hiçbir şey yapmadan **409** döner), `cascade` (çakışan sonraki
  işlemleri önce geri alır, kronolojik ters sırada), `force` (dosyayı
  üzerine yazarak geri alır). Servis toggle undo'su **aktif root oturumu**
  gerektirir (yoksa **403**). İzin yoksa **403** ve `denied` denetim kaydı.
- `POST /api/redo` — geri alınmış işlemi yeniden uygular. Kapsam: servis
  aç/kapa, dosya oluştur/sil/yeniden adlandır; değiştirme (modify) ve
  izin/ownership işlemleri **400** (`unsupported`) döner.

## Yapılandırma

`config.yaml` (bkz. `config.example.yaml`) veya `ATLAS_*` ortam değişkenleri
(ortam değişkenleri **üzerine yazar**):

| Ortam değişkeni | Anahtar | Varsayılan |
| --- | --- | --- |
| `ATLAS_LISTEN_ADDR` | `listen_addr` | `:2024` |
| `ATLAS_TLS_CERT` / `ATLAS_TLS_KEY` | `tls_cert_file` / `tls_key_file` | boş → self-signed |
| `ATLAS_DATA_DIR` | `data_dir` | `/var/lib/atlas-panel` (Linux) |
| `ATLAS_SOCKET_PATH` | `socket_path` | `/var/run/atlas-panel.sock` |
| `ATLAS_SESSION_LIFETIME` | `session_lifetime` | `12h` |
| `ATLAS_INACTIVITY_TIMEOUT` | `inactivity_timeout` | `30m` |
| `ATLAS_ROOT_MODE_DURATION` | `root_mode_default_duration` | `10m` |
| `ATLAS_UNDO_RETENTION_DAYS` | `undo_retention_days` | `7` |
| `ATLAS_UNDO_MAX_SIZE` | `undo_max_size_bytes` | `5368709120` (5 GB) |
| `ATLAS_LOG_LEVEL` | `log_level` | `info` |
| `ATLAS_LANGUAGE` | `language` | `en` |

## API özeti

| Metot | Uç | Açıklama |
| --- | --- | --- |
| `GET` | `/api/health` | Sağlam kontrolü (auth gerektirmez) |
| `GET` | `/api/setup/status` | Kurulum durumu (auth gerektirmez) |
| `POST` | `/api/setup/token` | Tek kullanımlık token doğrulama (ilk kurulum) |
| `POST` | `/api/setup/complete` | İlk süper kullanıcıyı oluşturur |
| `POST` | `/api/login` / `/api/logout` | Oturum aç/kapat (parola + TOTP) |
| `GET` | `/api/me` | Mevcut oturum/kullanıcı |
| `POST` | `/api/root/start` | Root modu başlat (yeniden parola + TOTP, lockout) |
| `POST` | `/api/root/end` | Root modu bitir |
| `GET` | `/api/services` | Servis listesi (auth) |
| `POST` | `/api/services/action` | start/stop/restart/enable/disable (auth + CSRF + root); yanıt: `before`, `after`, `reversible`, `undo_id`, `audit_id` |
| `GET` | `/api/audit` | Denetim kaydı listesi (superuser: tümü; normal kullanıcı: yalnız kendi kayıtları; filtre: `event_code`, `user_id`, `target`, `status`, `start`/`end`, sayfalama) |
| `POST` | `/api/undo/preview` | Geri alma önizlemesi (çakışma, `root_required`, `redoable`) |
| `POST` | `/api/undo` | Onaylı geri alma (`strategy`: cancel/cascade/force; auth + CSRF) |
| `POST` | `/api/redo` | Geri alınmış işlemi yeniden uygular (auth + CSRF) |

Hata kodları: **400** doğrulama (ve desteklenmeyen redo), **401** auth,
**403** root modu yok / izin yok, **409** geri alma çakışması ya da zaten
geri alınmış/işlenmiş işlem, **429** rate-limit, **502/503** helper
erişilemez. Her durum değişikliği zincirleme denetim kaydına (`audit`)
yazılır; geri alınabilir aksiyonlar `undo_id` + `audit_id` döner.

## Üretim kurulumu (Linux + systemd)

```sh
sudo scripts/install.sh
```

Script şunları yapar: binary derler ve `/usr/local/bin/atlas-panel`'e
kurar; `atlas-panel` sistem kullanıcısını oluşturur; dizinleri hazırlar
(veri: `/var/lib/atlas-panel`, yapılandırma: `/etc/atlas-panel`, socket:
`/var/run/atlas-panel` — **setgid**; root helper'ın 0660 socket'i panel
grubunu devralır); örnek config'i (varsa ezmeden) kurar;
`atlas-panel.service` + `atlas-panel-helper.service` birimlerini
kurup etkinleştirir.

```sh
systemctl status atlas-panel atlas-panel-helper
journalctl -u atlas-panel -f          # ilk kurulum token'ı burada
systemctl restart atlas-panel         # helper da yeniden başlar (Requires)
```

Başlangıç sırası: panel önce `ipc.key`'i yaratır; helper anahtar yokken
hata ile çıkar, systemd `Restart=on-failure` ile tekrar dener. Socket
yolunu değiştirmek isterseniz **her iki** birimin `ATLAS_SOCKET_PATH`
değerini birlikte güncelleyin (örneğin setgid dizin korunmalı).

Elle kaldırma: `systemctl disable --now atlas-panel atlas-panel-helper`,
birim dosyalarını silin, `rm -rf /usr/local/bin/atlas-panel`.

## Testler

```sh
go build ./... && go vet ./... && go test ./...
gofmt -l .            # çıktısı boş olmalı
go test -race ./...   # yarış denetimi
```

Kapsam: `cmd/atlas-panel` (CLI ve kurtarma; çalışan panel kilidi reddi),
`internal/ipc` (imzalama, socket,
LoadKey), `internal/services` (systemctl sarmalayıcı, enjekte edilen Runner
ile), `internal/undo` (motor + yüksek seviye preview/undo/redo API),
`internal/audit` (zincir + bozulma tespiti), `internal/auth` (argon2id +
PBKDF2 legacy, TOTP, oturum, kurulum), `internal/db` (SQLite deposu + tek
seferlik JSON göçü, kalıcılık, eşzamanlılık, data-dir kilidi), `internal/rootmode`, `internal/config`, `internal/server`
(uç akışları + denetim/geri alma uçları), `web` (locale paritesi + `data-i18n`
/ `t()` kapsaması). macOS'ta systemd yoktur —
servis çağrıları testlerde enjekte edilen `Runner` ile sahtelenir.

## Proje yapısı

```
cmd/atlas-panel/        tek binary: panel, helper, version, rescue
internal/
  config/  YAML + ATLAS_* env yapılandırma
  models/  paylaşılan tipler (UndoEntry, ServiceUnit, event kodları…)
  db/      SQLite deposu + data-dir kilidi (tek seferlik JSON göçü: migrate.go)
  auth/    argon2id parola (PBKDF2 legacy ile geriye uyumlu), TOTP, oturum, ilk kurulum
  audit/   zincirleme, değiştirilemez denetim kaydı + doğrulayıcı
  rootmode/ süre sınırlı root oturumu
  ipc/     Unix socket protokolü + HMAC-SHA256 imzalama
  services/ systemctl sarmalayıcı (Runner enjeksiyonu)
  undo/    geri alma motoru + blob deposu + preview/undo/redo API
  server/  HTTP uçları, middleware, TLS
web/       gömülü UI (//go:embed, framework'süz ES module, en+tr)
docs/      sqlite-schema.sql (Step 3-C şema referansı)
scripts/   build.sh, install.sh
systemd/   atlas-panel.service, atlas-panel-helper.service
```

## Tasarım belgesi

Tek doğruluk kaynağı: `Server Panel – Proje Tasarım Belgesi (1).md`
(mimari §4, root modu §7, servis yönetimi §8.4, denetim §9, geri alma §10,
yol haritası §17). Depo içi çalışma kuralları ve checkpoint'ler:
`CLAUDE.md`.

