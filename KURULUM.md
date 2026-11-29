# 🚀 Atlas Panel — Kurulum ve Çalıştırma Kılavuzu

Atlas Panel, Linux sunucular için Go ile geliştirilmiş, harici bağımlılığı olmayan (tüm frontend ve kütüphaneler tek ikili dosya içine gömülü) modern bir sunucu yönetim panelidir.

---

## 📋 Ön Gereksinimler

| Gereksinim | Açıklama |
| :--- | :--- |
| **İşletim Sistemi** | Herhangi bir modern Linux dağıtımı (Ubuntu 22+, Debian 12+, AlmaLinux 9+, Rocky 9+ vb.) |
| **Servis Yöneticisi** | systemd (zorunlu) |
| **Go Derleyicisi** | Go 1.22+ (yalnızca derleme yapılacak makinede gerekli) |
| **Ağ Portları** | `2024/tcp` (HTTPS panel), `22/tcp` (SSH — isteğe bağlı) |

---

## YÖNTEM 1: Sunucuda Sıfırdan Kurulum (Önerilen)

Proje dosyalarını doğrudan Linux sunucuya aktardıysanız ve sunucuda Go kuruluysa:

### 1. Proje dizinine girin

```bash
cd atlas-panel
```

### 2. Otomatik kurulum betiğini çalıştırın

```bash
sudo scripts/install.sh
```

Bu betik otomatik olarak şunları yapar:

- Projeyi derler → `dist/atlas-panel`
- İkili dosyayı `/usr/local/bin/atlas-panel` altına kopyalar
- Kısıtlı yetkili `atlas-panel` sistem kullanıcısını ve grubunu oluşturur
- Gerekli dizinleri oluşturur ve izinleri ayarlar:
  - `/var/lib/atlas-panel` — veritabanı ve uygulama verileri
  - `/var/run/atlas-panel` — IPC Unix soketi (setgid)
  - `/etc/atlas-panel` — yapılandırma dosyası
- Örnek yapılandırma dosyasını (`config.example.yaml`) kopyalar (mevcutsa ezmez)
- `atlas-panel.service` + `atlas-panel-helper.service` systemd birimlerini kurup etkinleştirir ve başlatır

---

## YÖNTEM 2: Kendi Bilgisayarınızda Derleyip Sunucuya Aktarma

Sunucuda Go derleyicisi kurmak istemiyorsanız, ikili dosyayı kendi bilgisayarınızda (Mac / Linux / Windows) derleyip sunucuya gönderebilirsiniz.

### 1. Kendi bilgisayarınızda Linux için derleyin (Cross-Compile)

```bash
# x86_64 / Intel / AMD Linux sunucular için:
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/atlas-panel-linux-amd64 ./cmd/atlas-panel

# ARM64 (Raspberry Pi, AWS Graviton vb.) sunucular için:
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o dist/atlas-panel-linux-arm64 ./cmd/atlas-panel
```

### 2. Gerekli dosyaları sunucuya kopyalayın

`SUNUCU_IP` ve `kullanıcı` kısımlarını kendi değerlerinizle değiştirin:

```bash
scp dist/atlas-panel-linux-amd64 \
    config.example.yaml \
    scripts/install.sh \
    systemd/atlas-panel.service \
    systemd/atlas-panel-helper.service \
    kullanıcı@SUNUCU_IP:/tmp/
```

### 3. Sunucuya SSH ile bağlanıp kurulumu tamamlayın

```bash
ssh kullanıcı@SUNUCU_IP
```

Sunucu üzerinde şu komutları sırasıyla çalıştırın:

```bash
# İkili dosyayı yerine kopyalayıp çalıştırma izni verin
sudo cp /tmp/atlas-panel-linux-amd64 /usr/local/bin/atlas-panel
sudo chmod +x /usr/local/bin/atlas-panel

# atlas-panel sistem kullanıcısını oluşturun
sudo groupadd --system atlas-panel 2>/dev/null || true
sudo useradd --system --gid atlas-panel --home-dir /var/lib/atlas-panel --shell /bin/bash atlas-panel 2>/dev/null || true
sudo usermod -aG tty atlas-panel 2>/dev/null || true

# Gerekli dizinleri oluşturun
sudo mkdir -p /var/lib/atlas-panel /etc/atlas-panel /var/run/atlas-panel
sudo chown atlas-panel:atlas-panel /var/lib/atlas-panel
sudo chown root:atlas-panel /var/run/atlas-panel
sudo chmod 2770 /var/run/atlas-panel

# Yapılandırma dosyasını kopyalayın (mevcutsa ezmez)
sudo cp -n /tmp/config.example.yaml /etc/atlas-panel/config.yaml

# systemd birimlerini kurun
sudo cp /tmp/atlas-panel.service /etc/systemd/system/
sudo cp /tmp/atlas-panel-helper.service /etc/systemd/system/
sudo systemctl daemon-reload

# Servisleri etkinleştirip başlatın
sudo systemctl enable --now atlas-panel atlas-panel-helper
```

---

## 🔑 İlk Kurulum ve Süper Kullanıcı Oluşturma

Servisler ilk kez başladığında, güvenlik için **tek kullanımlık bir kurulum token'ı** üretilir.

### 1. Token'ı sunucu loglarından alın

```bash
sudo journalctl -u atlas-panel -n 30 --no-pager
```

Çıktıda şöyle bir satır göreceksiniz:

```text
Atlas first-run setup.
Open the panel and use this one-time token:

    xxxx-xxxx-xxxx-xxxx-xxxx
```

### 2. Tarayıcınızdan panele gidin

```
https://<SUNUCU_IP>:2024
```

> **Not:** Self-signed sertifika kullanıldığı için tarayıcı "Güvenli Değil" uyarısı verecektir.
> **Chrome:** "Gelişmiş" → "... adresine ilerle (güvenli değil)" seçeneğine tıklayın.
> **Firefox:** "Gelişmiş..." → "Riski Kabul Et ve Devam Et" düğmesine basın.

### 3. İlk süper kullanıcıyı oluşturun

Ekrandaki kurulum sihirbazına şunları girin:

- Terminalden aldığınız **tek kullanımlık token**
- Belirleyeceğiniz **kullanıcı adı**
- Belirleyeceğiniz **parola**
- Tercih ettiğiniz **dil** (Türkçe / İngilizce)

---

## ⚙️ Yapılandırma

Yapılandırma dosyası: `/etc/atlas-panel/config.yaml`

Tüm ayarlar isteğe bağlıdır. Ortam değişkenleri (`ATLAS_*`) config dosyasını **ezer**.

| Ortam Değişkeni | Config Anahtarı | Varsayılan | Açıklama |
| :--- | :--- | :--- | :--- |
| `ATLAS_LISTEN_ADDR` | `listen_addr` | `:2024` | Dinleme adresi (HTTPS) |
| `ATLAS_TLS_CERT` / `ATLAS_TLS_KEY` | `tls_cert_file` / `tls_key_file` | boş → self-signed | TLS sertifika/anahtar yolu |
| `ATLAS_DATA_DIR` | `data_dir` | `/var/lib/atlas-panel` | Veri dizini |
| `ATLAS_SOCKET_PATH` | `socket_path` | `/var/run/atlas-panel/atlas-panel.sock` | IPC soket yolu |
| `ATLAS_SESSION_LIFETIME` | `session_lifetime` | `12h` | Oturum ömrü |
| `ATLAS_INACTIVITY_TIMEOUT` | `inactivity_timeout` | `30m` | İşlem yapılmazsa oturum süresi |
| `ATLAS_ROOT_MODE_DURATION` | `root_mode_default_duration` | `10m` | Root modu varsayılan süresi |
| `ATLAS_UNDO_RETENTION_DAYS` | `undo_retention_days` | `7` | Geri alma verisi saklama süresi |
| `ATLAS_LANGUAGE` | `language` | `en` | Varsayılan dil (`en` / `tr`) |

---

## 🛠️ Günlük Yönetim ve Servis Komutları

| İşlem | Komut |
| :--- | :--- |
| Servis durumunu görme | `sudo systemctl status atlas-panel atlas-panel-helper` |
| Servisleri yeniden başlatma | `sudo systemctl restart atlas-panel atlas-panel-helper` |
| Canlı logları izleme | `sudo journalctl -u atlas-panel -f` |
| Helper loglarını izleme | `sudo journalctl -u atlas-panel-helper -f` |
| Servisleri durdurma | `sudo systemctl stop atlas-panel atlas-panel-helper` |
| Servisleri devre dışı bırakma | `sudo systemctl disable atlas-panel atlas-panel-helper` |

---

## 🔄 Güncelleme

Yeni bir sürümü yüklemek için:

### Mac/PC üzerinde derleme yapılıyorsa:

```bash
# 1. Yeni sürümü derleyin (kendi bilgisayarınızda)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/atlas-panel-linux-amd64 ./cmd/atlas-panel

# 2. Dosyayı sunucuya gönderin
scp dist/atlas-panel-linux-amd64 kullanıcı@SUNUCU_IP:/tmp/

# 3. Sunucuya bağlanıp güncelleyin
ssh kullanıcı@SUNUCU_IP "\
  sudo systemctl stop atlas-panel atlas-panel-helper && \
  sudo cp /tmp/atlas-panel-linux-amd64 /usr/local/bin/atlas-panel && \
  sudo chmod +x /usr/local/bin/atlas-panel && \
  sudo systemctl restart atlas-panel atlas-panel-helper"
```

### Sunucu üzerinde derleme yapılıyorsa:

```bash
cd atlas-panel
git pull
sudo scripts/install.sh
```

---

## 🚨 Acil Durum: Süper Kullanıcı Parolasını Sıfırlama

Panel şifrenizi veya 2FA kodunuzu kaybederseniz, sunucunun kendi terminalinden kurtarma işlemi yapabilirsiniz:

```bash
# 1. Paneli durdurun
sudo systemctl stop atlas-panel

# 2. Kurtarma komutunu çalıştırın
sudo /usr/local/bin/atlas-panel rescue

# 3. Paneli yeniden başlatın
sudo systemctl start atlas-panel
```

Bu komut şunları yapar:

- 24 karakterlik tek kullanımlık yeni bir parola üretir ve terminalde **bir kez** gösterir
- 2FA (TOTP) ayarını sıfırlar
- Tüm aktif oturumları ve root oturumlarını sonlandırır
- 10 yeni kurtarma kodu üretir
- `RECOVERY_RESET` denetim kaydı düşer

> **Önemli:** İlk girişten sonra parolanızı ve TOTP 2FA'yı yeniden belirlemeyi unutmayın.

---

## 📁 Dizin Yapısı (Sunucu Üzerinde)

```
/usr/local/bin/atlas-panel          ← Ana ikili dosya (panel + helper)
/etc/atlas-panel/config.yaml        ← Yapılandırma dosyası
/var/lib/atlas-panel/               ← Veritabanı, IPC anahtarı, undo verileri
/var/run/atlas-panel/               ← Unix IPC soketi (setgid)
/etc/systemd/system/
  ├── atlas-panel.service           ← Web paneli servisi (yetkisiz kullanıcı)
  └── atlas-panel-helper.service    ← Root helper servisi (ayrıcalıklı)
```

---

## 🔒 Güvenlik Mimarisi (Özet)

- **Panel süreci** asla root olarak çalışmaz; kısıtlı `atlas-panel` kullanıcısıyla çalışır.
- **Root gerektiren işlemler** (servis başlatma/durdurma vb.) ayrı bir `helper` süreci tarafından gerçekleştirilir.
- Panel ile helper arasındaki iletişim, yerel Unix soketi üzerinden **HMAC-SHA256 imzalı** tipli mesajlarla yapılır.
- Paneldeki tüm işlemler (dosya, servis, terminal, oturum) denetim kaydına (`audit log`) yazılır; hiç kimse bu kayıtları silemez.
- Root modu süreli ve yeniden doğrulama gerektiren bir yetki yükseltme mekanizmasıdır (sudo benzeri).
