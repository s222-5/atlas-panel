# Linux sanal makinesine Atlas Panel kurulumu

[English](docs/install.md)

**v0.1.0-preview.1 · Linux x86-64 · systemd**. Özel ağında SSH ile erişebildiğin boş bir test sanal makinesi kullan. Aynı özel ağdaysan VPN gerekmez. Başka bir ağdan bağlanırken özel ağa erişmek için mevcut VPN bağlantını kullanabilirsin. Kurulumdan önce sanal makinenin anlık görüntüsünü al. Gerçek verilerini ve parolalarını kullanma. Atlas Linux sunucuda çalışır. Tarayıcıyı Mac, Windows veya Linux bilgisayarında açabilirsin.

## 1. Bilgisayarından sunucuya bağlan

**Sanal makinede** sudo yetkisi olan Linux hesabınla oturum aç. SSH erişimi etkin olmalı. Kullanıcı adını ve IP adresini öğrenmek için sanal makinenin terminalinde çalıştır.

```sh
whoami
hostname -I
```

**Kendi bilgisayarında** yeni bir terminal aç. Aşağıdaki komutta `KULLANICI_ADI` yerine `whoami` çıktısını, `SUNUCU_IP` yerine sanal makinenin bilgisayarından erişebildiğin özel IP adresini yaz. Aradaki `@` işaretini koru. Örneğin kullanıcı adın `deniz` ve adresin `192.168.56.10` ise komutun sonu `deniz@192.168.56.10` olur.

```sh
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:12024:127.0.0.1:2024 KULLANICI_ADI@SUNUCU_IP
```

1. İlk bağlantıda onay istenirse SSH anahtarının parmak izini sanal makine konsolundan doğrula. Eşleşiyorsa `yes` yazıp Enter’a bas.
2. **`password:` yazısını görürsen sanal makinedeki Linux hesabının parolasını gir ve Enter’a bas.** Yazarken ekranda harf veya yıldız görünmemesi normaldir. SSH anahtarı kullanıyorsan hesap parolası sorulmayabilir.
3. Komut satırı açılınca `whoami` ve `hostname` çalıştır. Kullanıcı ve makine adının hedef sunucuyla eşleştiğini kontrol et.

Oturumu açık tut. Bilgisayarındaki 12024 numaralı bağlantı noktası, SSH üzerinden sunucudaki 2024 numaralı bağlantı noktasına yönlendirilir. Sonraki komutları bu SSH oturumunda çalıştır. İki portu da internete açmana gerek yok.

## 2. Sunucuyu kontrol et

```sh
uname -m
ps -p 1 -o comm=
sudo -v
sudo ss -ltn 'sport = :2024'
command -v bash curl tar sha256sum openssl
```

İlk iki sonuç **x86_64** ve **systemd** olmalı. 2024 portunda dinleyen bir süreç olmamalı. Her araç için bir yol görünmeli. Eksik araçları dağıtımının paket yöneticisiyle kur. Kurucu ayrıca standart Linux hesap yönetimi araçlarını kullanır. Dosya çalışma alanları için konuk çekirdekte **Landlock ABI 3 veya üzeri** etkin olmalı. Bu komutlar Landlock desteğini sınamaz.

**2024 portu doluysa** — Yalnızca sütun başlıkları görünüyorsa bu kontrolde dinleyici bulunmadı. Bir `LISTEN` satırı varsa 3. adıma geçmeden önce işlemi belirle.

```sh
sudo ss -ltnp 'sport = :2024'
systemctl is-active atlas-panel atlas-panel-helper
```

Çıktıda `Process` sütununa bak. İkinci komut sırasıyla panelin ve yardımcı sürecin durumunu gösterir.

- `atlas-panel` görünüyorsa zaten çalışan bir kurulum var. İlk kurulum adımlarını uygulama. Mevcut sürümü `/usr/local/bin/atlas-panel version` ile öğren. Yalnızca yükseltme yapmak istiyorsan güncelleme bölümünü izle. Sıfırdan denemek için Atlas kurulmamış bir sanal makine seç.
- Başka bir süreç varsa onu durdurma. 2024 portu boş olan bir test makinesi kullan.
- `*:2024` tüm arayüzlerde dinleme anlamına gelir. SSH tüneli mevcut dinleyicinin erişimini kısıtlamaz. Bu rehberdeki yeni kurulum yalnızca `127.0.0.1:2024` üzerinde dinler.

## 3. Paketi indir ve doğrula

[Sürüm paketinde](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) uygulama ve kurucu bulunur. Go kurman gerekmez. Sunucu GitHub’a erişebiliyorsa **3A** yolunu kullan. Bağlantı kurulamıyorsa (örneğin `curl: (7)`) **3B** yolunu kullan. İki yöntemden biri yeterli.

### 3A. Sunucudan doğrudan indir

SSH oturumunda çalıştır. Başarılıysa 3B’yi atla ve aşağıdaki doğrulama sonucuna bak.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
url=https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1
work=$(mktemp -d) &&
cd "$work" &&
curl -fLSsO "$url/$pkg.tar.gz" &&
curl -fLSsO "$url/$pkg.tar.gz.sha256" &&
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
./dist/atlas-panel version
```

### 3B. Bilgisayarından SSH ile aktar

**1. Sunucudaki açık SSH oturumunda** boş bir dizin oluştur. Ekrana yazılan yolu kopyala ve oturumu açık tut.

```sh
work=$(mktemp -d) && cd "$work" && pwd
```

**2. Kendi bilgisayarının tarayıcısında** iki dosyayı da indir. Arşivi açmadan, dosya adlarını değiştirmeden aynı klasörde tut.

- [atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz](https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1/atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz)
- [atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256](https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1/atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256)

**3. Mac veya Linux bilgisayarında yeni bir terminal sekmesi aç.** Aşağıdaki örnekte `KULLANICI_ADI@SUNUCU_IP` yerine SSH bağlantısında kullandığın hesabı ve adresi yaz. `/tmp/tmp.ABC1234567/` yerine 1. adımda kopyaladığın yolu sonuna `/` ekleyerek yaz. Dosyalar başka klasördeyse Downloads yolunu değiştir.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
cd "$HOME/Downloads" &&
scp "$pkg.tar.gz" "$pkg.tar.gz.sha256" KULLANICI_ADI@SUNUCU_IP:/tmp/tmp.ABC1234567/
```

Parola sorulursa sunucudaki Linux hesabının parolasını gir. Yazarken karakterler görünmez. İki dosyanın aktarımı da başarıyla tamamlanmadan devam etme.

**4. İlk SSH sekmesine dön.** Geçici dizindeyken paketi doğrula ve aç.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
./dist/atlas-panel version
```

### Her iki yöntem için beklenen sonuç

**OK** ve **atlas-panel 0.1.0-preview.1** çıktılarını görmelisin. Hata veya uyuşmazlık varsa devam etme. Sağlama toplamı dosya bozulmasını saptar, yayıncının kimliğini doğrulamaz. Açılan dizinde kal.

## 4. SSH üzerinden erişim için kur

Varsayılan ayar tüm ağ arayüzlerini dinler. **İlk açılıştan önce** erişimi sunucunun kendisiyle sınırla. Komut mevcut config.yaml dosyasının üzerine yazmaz. Durursa devam etmeden önce mevcut kurulumu incele.

```sh
sudo install -d -m 0755 /etc/atlas-panel &&
sudo bash -C -c 'echo "listen_addr: 127.0.0.1:2024" > /etc/atlas-panel/config.yaml' &&
sudo bash scripts/install.sh
```

Kurucu bu ayarı korur, atlas-panel sistem hesabını oluşturur, uygulamayı /usr/local/bin altına yerleştirir ve web paneliyle root yetkili yardımcı süreci başlatır. Panel verileri /var/lib/atlas-panel altında tutulur.

## 5. Kurulumu doğrula

```sh
systemctl is-active atlas-panel
systemctl is-active atlas-panel-helper
sudo ss -ltn 'sport = :2024'
sudo curl -fsS --noproxy '*' --cacert /var/lib/atlas-panel/tls/cert.pem https://127.0.0.1:2024/api/health
```

İki servis de **active** olmalı. **127.0.0.1:2024** ve **{"status":"ok"}** sonuçlarını kontrol et. Sağlık sorgusu web panelini sınar. Çalışma alanını ayrıca dosya işlemiyle dene. Sunucu sertifikasının parmak izini görüntüle.

```sh
sudo openssl x509 -in /var/lib/atlas-panel/tls/cert.pem -noout -fingerprint -sha256
```

## 6. İlk yönetici hesabını oluştur

Bilgisayarındaki tarayıcıda **https://127.0.0.1:12024** adresini aç. Varsayılan sertifika kendinden imzalıdır. Kabul etmeden önce tarayıcıdaki sertifikanın SHA-256 parmak izini SSH çıktısıyla karşılaştır. Eşleşmeyi doğrulayamıyorsan dur. Tek kullanımlık kurulum kodunu özel bir terminalde oku.

```sh
sudo cat /run/atlas-panel-setup/setup.token
```

Kodu 15 dakika içinde gir. En az 3 karakterli bir kullanıcı adı ve en az 12 karakterli benzersiz bir parola seç. Süper kullanıcıyı oluştur. Kodu paylaşma veya ekran görüntüsüne ekleme. Geçici root modu aynı hesabın diğer oturumlarında da geçerli olduğu için her kullanıcıya ayrı hesap aç.

## 7. İlk deneme ve tekrar bağlanma

CPU ve bellek değerlerine bak. Dosyalar bölümünde önemsiz bir metin dosyasını kopyala. İşlem geçmişinden kopyalama kaydını bul ve Geri Al önizlemesini aç. Onaydan sonra yalnızca kopyanın silindiğini kontrol et. Deneme için SSH servisini durdurma. Çıkış yaptıktan sonra SSH oturumunu kapat. Tekrar bağlanmak için 1. adımı tekrarla ve aynı yerel adresi aç. Atlas sunucuda çalışmaya devam eder.

## Sorun giderme

```sh
sudo systemctl status atlas-panel atlas-panel-helper --no-pager
sudo journalctl -u atlas-panel -u atlas-panel-helper -b -n 50 --no-pager
```

| Belirti | Ne yapmalı? |
| --- | --- |
| Yerel adres açılmıyor | SSH oturumunu açık tut. Bilgisayarda 12024 doluysa tünelde ve tarayıcıda yalnızca bu portu değiştir. Sunucuda 2024 doluysa kurulumu durdur ve hangi uygulamanın kullandığını bul. |
| Kodun süresi doldu | Yalnızca ilk kurulum tamamlanmadıysa `sudo systemctl restart atlas-panel` çalıştır ve yeni kodu oku. Hesap oluşturulduysa kullanıcı adı ve parolanla giriş yap. |
| Panel açılıyor ama dosyalar açılmıyor | Yardımcı süreci, konuk çekirdeğin Landlock desteğini ve kullanıcı çalışma alanını kontrol et. Yalıtımı devre dışı bırakma. |
| Servis sürekli yeniden başlıyor | Günlükteki ilk hatayı incele. Aşağıdaki servisleri yeniden başlatma bölümüne bak. |

Günlükleri paylaşmadan önce kişisel bilgileri ve gizli değerleri çıkar. Deneme kurulumunu tamamen geri almak için kurulumdan önceki sanal makine görüntüsüne dön. Görüntü alındıktan sonraki değişiklikler kaybolur.

## Kaynaktan derleme

Hazır paket yerine seçtiğin sürümün temiz kaynak kodunu kullanabilirsin. Hedef Linux makinesinde Go 1.26.12 veya üzeri gerekir. Depo kökünden 3. adım yerine şu komutları çalıştır, ardından 4. adıma geç.

```sh
go version
bash scripts/build.sh
```

## Yapılandırma

Bu rehberde yalnızca `listen_addr` değeri `127.0.0.1:2024` olarak ayarlandı. Aşağıdaki tablo standart değerleri gösterir. Tam yapılandırma dosyası [config.example.yaml](config.example.yaml) örneğine dayanır. Linux, sırasıyla `/etc/atlas-panel/config.yaml`, `/etc/atlas-panel/config.yml`, `./config.yaml` ve `./config.yml` dosyalarını arar ve ilk mevcut dosyayı yükler. Boş olmayan `ATLAS_*` ortam değişkenleri dosyadaki değerleri geçersiz kılar. Yorumları ayrı satıra yazın.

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

Yeni paketin adresini ve sürümünü kullanarak 3. adımdaki doğrulamayı ve arşiv açma işlemini tekrarla. Kullanıcıların Linux ev dizinlerini ayrıca yedekle. Hesap eşlemelerini korumak için sanal makinenin anlık görüntüsünü de al. Yedeklerde gizli bilgiler bulunur. Boş sunucuya tam geri yükleme henüz doğrulanmadı.

Yeni paketin açıldığı dizinde aşağıdaki komutlar iki servisi durdurur, eski panel verilerini, yapılandırmayı, çalıştırılabilir dosyayı ve servis tanımlarını yedekler. Yedekleme başarılıysa kurulumu başlatır.

```sh
sudo systemctl stop atlas-panel-helper atlas-panel &&
sudo tar -czf "/root/atlas-panel-$(date +%Y%m%d-%H%M%S).tar.gz" \
  -C / var/lib/atlas-panel etc/atlas-panel usr/local/bin/atlas-panel \
  etc/systemd/system/atlas-panel.service etc/systemd/system/atlas-panel-helper.service &&
sudo bash scripts/install.sh
```

5. adımdaki kontrolleri tekrarla. Özel adres veya sertifika kullanıyorsan URL ve sertifika yolunu buna göre değiştir.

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

## Yapay zekâ ile kurulum

Codex veya terminal erişimi olan başka bir asistana aşağıdaki kutunun tamamını kopyala. SSH erişimini önceden ayarla. Asistan hedefi bilmiyorsa test makinesinin SSH adını vermen yeterli. Parolanı veya özel anahtarını sohbete yapıştırma.

```text
Atlas Panel v0.1.0-preview.1 sürümünü yalnızca belirttiğim boş Linux test
makinesine kur. Hedef belirsizse SSH adını sor. Bilgisayarımı veya başka
bir sunucuyu kendiliğinden hedef seçme.

Şu sürüme ait rehberin 1–5. adımlarını izle:
https://github.com/s222-5/atlas-panel/blob/b18b45de18c8d7edb96ddc75134cf33c23e4e599/KURULUM.md

Önce hedefi, x86-64 Linux ve systemd desteğini, gerekli araçları, 2024
portunu ve mevcut Atlas kurulumunu kontrol et. Mevcut hesap, servis,
yapılandırma veya veri varsa dur. Yükseltme, silme veya sıfırlama yapma.
Sunucuya erişimin yoksa sadece uygulayabileceğim adımları göster.

Resmî paketin SHA-256 değerini ve sürümünü doğrula. Kurucuyu incele.
Hedefi ve sistemde yapılacak değişiklikleri özetle. Bu hedefte sudo ile
kurulum için açık iznim yoksa izin iste. İlk açılıştan önce paneli
127.0.0.1:2024 ile sınırla. Güvenlik duvarını değiştirme.
Bir kontrol başarısız olursa dur ve nedenini bildir.

İki servisi, dinleme adresini ve TLS doğrulamalı /api/health yanıtını
kontrol et. Kurulum kodunu okuma, parola isteme ve hesap oluşturma.
Sonuçları, eksik kontrolleri, sertifika parmak izini, bilgisayarımda
kullanacağım SSH tüneli komutunu ve yerel panel adresini ver.
İlk yönetici hesabını kendim oluşturacağım.
```

**Sana kalan adım** — Tünel açıksa aynı komutu tekrar çalıştırma. [6. adımda](#6-ilk-yönetici-hesabını-oluştur) sertifikayı doğrula ve tek kullanımlık kodu kendi terminalinden okuyup doğrudan panele gir. Ardından [ilk denemeyi](#7-ilk-deneme-ve-tekrar-bağlanma) yap.
