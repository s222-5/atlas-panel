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
| Step 3 | SQLite + argon2id + doküman hizası | ⬜ planlandı |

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

## API özeti (Step 1 uçları)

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
| `POST` | `/api/services/action` | start/stop/restart/enable/disable (auth + CSRF + root) |

Hata kodları: **400** doğrulama, **401** auth, **403** root modu yok,
**429** rate-limit, **502/503** helper erişilemez. Her durum değişikliği
zincirleme denetim kaydına (`audit`) yazılır; geri alınabilir aksiyonlar
`undo_id` döner.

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

Kapsam: `internal/ipc` (imzalama, socket, LoadKey), `internal/services`
(systemctl sarmalayıcı, enjekte edilen Runner ile), `internal/undo`,
`internal/audit` (zincir + bozulma tespiti), `internal/auth` (PBKDF2, TOTP,
oturum, kurulum), `internal/db` (JSON deposu, kalıcılık, eşzamanlılık),
`internal/rootmode`, `internal/config`, `internal/server` (uç akışları),
`web` (locale paritesi). macOS'ta systemd yoktur — servis çağrıları
testlerde enjekte edilen `Runner` ile sahtelenir.

## Proje yapısı

```
cmd/atlas-panel/        tek binary: panel, helper, version
internal/
  config/  YAML + ATLAS_* env yapılandırma
  models/  paylaşılan tipler (UndoEntry, ServiceUnit, event kodları…)
  db/      JSON dosya deposu (Step 3: SQLite)
  auth/    PBKDF2 parola, TOTP, oturum, ilk kurulum
  audit/   zincirleme, değiştirilemez denetim kaydı + doğrulayıcı
  rootmode/ süre sınırlı root oturumu
  ipc/     Unix socket protokolü + HMAC-SHA256 imzalama
  services/ systemctl sarmalayıcı (Runner enjeksiyonu)
  undo/    geri alma motoru + blob deposu
  server/  HTTP uçları, middleware, TLS
web/       gömülü UI (//go:embed, framework'süz ES module, en+tr)
scripts/   build.sh, install.sh
systemd/   atlas-panel.service, atlas-panel-helper.service
```

## Tasarım belgesi

Tek doğruluk kaynağı: `Server Panel – Proje Tasarım Belgesi (1).md`
(mimari §4, root modu §7, servis yönetimi §8.4, denetim §9, geri alma §10,
yol haritası §17). Depo içi çalışma kuralları ve checkpoint'ler:
`CLAUDE.md`.

