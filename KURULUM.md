# Atlas Panel kurulum ve bakım kılavuzu

## Gereksinimler

| Gereksinim | Açıklama |
| --- | --- |
| Sistem | Linux ve systemd |
| Dosya çalışma alanları | Landlock ABI 3 veya üzeri |
| Derleme | Go 1.26.12 veya üzeri. Önceden derlenmiş ikiliyle sunucuda Go gerekmez. |
| Ağ | Panel için varsayılan HTTPS adresi `:2024`. SSH, uzaktan kurulum için kullanılabilir. |

Panel tek bir sunucuyu yönetir. HTTPS erişimini sunucunun özel ağı veya VPN üzerinden sağlayın.

## Kurulum

Depo kökünden çalıştırın. Derleme adımı güncel kaynaktan yeni bir ikili üretir.

```sh
scripts/build.sh
sudo scripts/install.sh
```

Kurulum betiği `atlas-panel` sistem kullanıcısını oluşturur, ikiliyi `/usr/local/bin/atlas-panel` altına kurar ve iki systemd servisini etkinleştirip başlatır. Yapılandırma yoksa örneği `/etc/atlas-panel/config.yaml` olarak kopyalar. Veriler `/var/lib/atlas-panel` altında tutulur.

### Önceden derlenmiş ikiliyle kurulum

Aşağıdaki örnek x86-64 Linux içindir. ARM64 sunucuda `GOARCH=arm64` ve uygun çıktı adını kullanın.

```sh
mkdir -p dist
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -o dist/atlas-panel-linux-amd64 ./cmd/atlas-panel
```

Sunucuya ikiliyi, `scripts/install.sh` dosyasını, `systemd/` dizinini ve `config.example.yaml` dosyasını aynı dizin yapısıyla aktarın. Sunucudaki bu dizinden çalıştırın.

```sh
sudo env BIN="$PWD/dist/atlas-panel-linux-amd64" scripts/install.sh
```

## İlk giriş

```sh
sudo systemctl status atlas-panel atlas-panel-helper
sudo cat /run/atlas-panel-setup/setup.token
```

Kodu özel bir terminalde okuyun. Kod 15 dakika geçerlidir ve kullanıldığında silinir. Kurulum yarım kaldıysa `sudo systemctl restart atlas-panel` ile yeni kod alın.

`https://<SUNUCU_ADRESI>:2024` adresini açın. İlk süper kullanıcıyı oluşturmak için bu dosyadaki tek kullanımlık kurulum kodunu, bir kullanıcı adı ve parola girin. Panel, özel bir TLS sertifikası ve anahtarı verilmediyse kendinden imzalı bir sertifika üretir.

## Yapılandırma

Kurulumda kullanılan dosya [config.example.yaml](config.example.yaml) örneğine dayanır. Linux, sırasıyla `/etc/atlas-panel/config.yaml`, `/etc/atlas-panel/config.yml`, `./config.yaml` ve `./config.yml` dosyalarını arar ve ilk mevcut dosyayı yükler. Boş olmayan `ATLAS_*` ortam değişkenleri dosyadaki değerleri geçersiz kılar. Yorumları ayrı satıra yazın.

| Dosya anahtarı | Ortam değişkeni | Standart kurulum |
| --- | --- | --- |
| `listen_addr` | `ATLAS_LISTEN_ADDR` | `:2024` |
| `tls_cert_file`, `tls_key_file` | `ATLAS_TLS_CERT`, `ATLAS_TLS_KEY` | Boşsa otomatik sertifika üretimi |
| `data_dir` | `ATLAS_DATA_DIR` | `/var/lib/atlas-panel` |
| `socket_path` | `ATLAS_SOCKET_PATH` | `/var/run/atlas-panel/atlas-panel.sock` |
| `session_lifetime`, `inactivity_timeout` | `ATLAS_SESSION_LIFETIME`, `ATLAS_INACTIVITY_TIMEOUT` | `12h`, `30m` |
| `root_mode_default_duration` | `ATLAS_ROOT_MODE_DURATION` | `10m` |
| `undo_retention_days`, `undo_max_size_bytes` | `ATLAS_UNDO_RETENTION_DAYS`, `ATLAS_UNDO_MAX_SIZE` | 7 gün, 5 GiB |
| `log_level`, `language` | `ATLAS_LOG_LEVEL`, `ATLAS_LANGUAGE` | `info`, `en` |

Veri veya soket yolunu değiştirirken iki systemd birimindeki ortam değerlerini birlikte güncelleyin. Panel ilk açılışta IPC anahtarını üretir. Yardımcı süreç anahtar hazır olana kadar systemd tarafından yeniden denenir.

Üretimde her Atlas hesabı için ayrı bir Linux çalışma alanı kullanılır. Mevcut hesaplarda alan ilk dosya veya terminal erişiminde oluşturulabilir. Dosya yöneticisi ve terminal hesaba ait Linux kimliğiyle çalışır. Eski paylaşımlı dosyalar mevcut konumlarında kalır.

## Güncelleme

Yeni ikiliyi [kurulum adımlarındaki](#kurulum) komutlarla derleyin veya sunucuya aktarın. Servisleri durdurduktan sonra veri ve yapılandırmayı yedekleyin. Önceki sürüme dönmeniz gerekirse eski ikiliyi ve aynı yedekteki verileri birlikte kullanabilirsiniz.

```sh
sudo systemctl stop atlas-panel-helper atlas-panel
sudo tar -czf "/root/atlas-panel-$(date +%Y%m%d-%H%M%S).tar.gz" \
  -C / var/lib/atlas-panel etc/atlas-panel usr/local/bin/atlas-panel
sudo env BIN="$PWD/dist/atlas-panel-linux-amd64" scripts/install.sh
systemctl is-active atlas-panel
systemctl is-active atlas-panel-helper
curl --fail --silent --show-error https://panel.example.net:2024/api/health
```

`BIN` yolunu yeni ikiliye göre değiştirin. Sunucuda `scripts/build.sh` ile derlediyseniz `dist/atlas-panel` kullanın. Örnek alan adını sertifikanızla eşleşen sunucu adresiyle değiştirin. Kendinden imzalı sertifika kullanıyorsanız `curl --cacert` ile sertifika dosyasını belirtin. Çalışan panel `{"status":"ok"}` döndürür.

## Süper kullanıcıyı kurtarma

```sh
sudo systemctl stop atlas-panel-helper atlas-panel
sudo /usr/local/bin/atlas-panel rescue
sudo systemctl start atlas-panel atlas-panel-helper
```

Etkileşimli komut `RESET` onayını ister. Geçici bir parola ve kurtarma kodlarını bir kez gösterir, TOTP'yi kapatır, hesabın oturumlarını sonlandırır ve `RECOVERY_RESET` denetim kaydı ekler. İlk girişten sonra yeni parolanızı belirleyin ve TOTP'yi yeniden etkinleştirin. Veri dizinini değiştirdiyseniz `rescue` komutuna panelle aynı `ATLAS_DATA_DIR` değerini verin.

## Sunucudaki yollar

| Yol | İçerik |
| --- | --- |
| `/usr/local/bin/atlas-panel` | Panel ve yardımcı süreç ikilisi |
| `/etc/atlas-panel/config.yaml` | Yapılandırma |
| `/var/lib/atlas-panel/` | SQLite, IPC anahtarı, TLS dosyaları ve geri alma verileri |
| `/var/run/atlas-panel/` | systemd tarafından oluşturulan IPC soketi dizini |
| `/etc/systemd/system/atlas-panel.service` | Web paneli |
| `/etc/systemd/system/atlas-panel-helper.service` | Root yetkili yardımcı süreç |


### Servisleri yeniden başlatma

Paneli yeniden başlatmak için `sudo systemctl restart atlas-panel` yeterlidir. Kalıcı IPC anahtarını veya ikiliyi değiştirdiğinizde iki servisi birlikte `sudo systemctl restart atlas-panel atlas-panel-helper` ile başlatın. Paneli tamamen durdurmak helper’ı da durdurur. Soğuk açılışta iki servisin de hazır olduğunu kontrol edin. Her servis 30 saniyede en fazla 10 başlangıç kabul eder. Bu sınır aşılırsa önce arızayı inceleyin. Sorunu giderdikten ve pencere geçtikten sonra iki servisi birlikte başlatın.
