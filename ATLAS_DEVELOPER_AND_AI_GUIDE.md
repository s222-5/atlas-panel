# Atlas Panel geliştirici ve yapay zekâ rehberi

Atlas Panel, **bir Linux sunucusunu tarayıcıdan yönetmek** için geliştirilmiş, kendi sunucunda çalışan bir yönetim panelidir. Aynı arayüzden canlı sistem metriklerini, systemd servislerini, dosyaları, bir PTY terminalini, kullanıcı hesaplarını ve denetim kayıtlarını yönetir. Go sunucusu, SQLite veritabanı ve derleme adımı gerektirmeyen tarayıcı arayüzü kullanır. Aynı Go ikilisi HTTPS paneli, ayrıcalıklı yardımcı süreç ve yerel hesap kurtarma komutu olarak çalışır.

Bu rehber, `7e774a3` tabanındaki **mevcut çalışma ağacına** dayanır. Çalışma ağacında commit edilmemiş kaynak, test ve arayüz değişiklikleri bulunuyor. Aşağıdaki davranışlar ilgili kodun okunduğu hali gösterir. Çalıştırma sonuçları [doğrulama bölümünde](#8-doğrulama-ve-ilk-çalıştırma) yer alır.

## 1. Doğru kaynak nerede?

| Kaynak | Ne için kullanılır? |
| --- | --- |
| [cmd/atlas-panel/main.go](cmd/atlas-panel/main.go) | Komutlar, bağımlılıkların hazırlanması, panel ve helper başlangıcı |
| [internal/server/server.go](internal/server/server.go) | HTTP metotları, kayıtlı URL'ler, middleware sırası ve statik içerik |
| [internal/models/models.go](internal/models/models.go) | Roller, olay kodları ve ortak veri tipleri |
| [internal/db/schema.go](internal/db/schema.go) | SQLite açılışında uygulanan şema |
| [web/embed.go](web/embed.go), [web/index.html](web/index.html) | İkiliye gömülen gerçek arayüz ve tarayıcı giriş noktası |
| [config.example.yaml](config.example.yaml), [internal/config/config.go](internal/config/config.go) | Kurulum örneği ve gerçekten işlenen yapılandırma anahtarları |
| [README.md](README.md), [KURULUM.md](KURULUM.md), [CLAUDE.md](CLAUDE.md) | Genel kullanım, Linux kurulumu, önceki geliştirme kararları |
| [Proje tasarım belgesi](<Server Panel – Proje Tasarım Belgesi (1).md>), [WebPLAN.md](WebPLAN.md), [proje_rapor.md](proje_rapor.md) | Tasarım amacı, geçmiş planlar ve bulgular. Uygulama durumunu handler ve testten doğrula. |

`web/` üretim arayüzüdür. `atlas-fixed/` ayrı bir arayüz kopyası, `atlas-screens-ref/` ve `atlas-screens.zip` tasarım referanslarıdır. `web/Archive.zip` dosyası embed desenine dahil edilmez. Eski `atlas-design-pack/` çalışma ağacından kaldırılmıştır. `dist/` içindeki hazır ikililerin derlendiği kaynak revizyonu bu incelemede doğrulanmadı. Kök `vendor/` Go paketlerini, `web/vendor/` tarayıcı paketlerini taşır.

## 2. Süreçler, platform ve veri

~~~text
Tarayıcı ── HTTPS / WebSocket ──► atlas-panel
                                   ├─ SQLite, audit, undo, dosyalar ve PTY
                                   ├─ gömülü HTML / CSS / ES modülleri
                                   └─ imzalı Unix socket ──► atlas-panel helper
                                                             systemctl ve sistem olay kaynakları
Yerel yönetici ── atlas-panel rescue ──► aynı veri dizini kilidi ve SQLite
~~~

- **Panel:** Varsayılan komut HTTPS sunucusunu açar. Yapılandırma okunur, veri dizini kilitlenir, SQLite açılır. Ardından kurulum ve oturum yöneticileri, audit, root modu, undo deposu, IPC istemcisi, dosya yöneticisi ve yükleme deposu oluşturulur. Beş dakikalık bakım döngüsü süresi dolan oturumları, root kayıtlarını, undo verilerini ve aktarım dosyalarını temizler.
- **Helper:** `atlas-panel helper`, panelin oluşturduğu `ipc.key` ile Unix socket'i açar. İstemci ve sunucu satırla ayrılmış JSON zarfları kullanır. HMAC-SHA256, zaman damgası ve istek kimliği doğrulanır. Helper yalnızca kayıtlı tipleri işler. Paneldeki HTTP oturumları helper içinde doğrulanmaz. Servis mutasyonu panelde ve helper'da kontrol edilir. İlgili dosyalar [IPC](internal/ipc), [servis kayıtları](internal/services/register.go) ve [sistem olayları](internal/system/syslog.go).
- **Linux servisleri:** [Panel birimi](systemd/atlas-panel.service) `atlas-panel` Unix hesabıyla, [helper birimi](systemd/atlas-panel-helper.service) root olarak çalışır. Panel biriminde `CAP_DAC_OVERRIDE` ve `CAP_DAC_READ_SEARCH` sürekli tanımlıdır. Bu yetkiler panel çalışırken dosya erişimini genişletir. Root modu ayrı bir uygulama kontrolüdür. `install.sh` mevcut sürümünde sudoers kuralı oluşturmaz.
- **CLI:** `version` kaynakta `0.1.0-dev` gösterir. `rescue` panel durdurulduktan sonra aynı dizin kilidini alır. Bulduğu ilk süper kullanıcı için geçici parola ve 10 yeni kurtarma kodu üretir, TOTP'yi kapatır, oturumları ve root modunu sonlandırır, işlemi audit'e yazar. `--yes` etkileşimli onayı atlar.
- **Platform:** Linux/systemd üretim hedefidir. macOS için PTY ve sistem metriklerinin ayrı uygulamaları bulunur. Linux'un systemd, auditd ve dosya yetkileri macOS testlerinden doğrulanamaz. Go modülü `github.com/atlas-panel/atlas`, modülün Go tabanı `1.26.0`, temel bağımlılıklar `modernc.org/sqlite v1.60.1` ile `golang.org/x/crypto v0.58.0`.

### Veri ve yaşam döngüsü

| Yol / tablo | İçerik |
| --- | --- |
| `<data_dir>/panel.lock` | Panel ve rescue için süreçler arası özel dosya kilidi |
| `<data_dir>/atlas.db` ve SQLite yan dosyaları | WAL, foreign keys etkin, 5 sn busy timeout. Birincil kalıcı veri. |
| `users`, `sessions`, `root_sessions` | Hesaplar, çerezle kullanılan oturumlar ve süreli root durumu |
| `audit_logs`, `undo_entries`, `undo_requests` | Zincirli panel olayları, ters işlem metadatası ve onay talepleri |
| `blobs`, `snippets`, `schema_version` | Blob envanteri, komut parçacığı saklama kodu ve şema sürümü. Snippet için HTTP rotası yok. |
| `<data_dir>/undo/`, `<data_dir>/uploads/` | SHA-256 anahtarlı undo içerikleri ve parçalı aktarım geçici dosyaları. Yükleme oturum metadatası bellek içindedir. |
| `<data_dir>/ipc.key`, `<data_dir>/db/setup.json`, `<data_dir>/tls/` | Helper imzalama anahtarı, tek kullanımlık kurulum token'ının özeti ve otomatik üretilen TLS çifti |

[migrate.go](internal/db/migrate.go) ve [migration.go](internal/db/migration.go), şema sürümü boşken eski `<data_dir>/db/*.json` koleksiyonlarını saptar, zaman damgalı kopyalarını alır ve tek transaction içinde SQLite'a taşır. Denetim zinciri ve aktarım sonucu doğrulanır. Hata transaction'ı geri alır. Şema sürümü `1`. Elle güncellenen [SQL referans dosyasında](docs/sqlite-schema.sql) `undo_requests` tablosu eksik. Uygulama açılışta Go DDL'sini çalıştırır.

## 3. Yapılandırma ve dağıtım

Linux önce `/etc/atlas-panel/config.yaml`, sonra `/etc/atlas-panel/config.yml`, ardından `./config.yaml` ve `./config.yml` arar. macOS sondaki iki yolu kullanır. İlk mevcut dosya okunur ve boş olmayan ortam değişkenleri onu ezer. Ayrıştırıcı düz `anahtar: değer` satırları ve tam satır yorumlarını destekler. Satır sonu yorumunu değer içinden ayırmadığı için sayı, süre ve liste yorumlarını ayrı satıra yaz.

| Dosya anahtarı | Ortam değişkeni | Kod varsayılanı |
| --- | --- | --- |
| `listen_addr` | `ATLAS_LISTEN_ADDR` | `:2024`, HTTPS |
| `tls_cert_file`, `tls_key_file` | `ATLAS_TLS_CERT`, `ATLAS_TLS_KEY` | Boş olduğunda kendinden imzalı sertifika üretimi |
| `data_dir` | `ATLAS_DATA_DIR` | Linux `/var/lib/atlas-panel`, macOS `./data` |
| `socket_path` | `ATLAS_SOCKET_PATH` | Linux `/var/run/atlas-panel.sock`, macOS `./data/atlas-panel.sock`. Kurulum örneği ve birimler `/var/run/atlas-panel/atlas-panel.sock` kullanır. |
| `file_roots` | `ATLAS_FILE_ROOTS` | Boş liste `/` anlamına gelir. Virgülle ayrılan mutlak yollar. |
| `session_lifetime`, `inactivity_timeout` | `ATLAS_SESSION_LIFETIME`, `ATLAS_INACTIVITY_TIMEOUT` | `12h`, `30m` |
| `root_mode_default_duration` | `ATLAS_ROOT_MODE_DURATION` | `10m` |
| `undo_retention_days`, `undo_max_size_bytes` | `ATLAS_UNDO_RETENTION_DAYS`, `ATLAS_UNDO_MAX_SIZE` | `7`, `5368709120` bayt |
| `log_level`, `language` | `ATLAS_LOG_LEVEL`, `ATLAS_LANGUAGE` | `info`, `en`. Tarayıcı dili kendi tercih mekanizmasından gelir. |

`SystemEventsEnabled`, `MonitoredPaths`, `ExcludePaths`, `AllowSelfUndo` ve `RequireSecondApprover` Go yapısında tanımlı. Bunlar için YAML/env bağlantısı yok. `UndoRequestExpiryDays` için varsayılan 14 gündür. Talepte süre alanı yazılır. Onay ve ret yollarındaki süre denetimi ayrıca doğrulanmalıdır.

[scripts/build.sh](scripts/build.sh) `CGO_ENABLED=0` ile ikiliyi oluşturur ve yerel sürümü yazdırır. Linux hedefli çapraz derlemede ikiliyi macOS'ta çalıştırmayı denemeyen doğrudan `go build` komutunu kullan. [scripts/install.sh](scripts/install.sh) Linux servis hesabını, veri ve socket dizinlerini, örnek yapılandırmayı ve systemd birimlerini kurar. [scripts/deploy_vm.py](scripts/deploy_vm.py) belirli bir test VM'sine bağlı yerel yardımcı betiktir. Sabit kimlik bilgileri içerdiği için genel dağıtım akışında kullanılmamalıdır.

## 4. Kimlik ve yetkilendirme

- **İlk kurulum:** `auth.SetupManager`, süper kullanıcı yoksa tek kullanımlık token üretir ve konsola yazar. `GET /api/setup/status` arayüzü kurulum veya giriş ekranına yönlendirir. Başarılı `POST /api/setup` ilk `superuser` hesabını ve oturumu oluşturur.
- **Parola ve oturum:** Argon2id PHC biçiminde yeni hash üretilir. Eski PBKDF2 hash'leri doğrulanır ve başarılı parola kontrolünde yükseltilebilir. `atlas_session` Secure/HttpOnly/SameSite Strict, `atlas_csrf` Secure/SameSite Strict ve JavaScript'ten okunabilir. POST çağrıları çerezle eşleşen `X-CSRF-Token` başlığını gönderir. Süre veya boşta kalma sınırı aşıldığında doğrulama reddedilir. Giriş ve root yeniden doğrulama ayrı anahtarlarla 15 dakikada 5 başarısız deneme sınırını paylaşır.
- **TOTP:** Profil kurulum uç noktası gizli anahtar, `otpauth` URI'si ve sekiz kod üretir. Etkinleştirme geçerli TOTP ister, devre dışı bırakma parola ister. Mevcut çalışma ağacında kurtarma kodları olduğu gibi saklanıp profil uç noktasından döndürülür. Giriş işleyicisi yalnızca TOTP doğrular. Kurtarma kodlarını kullanarak giriş akışı tamamlanmış sayılmamalıdır.
- **Roller:** Model `superuser`, `admin`, `operator`, `user` ve `viewer` değerlerini tanır. Hesap yönetimi yalnızca `superuser` erişimine açıktır. Oluşturma ve rol değiştirme uçları `admin` ve `user` kabul eder. Sistem olayları `superuser`, `admin` ve `operator` kabul eder. Geri alma talebi uçları `superuser` ve `operator` değerlerini kullanır. Yetkiyi her handler'da ayrı oku.
- **Root modu:** Geçerli panel oturumu + parola + etkinse TOTP ile başlatılır. `duration` saniye cinsinden sayı veya sayı dizgesi. Yanıt `root_active` ve `root_seconds` alanlarını taşır. `root_sessions` satırında oturum kimliği saklanır, aktiflik kontrolü kullanıcı kimliğine göre yapılır. Servis değişiklikleri ve geri alma onayı aktif root modu ister. Dosya handler'ları için genel bir root veya rol kontrolü uygulanmış sayılmamalıdır.
- **Terminal:** [terminal.go](internal/server/terminal.go) WebSocket yükseltmesi sırasında oturum doğrular, ardından panelin işletim sistemi kimliğiyle `/bin/bash -l` başlatır. Root modu açılış/kapanış audit metadatasına yansır. Mevcut çalışma ağacındaki handler sudo ile yükseltilmiş PTY başlatmaz. Tarayıcı xterm.js ile ham terminal verisini taşır ve `type: "resize"`, `rows`, `cols` alanlarıyla boyut günceller.
- **HTTP sınırı:** [middleware.go](internal/server/middleware.go) güvenlik başlıkları ve CSP'yi tanımlar. [tls.go](internal/server/tls.go) TLS dosyalarını hazırlar. API hatalarının çoğu `{"error":"..."}` biçimindedir. Bazı akışlar ve WebSocket başlangıç hataları düz HTTP yanıtı kullanır.

## 5. API haritası

Rotaların kaynağı [server.go](internal/server/server.go). `GET /api/health` ve `GET /api/setup/status` herkese açık. `POST /api/setup` ve `POST /api/login` için CSRF gerekir. Diğer API yolları oturum ister. POST çağrıları CSRF ile korunur.

| Metot ve yol | Kontrat / yetki | Kaynak |
| --- | --- | --- |
| `GET /api/health`, `GET /api/setup/status`, `POST /api/setup` | Sağlık, kurulum durumu, `token` + `username` + `password` ile ilk hesap | [auth_setup.go](internal/server/auth_setup.go) |
| `POST /api/login`, `POST /api/logout` | Girişte `username`, `password`, isteğe bağlı `totp`. Çıkış oturumu kapatır. | [auth_login.go](internal/server/auth_login.go) |
| `GET /api/me`, `POST /api/me/password` | Kimlik, TOTP ve root durumu. Parola değişiminde `current_password`, `new_password`. | [auth_me.go](internal/server/auth_me.go) |
| `GET /api/me/totp/setup`, `GET /api/me/totp/codes`, `POST /api/me/totp/enable`, `POST /api/me/totp/disable` | Üretim/görüntüleme ve etkinleştirme/kapatma | [auth_me.go](internal/server/auth_me.go) |
| `POST /api/root/start`, `POST /api/root/end` | Parola + varsa TOTP ile root modu. Ayrı `/api/root/extend` rotası yok. | [root.go](internal/server/root.go) |
| `GET /api/sessions`, `POST /api/sessions/revoke`, `POST /api/sessions/revoke_others` | Kendi oturumları. Liste `sessions[]` içinde `id`, `ip_address`, `user_agent`, `created_at`, `last_activity_at`, `is_current` taşır. Tekil iptal `id` alır. Mevcut oturum için çıkış kullanılır. | [sessions.go](internal/server/sessions.go) |
| `GET /api/users`, `POST /api/users`, `POST /api/users/role`, `POST /api/users/password`, `POST /api/users/delete` | Hesap listesi, yaratma, rol/parola değişimi, silme. `superuser` gerekir. | [users.go](internal/server/users.go) |
| `GET /api/services`, `POST /api/services/action` | Liste için oturum. İşlem için `unit`, `action` ve root modu. | [services.go](internal/server/services.go) |
| `GET /api/terminal/ws`, `GET /api/system/metrics`, `GET /api/system-events` | PTY WebSocket, canlı metrik örneği, rol kontrollü işletim sistemi olayları | [terminal.go](internal/server/terminal.go), [system_events.go](internal/server/system_events.go) |
| `GET /api/audit`, `GET /api/audit/chain-export` | Audit listesi; süper kullanıcı tüm olayları, diğerleri kendininkileri görür. Zincir özeti `last_hash` ve `last_seq`. | [audit_undo.go](internal/server/audit_undo.go) |
| `POST /api/undo/preview`, `POST /api/undo`, `POST /api/redo` | Audit kaydı kimliği, sahiplik veya süper kullanıcı kontrolü. Servis işlemlerinde root gerekir. | [audit_undo.go](internal/server/audit_undo.go) |
| `GET /api/undo/requests`, `POST /api/undo/request`, `POST /api/undo/cancel`, `POST /api/undo/approve`, `POST /api/undo/reject` | Başvuru, listeleme ve karar. Başvuruda audit kimliği ve gerekçe, karar ve iptalde talep kimliği. Onay `superuser` + root modu, ret `superuser`, iptal talep sahibi. | [audit_undo.go](internal/server/audit_undo.go) |

### Dosya yolları

Aşağıdaki yollar `/api/files` altındadır. Her çağrı için girdiyi doğrulayan Go handler, arayüz kullanımının kaynağı olarak da [files.js](web/js/views/files.js) okunmalıdır.

| Metot | Yollar | Kontrat |
| --- | --- | --- |
| GET | `/list`, `/stat`, `/tree`, `/search` | Kökler, dizin listesi, metadata, ağaç ve `path` + `q` ile arama |
| GET | `/read`, `/preview`, `/stream`, `/download`, `/download/folder` | `path` ile okuma, önizleme, Range destekli akış, indirme. Son uç yinelenen `path` parametreleriyle ZIP akıtır. |
| GET | `/archive`, `/trash` | Arşiv içeriği ve çöp listesi |
| POST | `/write`, `/mkdir`, `/rename`, `/move`, `/copy`, `/delete` | Yazma için `path` + `content`, yol değişiminde `from` + `to`, klasör/silmede `path`. |
| POST | `/chmod`, `/chown` | `path` + sekizlik `mode` veya sayısal `uid` ve `gid`. İşletim sistemi yetkileri uygulanır. |
| POST | `/trash`, `/trash/restore`, `/trash/empty` | Çöpe taşı, geri yükle veya boşalt. Kalıcı silme ve çöpe taşıma ayrı işlemlerdir. |
| POST | `/archive/extract`, `/archive/create`, `/upload` | Açmada `archive`, `dest`, isteğe bağlı `members`. Oluşturmada `paths`, `dest`. Tek istekli yükleme multipart kullanır. |
| POST | `/upload/init`, `/upload/chunk`, `/upload/complete`, `/upload/cancel` | Başlatma `dir`, `name`, `size`; isteğe bağlı `rel_path`, `chunk_size`, `sha256`, `conflict`. Parçalar ham gövde ve `id`/`offset`/`length` sorgu parametreleri alır. Bitirme ve iptal JSON `id` alır. |
| GET | `/upload/status` | `id` ile ilerleme ve eksik byte aralıkları |

## 6. Alt sistemlerin çalışma mantığı

### Dosyalar ve transfer

[internal/filemanager](internal/filemanager) mutlak yolları temizler, mevcut üst dizinlerin sembolik bağlantılarını çözer ve yapılandırılmış kök sınırını uygular. Dosya handler'larındaki izin kontrolü ve işletim sistemi yetkileri de sonucu etkiler. Kökleri, yolları, arşiv üyesi adlarını ve yükleme hedeflerini değiştiren kodu birlikte incele. Çöp girdileri `.atlas-trash` dizinlerinde saklanır. Arşiv listeleme/açmada ZIP ve TAR ailesi, arşiv oluşturmada ZIP kullanılır. Boyut, dosya sayısı ve iç içe derinlik sınırları uygulanır.

Varsayılan sınırlar önizleme 64 KiB, tam düzenleme 4 MiB, undo için yakalanan içerik 64 MiB, kopya 256 MiB, arşiv açılmış boyutu 1 GiB, arşivde 10.000 üye ve 32 dizin derinliği, aramada 500 sonuç. Genel JSON yardımcısının 64 KiB limiti ayrı bir HTTP sınırıdır. Handler'ın kullandığı decoder'ı kontrol et. `/stream` dosyayı açar ve `http.ServeContent` ile Range yanıtı verir. Ses ve video arayüzü bu uçtan okur.

[internal/transfer/upload.go](internal/transfer/upload.go) aktarımı kullanıcı kimliğiyle ilişkilendirir. Varsayılan parça 4 MiB, üst sınır 16 MiB, oturum ömrü 24 saat. Başlat → parçaları gönder → eksikleri sorgula → tamamla akışında son boyut ve sağlanmışsa SHA-256 doğrulanır. Aktarım metadatası süreç içinde kalır. Panel yeniden başlatmaları arasında devam ettirme garantisi yoktur. [Tarayıcı kuyruğu](web/js/core/transfer.js) ilerleme, hata, duraklatma ve iptal durumlarını yönetir.

### Servisler ve metrikler

[internal/services](internal/services) doğrulanmış servis birimi/ad parametrelerini `systemctl` komutuna iletir. `start`, `stop`, `restart`, `enable`, `disable` desteklenir. Önceki ve sonraki durum denetim kaydına konu olur. Yalnızca ters işlem tanımlı gerçek durum değişikliklerinde undo kaydı üretilir. `restart` için ters işlem yoktur. [sysinfo](internal/sysinfo) CPU, bellek, disk, ağ ve çalışma süresini toplar. Sunucu aynı collector örneğini tutar. CPU yüzdesi ve ağ hızları ardışık örneklerin farkından hesaplanır.

### İki ayrı olay kaynağı

- **Panel denetim izi:** [audit](internal/audit/audit.go) her girdiye artan `seq`, önceki özet ve SHA-256 özetini ekler. İlk bağlantı `GENESIS` ile başlar. Alan sırası, zaman gösterimi ve `params` anahtar sıralaması [DB göç doğrulayıcısıyla](internal/db/chain.go) uyumludur. Hash zinciri bütünlük kontrolü sağlar. Ayrı bir değiştirilemez depolama garantisi bulunmaz. Liste filtreleri `user_id`, `event_code`, `search`, `root`, RFC3339 `start`/`end` ve sayfalamadır.
- **Sunucu olayları:** `/api/system-events`, helper'dan `audit.search`, `logins.list` ve `sudo.list` tipleriyle komut, oturum ve sudo kayıtlarını okur. IPC handler'larında Linux komut çıktıları ayrıştırılır. `type`, `privileged`, `user`, RFC3339 `start`/`end`, `page`, `page_size` desteklenir. Panel her kaynaktan sınırlı sonuç alıp birleştirir, sıralar ve sayfalar. Audit'e otomatik tam sistem olay aktarımı veya etkin dosya izleme yapılandırması doğrulanmadı.

### Undo, redo ve onay

[undo](internal/undo/undo.go) mutasyondan önceki durumu ve gerekirse dosya içeriğini yakalar. Audit kaydı yazıldıktan sonra ona bağlı undo kaydı oluşturulur. UI, varsa yanıtın `reversible`, `undo_id` ve `audit_id` alanlarından geri alma sunar. Bazı işlemler veya büyük dosyalar için undo verisi tutulmaz.

- Doğrudan önizleme/undo/redo sözleşmesinde `audit_log_id` kullanılır. Motor, işlemin sahibi veya süper kullanıcı için erişim verir. Servis toggle türünün ters işlemi ayrıca root modu ister.
- Undo varsayılan olarak çakışmada durur. `cascade` sonraki bağımlı işlemleri önce geri alır. `force` çakışmaya rağmen uygular. Doğrudan undo JSON'unda bunlar boolean, talep onayında `strategy` metnidir. Çakışma HTTP 409 ile döner.
- Redo servis toggle, dosya oluşturma (sonraki blob varsa), silme ve yeniden adlandırmayla sınırlıdır. İçerik değiştirme, chmod ve chown için redo desteği yoktur.
- Talep akışı SQLite'ta `pending` kaydı ve karar alanları saklar. Onay handler'ı ters işlemi çalıştırır. Bildirim yordamları log yazar. Bildirim tablosu ve onay kuyruğunu kullanan web arayüzü mevcut kaynakta bulunmuyor.

## 7. Arayüzün çalışma biçimi

[web/index.html](web/index.html), üst/yan gezinme, mobil sekmeler, diyaloglar ve import map ile tek sayfalı uygulamanın kabuğudur. [app.js](web/js/app.js) tema/dil/ekran sınıfını kurar, `/api/me` ile oturumu açmayı dener, ardından çalışma alanını veya kurulum/giriş ekranını gösterir. [router.js](web/js/core/router.js) ilgili ES modülünü dinamik yükler, önceki görünümün `unmount()` kancasını çağırır ve yeni `mount(container, params)` kancasını çalıştırır. [state.js](web/js/core/state.js) kullanıcı, aktif görünüm ve root sayaç durumunu abonelere iletir.

| Görünüm | Temel davranış |
| --- | --- |
| [auth.js](web/js/views/auth.js) | İlk kurulum, giriş formu, TOTP alanı |
| [dashboard.js](web/js/views/dashboard.js) | CPU/RAM/disk/ağ, servisler ve son audit kayıtları. Beş saniyede bir metrik örneği alır. Küçük grafikler sabit örnek dizileriyle başlar, canlı veri bunların yerini alır. Hızlı eylemler ilgili ekrana yönlendirir. |
| [files.js](web/js/views/files.js) | Kök seçici, ağaç, liste/ızgara, çift panel, sağ tık ve mobil işlem menüsü, sekmeli CodeMirror, medya, arşiv ve transfer kuyruğu |
| [terminal.js](web/js/views/terminal.js) | xterm.js, boyut uyarlama, bağlantı durumu, yeniden bağlanma ve mobil tuşlar |
| [services.js](web/js/views/services.js) | Hizmet listesi ve filtreler, root durumu, servis işlemleri ve undo bildirimi |
| [activity.js](web/js/views/activity.js) | Atlas Audit ve Sistem Olayları sekmeleri, filtre/sayfa, undo ve redo aksiyonları |
| [accounts.js](web/js/views/accounts.js) | Süper kullanıcı için hesap oluşturma, rol, parola ve silme |
| [profile.js](web/js/views/profile.js) | Kimlik, root modu, tema ve dil tercihleri, parola, TOTP ve oturum iptali |

- [api.js](web/js/core/api.js) aynı origin cookie, CSRF başlığı ve JSON hata ayrıştırması sağlar. Multipart isteğinde tarayıcının boundary başlığını oluşturmasına izin verir. Medya, indirme ve WebSocket kendi mekanizmalarını kullanır.
- [responsive.js](web/js/core/responsive.js) `matchMedia` ile 768 px eşiğinde HTML köküne `layout-wide` veya `layout-compact` ekler. [style.css](web/css/style.css) tema, yerleşim ve ekran stillerinin kaynağıdır. [theme.js](web/js/core/theme.js) `atlas-theme` ile light/dark/system tercihlerini saklar, `.lt`/`.dk` ve `data-theme` ayarlar, `atlas-theme-change` yayınlar. xterm ile CodeMirror canlı tema değişimine abonedir.
- CSS renkleri `--bg` sayfa, `--sb` yan panel, `--sf` ve `--sf2` yüzey, `--tx` ve `--mu` metin, `--ac` ve `--on` vurgu, `--ok`/`--er`/`--rt` başarı/hata/root, `--tmb` ve `--tmt` terminal olarak tanımlar. Tema sınıfı HTML içindeki erken betikle uygulanır. Düzenleyici `Compartment` ile temayı değiştirir ve açık sekmenin metnini korur.
- [i18n.js](web/js/core/i18n.js) `atlas-lang` veya tarayıcı dilini kullanır. Yeni metni hem [en.json](web/locales/en.json) hem [tr.json](web/locales/tr.json) içine yaz. HTML'de `data-i18n`, JS'de `t()` ve parametreli `format()` kullanılır.
- Dosya görünümü `atlas-files-view-mode`, `atlas-tree-visible` ve `atlas-file-favorites` anahtarlarını kullanır. Kalıcı kullanıcı tercihleri tarayıcıya özeldir.
- Tarayıcı bağımlılıkları [vendor manifest](web/vendor/MANIFEST.json) ve [import map](web/vendor/import-map.json) ile izlenir. Üretimde npm bundler ve CDN'den çalışma anında JS yüklemesi gerekmez. HTML'deki Google Fonts bağlantısı aynı origin CSP'ye takılır ve arayüz sistem yazı tipi yedeklerini kullanabilir. Bağımlılık yenileme adımları [vendor-prepare.md](docs/vendor-prepare.md) içindedir.

## 8. Doğrulama ve ilk çalıştırma

~~~bash
go test ./...
go vet ./...
go test -race ./...
find web/js -type f -name '*.js' -exec node --check {} \;
python3 scripts/verify_wcag_contrast.py
~~~

Derleme kontrolü geçtikten sonra geçici bir veri diziniyle yalnızca yerel HTTPS panelini başlatmak için aşağıdaki komutları kullan. Kurulum token'ı terminalde görünür. `https://127.0.0.1:2024` kendinden imzalı sertifika kullanır. Helper olmadan systemd ve sistem olayı işlemlerinin tamamı çalışmaz.

~~~bash
atlas_data="$(mktemp -d)"
ATLAS_DATA_DIR="$atlas_data" \
  ATLAS_SOCKET_PATH="$atlas_data/atlas-panel.sock" \
  ATLAS_FILE_ROOTS="$atlas_data" \
  ATLAS_LISTEN_ADDR=127.0.0.1:2024 \
  go run ./cmd/atlas-panel
~~~

| Değişiklik | İlgili test veya kontrol |
| --- | --- |
| Kurulum, kullanıcı ve oturum | [flow_test.go](internal/server/flow_test.go), [login_test.go](internal/server/login_test.go), [users_test.go](internal/server/users_test.go), [me_sessions_stream_test.go](internal/server/me_sessions_stream_test.go), [rescue_test.go](cmd/atlas-panel/rescue_test.go) |
| Service/root/IPC ve terminal | [services_flow_test.go](internal/server/services_flow_test.go), [root_test.go](internal/server/root_test.go), [ipc_test.go](internal/ipc/ipc_test.go), [terminal_test.go](internal/terminal/terminal_test.go), ardından Linux smoke |
| Dosya, medya ve aktarım | `internal/server/files*_test.go`, [filemanager](internal/filemanager), [transfer](internal/transfer), [me_sessions_stream_test.go](internal/server/me_sessions_stream_test.go) |
| SQLite, audit ve undo | [internal/db](internal/db), [audit_test.go](internal/audit/audit_test.go), [audit_undo_test.go](internal/server/audit_undo_test.go), [internal/undo](internal/undo) |
| Sistem olay ayrıştırıcıları | [sysmon_test.go](internal/system/sysmon_test.go), ardından kurulu Linux araçlarıyla uçtan uca kontrol |
| Frontend | [embed_test.go](web/embed_test.go) gömülü dosyalar, import map ve dil anahtarlarını kontrol eder. Masaüstü ve mobil tarayıcıda etkin akışlar ayrıca denenir. |

### Bu incelemede doğrulanan çalışma ağacı durumu

- `go test ./...` ve `go vet ./...`, [main.go](cmd/atlas-panel/main.go#L55) içindeki bozuk Go sözdizimini raporladı. Kaynaktan uygulama ikilisi üretmeden önce bu giriş noktası düzeltilmeli.
- İlk test koşusunda sandbox Unix socket ve yerel TCP dinleyicisi açan testleri engelledi. `internal/ipc`, `internal/server` ve `internal/services` paketlerinin testleri sandbox dışında yeniden çalıştırıldığında geçti. Diğer kütüphane paketleri ve `web` testleri ilk koşuda geçti.
- `web/js/` altındaki uygulama JavaScript dosyaları Node sözdizimi kontrolünden geçti.
- Kontrast betiğinin ölçtüğü 15 açık tema eşleştirmesi betikte tanımlı eşikleri geçti. Bu sonuç tarayıcıda tüm ekranların WCAG denetimi anlamına gelmez.
- Bu inceleme canlı Linux/systemd kurulumu, tarayıcı akışları veya VM dağıtımı çalıştırmadı.

## 9. Değişikliğe nereden başlanır?

1. Tek bir isteğin izini arayüz görünümü → `core/api.js` → `server.go` rotası → handler → yetki kontrolü → depo/işlem → audit/undo → test sırasıyla sür.
2. Backend değişikliğinde mevcut API durum kodlarını, JSON alanlarını ve erişim koşullarını testlerle karşılaştır. Modelde bir rolün veya ayarın tanımlı olması tek başına aktif özellik olduğunu göstermez.
3. Şema değişikliğinde Go DDL, mevcut veriye geçiş, SQL referansı ve test verisini birlikte kontrol et. Audit biçimi değiştiğinde yazma ve göç doğrulaması birlikte ele alınır.
4. UI değişikliğinde önce `web/` altında çalış, iki dil sözlüğünü güncelle, dinamik dinleyicileri ve zamanlayıcıları görünüm kapanışında temizle. Geniş/dar yerleşim ve açık/koyu tema için ilgili akışı kontrol et.
5. Ayrıcalıklı işlemler için systemd birimi, panel kullanıcısı, socket erişimi, helper metodu ve işleyici kontrollerini birlikte incele. Geliştirme testi için geçici veri dizini ve sahte runner kullan.
6. Sonuç bildirirken kaynak kodda görülen davranışı, otomatik test sonucunu ve varsa Linux veya tarayıcı denemesini ayrı ayrı belirt. Eski dokümanlardaki “tamamlandı” ibarelerini test kanıtı olarak kullanma.
