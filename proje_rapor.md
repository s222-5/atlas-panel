# Atlas Panel — Proje İnceleme Raporu

Tarih: 25 Ekim 2026  
Proje: atlas-panel  
Dil: Türkçe

---

## 1. Projeye Genel Bakış

**Atlas Panel**, Linux sunucular için Go ile yazılmış, web tabanlı, komutsuz yönetim panelidir. Tek dağıtılabilir binary (`atlas-panel`) olarak sunulur. İki süreçten oluşur:

| Süreç | Yetki | Görev |
|-------|-------|-------|
| **Panel** | Zayıf (atlas-panel kullanıcısı) | HTTPS API, gömülü UI, oturum/auth, SQLite, dosya sunumu |
| **Helper** | Root | Unix socket üzerinden sadece **tipli ve imzalı** (HMAC-SHA256) istekleri çalıştırır |

İki süreç arasında `internal/ipc` protokolü kullanılır. Panel asla root ile doğrudan çalışmaz; durum değişikliklerinde `RequestMeta.RootMode` bayrağı ile root modu istenir ve helper bu bayrağı bağımsız olarak doğrular.

**Teknoloji yığını:** Go 1.26+, SQLite (modernc.org/sqlite), Vanilla JS ES modülleri (derleme adımı yok), xterm.js, CodeMirror 6, CSS custom properties (`.lt` / `.dk`).

**Diller:** en + tr (anahtar paritesi zorunlu, `web/embed_test.go` ile korumalı).

---

## 2. Çalışma Mantığı (Aşama Aşama)

### 2.1 Başlatma Akışı (`cmd/atlas-panel/main.go`)
1. `config.Load()` — YAML + `ATLAS_*` env değişkenlerinden konfigürasyon
2. `db.AcquireDataDirLock()` — `data/panel.lock` exclusive flock (ikinci panel/rescue çakışmasını engeller)
3. `db.Init()` — SQLite başlatma (JSON→SQLite tek seferlik göç `migrateIfNeeded()` ile etkin)
4. `ipc.LoadOrCreateKey()` — `data/ipc.key` oluşturma (panel yazar, helper sadece okur)
5. HTTPS sunucusu self-signed TLS ile başlar
6. İlk kurulum yapılmamışsa tek kullanımlık token stdout'a yazılır

### 2.2 Kimlik Doğrulama ve Oturum (`internal/auth/`, `internal/server/auth_*.go`)
- **Kurulum:** `POST /api/setup` — tek kullanımlık token + kullanıcı adı (min 3) + şifre (min 12) → superuser
- **Giriş:** `POST /api/login` — argon2id PHC veya PBKDF2 legacy hash + opsiyonel TOTP
- **Rate limiting:** IP+kullanıcı bazlı, 5 hata / 15 dk kilitlenme (`loginLimiter`, bellekte)
- **Zamanlama karşı koruma:** Bilinmeyen kullanıcılar için `dummyHash` ile gerçek şifre doğrulamasıyla eş zamanlama
- **Oturum:** HttpOnly, Secure, SameSite=Strict çerezler (`atlas_session`, `atlas_csrf`); CSRF double-submit pattern
- **Root modu (sudo benzeri):** `POST /api/root/start` — şifre + opsiyonel TOTP, zaman sınırlı (varsayılan 10 dk), `POST /api/root/end` ile erken sonlandırma

### 2.3 Servis Yönetimi (`internal/services/`, `internal/server/services.go`)
- `GET /api/services` — systemd unit listesi (root modu gerektirmez)
- `POST /api/services/action` — start/stop/restart/enable/disable (aktif root modu **gerekli**)
- Helper: `systemctl show` (before) → `systemctl <action>` → `systemctl show` (after)
- Sadece gerçekten değişen durumlar kaydedilir; restart geri alınamaz (`InverseAction` → boş)
- Undo kaydı: audit giriş ID'si referans alınır, `undo_id` döner

### 2.4 Denetim Kaydı (Audit) (`internal/audit/`)
- Her durum değişikliği **önce** audit kaydına yazılır: `success` / `failure` / `denied`
- Zincirleme, değiştirilemez: `hash = SHA256(prev_hash \| seq \| unix_ts \| userID \| username \| rootMode \| eventCode \| sorted_params \| target \| status \| ip)`
- İlk giriş `GENESIS` prev_hash ile başlar
- `VerifyRange` ile zincir bütünlüğü doğrulanabilir (ancak bunu sunan HTTP endpoint'i yok)

### 2.5 Geri Alma / Yinele (Undo/Redo) (`internal/undo/`)
- **BlobStore:** Dosya içeriği SHA-256 ile içerik adreslenmiş depolama (`data/undo/objects/xx/yyyy`), deduplication
- **Engine:** `RecordServiceToggle`, `RecordFileCreate`, `RecordFileDelete`, `RecordFileRename`, `RecordFileModify`, `RecordChmod`, `RecordChown`
- **Stratejiler:** `cancel` (varsayılan), `cascade` (yeni değişiklikleri önce geri al), `force` (sadece bu girişi)
- **Redo:** Sadece `service_toggle`, `file_create` (after-blob), `file_delete`, `file_rename`; `file_modify`/`chmod`/`chown` → `ErrRedoUnsupported`
- Undo/redo aktif root oturumu ister; çakışma → 409, izin yok → 403

### 2.6 Dosya Yönetimi (`internal/filemanager/`, `internal/server/files_*.go`)
- Klasör ağacı, dosya okuma/yazma, silme, yeniden adlandırma, kopyalama, chmod/chown, arşive çıkarma, klasör indirme
- Resumable chunked upload (4 MiB parçalar, SHA-256 integrite, overwrite/rename/skip)
- Çöp kutusu (trash) ve geri yükleme
- Mutating endpoints `{ reversible, undo_id, audit_id }` döner

### 2.7 Terminal (`internal/terminal/`, `internal/server/terminal.go`)
- WebSocket üzerinden PTY (xterm.js frontend)
- Oturum cookie veya query token ile kimlik doğrulama
- Oturum açılış/kapanışı audit edilir
- Resize eventi desteklenir

### 2.8 Hesap Yönetimi (`internal/server/users.go`)
- Superuser: kullanıcı listeleme, oluşturma (admin/user), şifre sıfırlama, rol değiştirme, silme
- Kendi hesabı ve diğer superuser silinemez
- Şifreler argon2id ile hashlenir, eski oturumlar iptal edilir

### 2.9 Web Arayüzü (`web/`)
- **Framework'süz:** Vanilla ES modülleri, hiçbir derleme adımı yok
- **Mimori:** `index.html` kabuk + `js/core/` (api, i18n, state, router, responsive, theme, transfer) + `js/views/` (dashboard, services, files, terminal, accounts, auth, activity)
- **Dil:** en + tr JSON locale, `data-i18n` + `t(key, fallback)`
- **Tema:** Light/Dark/System, `localStorage` kalıcılığı
- **Terminal:** xterm.js + CodeMirror 6 vendored (import map ile)

---

## 3. CSS Düzenlemeleri (Uygulanan)

Aşağıdaki CSS hataları `web/css/style.css` dosyasında tespit edildi ve **düzeltildi**:

| # | Hata | Satır | Durum |
|---|------|-------|-------|
| 1 | `.dk` self-referential (dairesel değişkenler: `--bg: var(--bg)`) | 18-23 | ✅ Düzeltildi — bağımsız dark değerler eklendi |
| 2 | `.ftree-label` tekrarlayan çöp metin (`fle overflow: h gap`) | 244 | ✅ Temizlendi |
| 3 | `.flist` bozulmuş kopyala-yapıştır metni | 247-248 | ✅ Temizlendi, `display: grid` eklendi |
| 4 | `.fmenu-item:hover` bozulmuş CSS seçici | 265 | ✅ Temizlendi |
| 5 | `.fhover`, `.fhk`, media query bozulmaları | 270-273 | ✅ Temizlendi |

Dark mode (`.dk`) artık `:root`'taki değerlere bağımsız olarak kendi renk değerlerini tanımlıyor. Tasarım paketindeki dark mode gerekliliği artık CSS tarafında sağlanıyor.

---

## 4. Tasarım Paketi (`atlas-design-pack`) ile Gerçek Kod Arasındaki Farklılıklar

### 4.1 Dark Mode (CSS)
Tasarım belgesi (`DESIGN-SYSTEM.md`) her ekran için **tam light ve tam dark tema** gerektirir. CSS düzeltilmesiyle bu kısım artık karşılandı. Ancak `index.html` satır 2'de `<html class="lt layout-wide">` ile light tema hardcoded başlangıçta ayarlanmış durumda; `theme.js` sınıfı toggle eder.

### 4.2 Diğer Tasarım Paketi Tutarsızlıkları

| Sorun | Detay |
|-------|-------|
| `WebPLAN.md` hedef yapısı gerçek yapıyla örtüşmüyor | Plan: `core/` + `views/<feature>/wide.js` + `compact.js`; Gerçek: `js/core/` + `js/views/` (tek dosya her view) |
| `views.html` dosyası planlandı ama yok | `WebPLAN.md`'de `views.html` kabuk dosyası belirtilmiş, gerçekte `index.html` kullanılıyor |
| `core/socket.js` planında ama yok | WebSocket placeholder planlanmış ama gerçek dosya yok |
| `PROJE.md` adı yanlış | `AGENTS.md`'de `PROJE.md` çağrılıyor, gerçek dosya `Server Panel – Proje Tasarım Belgesi (1).md` |
| `docs/linux-smoke.md` referans verilmiş ama yok | `WebPLAN.md` satır 56'da参照 edilmiş ama repoda yok |

---

## 5. Tespit Edilen Sorunlar (Kategori Bazlı)

### A. Web Frontend — Uygulanmamış / Placeholder Özellikler

| # | Sorun | Detay |
|---|-------|-------|
| A1 | Dosya yöneticisi backend'e bağlanmamış | `"files.backendPending"` ipucu; CodeMirror 6 sadece smoke test |
| A2 | Terminal PTY backend'e bağlanmamış | WebSocket kuruluyor ama "disconnected" kalıyor |
| A3 | `window.atlasOpenUndoDialog` tanımı belirsiz | `services.js` ve `activity.js` globals'ı çağırıyor ama `app.js`'da net atama yok |
| A4 | Dark mode değişkenleri eksik/bozuk | CSS `.dk` self-referential + CSS garbling — **düzeltildi** |

### B. Güvenlik ve Sertlik

| # | Sorun | Detay |
|---|-------|-------|
| B1 | API-geniş rate limiting yok | Sadece login/root re-auth'ta limiter; dosya, servis, hesap uçları korumasız |
| B2 | WebSocket terminal auth via query token | `?token=` sunucu günlükleri ve Referer'da sızdırılabilir |
| B3 | `loginLimiter` yalnızca bellekte | Panel yeniden başlatıldığında kilit sıfırlanır |
| B4 | Self-signed TLS varsayılan | Üretimde doğru sertifika zorunlu |
| B5 | Tek superuser modeli | UI üzerinden ikinci yetkili yok; kurtarma yalnızca CLI |
| **K1** | **sudoers NOPASSWD: ALL iki sürecli modeli geçersiz kılar** | `scripts/install.sh` satır 58: `"$RUN_USER ALL=(ALL) NOPASSWD: ALL"`. Panel süreci (zayıf yetkili) doğrudan root olabiliyor; iki süreçli ayrıcalık modeli bu şekilde zayıflar. |
| **K2** | **Terminal root modunda şifresiz root kabuğu** | `internal/server/terminal.go`: root modu aktifse `sudo -n -i` çalıştırılır; K1 ile birleştiğinde root modu penceresi boyunca tam root erişimi olur. |

### C. Mimari ve İş Akışı Eksiklikleri

| # | Sorun | Detay |
|---|-------|-------|
| C1 | Undo deposu karışık (SQLite + dosya) | Undo girişleri SQLite'da (`undo_entries`), ancak yedek içerik blob'ları `data/undo/objects/` altında dosya olarak duruyor; tam SQLite entegrasyonu bekleniyor. |
| C2 | JSON → SQLite göçü etkin | `migrateIfNeeded()` `db.Init` içinde çağrılıyor; göç tek seferlik, idempotent, audit zinciri seq/prev_hash/hash korundu. |
| C3 | Audit bütünlük doğrulama endpoint'i yok | `audit.VerifyRange` var ama HTTP üzerinden yok |
| C4 | Veritabanı yedekleme/geri yükleme endpoint'i yok | Tasarım'da önerilmiş ama implementasyon yok |
| C5 | PWA, Docker, bildirim yok | Yol haritasında düşük öncelikli, yapılmamış |
| C6 | Web sunucu modülü (nginx/SSL) yok | Aşama 2'de planlanmış |

### D. Kod Kalitesi ve Potansiyel Hatalar

| # | Sorun | Detay |
|---|-------|-------|
| D1 | CSS dosyasında garbling/bozulma | Satır 244, 247, 265, 270-273'de kopyala-yapıştır hatası — **düzeltildi** |
| D2 | Audit hash'te `ts.Unix()` saniye hassasiyeti | Aynı saniyede aynı alanlı iki giriş hash çakışabilir (teorik) |
| D3 | Root süresi UI'da anlık güncellenmiyor | Sadece `/api/me` yanıtıyla güncellenir; süresi dolarsa UI bilmiyor |
| D4 | `handleFileCopy` loop'da hata sessize atlar | Tek dosya hata verirse kalanları atar ama bildirmez |
| D5 | `handleFileDelete` dizin durumunda `undoRef` kalmaz | Boş dizin silinirse geri alınamaz ama bunu kullanıcıya açık belirtmez |
| D6 | filemanager roots boşsa `/`'a düşer | `internal/filemanager/filemanager.go`: `New()` boş roots listesini `"/"` ile doldurur; panel işletim sistemi izinleriyle sınırlı ama tam dosya sistemi erişimi açısından risklidir. |

### E. Dokümantasyon ve Dağıtım

| # | Sorun | Detay |
|---|-------|-------|
| E1 | Tasarım belgesi onay bekliyor | `Server Panel – Proje Tasarım Belgesi (1).md` satır 3: "Kodlama onayı bekleniyor" |
| E2 | `start.txt` eski deployment talimatı | `scp` tabanlı manual; `install.sh` ile çakışabilir |
| E3 | Go 1.26+ gerekli | Çok yeni sürüm; bazı ortamlarda mevcut olmayabilir |
| E4 | Docker imajı yok | Dağıtım daha zor |
| E5 | Terminal PTY Linux'ta da başarısız olabilir | `ioctl TIOCSPTLCK: bad address` hatası; PTY çalışması için `/dev/pts` (devpts) monte edilmiş olmalı ve panel kullanıcısının `/dev/ptmx`'e erişim izni olmalıdır (ör: container/sandbox içinde çalışıyorsa PTY cihazlarına erişim kısıtlı olabilir). macOS PTY kodu (`internal/terminal/pty_darwin.go`) da devre dışı bırakılmalı veya kaldırılmalı. |

---

## 5.F. Tasarım / Plana Uyumsuzluklar (Plan'dan Sapmalar)

| # | Sorun | Detay |
|---|-------|-------|
| F1 | README/CLAUDE "Step 3 SQLite+argon2id bekliyor" ifadesi outdated | Kodda `modernc.org/sqlite` ve `golang.org/x/crypto` zaten mevcut; SQLite veritabanı ve argon2id hash implement edilmiş. |
| F2 | WebPLAN.md hedef yapısı gerçek yapıyla örtüşmüyor | Plan: `core/` + `views/<feature>/wide.js` + `compact.js`; Gerçek: `js/core/` + `js/views/` (tek dosya her view). |
| F3 | `views.html` planlandı ama yok | WebPLAN.md'de `views.html` kabuk dosyası belirtilmiş, gerçekte `index.html` kullanılıyor. |
| F4 | `core/socket.js` planında ama yok | WebSocket placeholder planlanmış ama gerçek dosya yok. |
| F5 | Tasarım belgesi onay bekliyor | `Server Panel – Proje Tasarım Belgesi (1).md` satır 3: "Kodlama onayı bekleniyor". |
| F6 | `schema.go` ile `docs/sqlite-schema.sql` elle senkronize | İki kopyası aynı olmalı ama otomatik drift kontrolü yok. |

---

## 6. Güçlü Yanlar (Önemli Başarılar)

1. **İki süreçli ayrıcalık modeli:** Panel asla root olamaz; helper sadece imzalı tipli istekleri çalıştırır
2. **Zincirlemiş audit kaydı:** SHA-256 hash zinciri, tamper-evident, `VerifyRange` doğrulaması
3. **Kapsamlı undo/redo:** BlobStore içerik adreslenmiş depolama, cascade/force/stratejiler, conflict handling
4. **Kimlik doğrulama sertliği:** argon2id PHC, PBKDF2 legacy uyumu, TOTP, recovery codes, login lockout, dummyHash
5. **CSRF koruması:** Double-submit cookie, SameSite=Strict, Secure
6. **Framework'süz frontend:** Hiçbir build adımı yok; vendored xterm.js + CodeMirror 6
7. **Test kapsamı:** `go test -race ./...` geçiyor; `gofmt`/`go vet` temiz
8. **Kurtarma komutu:** `atlas-panel rescue` TTY + RESET onayı, tek seferlik şifre, TOTP kapatma

---

## 7. Öneriler (Öncelik Sırasıyla)

| Öncelik | Öneri |
|---------|-------|
| **Kritik** | `sudoers NOPASSWD: ALL` kaldırıldı (`scripts/install.sh`) — iki süreçli ayrıcalık modeli korunuyor |
| **Kritik** | Terminal root modunda `sudo -n -i` kaldırıldı (`internal/server/terminal.go`) — her zaman user shell açılıyor |
| **Kritik** | Dosya yöneticisi ve terminal backend'lerini web arayüzüne bağlayın (placeholder kaldırılmalı) |
| **Önemli** | API-geniş rate limiting ekleyin (sadece login dışındaki uçlarda da) |
| **Önemli** | CSP `connect-src` kısıtlandı: `'self'` (`internal/server/middleware.go`) |
| **Önemli** | `handleFileCopy` loop hatası sessize atlamıyor, artık loglanıyor ve `undoRef` temizleniyor (`internal/server/files_mutate.go`) |
| **Önemli** | filemanager roots boşsa `"/"`'a düşmez, hata döner (`internal/filemanager/filemanager.go`) |
| **Orta** | Audit zinciri bütünlük doğrulama endpoint'i ekleyin (`GET /api/audit/verify`) |
| **Orta** | WebSocket terminal auth için query token yerine cookie/header kullanılmalı |
| **Düşük** | `WebPLAN.md`, tasarım belgesi ve `AGENTS.md`'deki tutarsızlıkları düzeltin |
| **Düşük** | Docker imajı ve PWA desteği ekleyin |

---

## 8. Son Geliştirmeler ve Tamamlanan Aşamalar (Güncel Durum)

1. **Aydınlık Mod (Light Mode) Entegrasyonu:**
   - WCAG 2.1 AA uyumlu renk değişkenleri eklendi (`--bg`, `--tx`, `--sb`, `--sf`, vb.).
   - xterm.js ve CodeMirror 6 dinamik tema dinleyicileri bağlandı.
   - Sayfa yüklenişindeki beyaz/karanlık parlamayı (FOWT) engelleyen anti-flash betiği eklendi.

2. **Kullanıcı Profili ve Oturum Yönetimi:**
   - `web/js/views/profile.js` oluşturuldu.
   - Parola değiştirme (`POST /api/me/password`), Argon2id hashleme.
   - TOTP kurulumu, etkinleştirme ve devre dışı bırakma uç noktaları (`/api/me/totp/*`).
   - Cihaz ve aktif oturum yönetimi (`/api/sessions`, `/api/sessions/revoke`, `/api/sessions/revoke_others`).

3. **HTTP Range Medya Akışı:**
   - `GET /api/files/stream` ile `206 Partial Content` ve `Accept-Ranges: bytes` desteği eklendi; video ve ses dosyalarında scrubbing/seeking desteklendi.

4. **Sistem Olayları İzleme (Stage 1):**
   - `internal/system` paketi ve IPC tipleri (`audit.search`, `logins.list`, `sudo.list`) helper'a bağlandı.
   - `GET /api/system-events` endpoint'i sunucu yönlendiricisine eklendi, operatör ve üstü roller yetkilendirildi.
   - Activity görünümünde (web arayüzü) "System events" sekmesi aktifleştirildi.

5. **Geri Alma Talepleri ve Süper Kullanıcı Onay Mekanizması (Stage 3):**
   - SQLite `undo_requests` tablosu ve Store CRUD metotları tamamlandı.
   - `POST /api/undo/request` (operatör geri alma talebi açar),
   - `GET /api/undo/requests` (talepleri listeleme),
   - `POST /api/undo/cancel` (operatörün kendi talebini iptal etmesi),
   - `POST /api/undo/approve` (süper kullanıcının root moduyla talebi onaylayıp geri almayı uygulaması),
   - `POST /api/undo/reject` (süper kullanıcının gerekçe belirterek talebi reddetmesi),
   - `GET /api/audit/chain-export` (dış doğrulama için denetim zinciri hash dışa aktarma)
   uç noktaları başarıyla bağlandı ve birim testlerle doğrulandı.
