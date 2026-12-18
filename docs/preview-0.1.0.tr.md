# Atlas Panel v0.1.0-preview.1

[English](preview-0.1.0.md)

Linux sunucunu tek bir panelden yönet.

Özel ağda systemd ve Landlock ABI 3+ kullanan geçici bir x86-64 Linux sanal makinesi seç. Gerçek hesap bilgilerini ve üretim verilerini kullanma.

## Önizleme paketini kurma

Arşivle doğrulama dosyasını aynı dizinde tut. Sadece özel ağdan erişilebilen test makinesinde aşağıdaki komutları çalıştır. Doğrulama başarısızsa dur.

```sh
sha256sum -c atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256 &&
tar -xzf atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz &&
cd atlas-panel-0.1.0-preview.1-linux-amd64 &&
./dist/atlas-panel version &&
sudo bash scripts/install.sh
```

Özel bir terminalde `sudo cat /run/atlas-panel-setup/setup.token` çalıştır. Sunucunun 2024 portundaki HTTPS adresinde ilk yöneticiyi oluştur. Kod 15 dakika geçerlidir. Kurulum bitmediyse paneli yeniden başlatıp yeni kod al. Kodu rapora ekleme.

## Deneme

1. Panoda CPU ve belleği kontrol et.
2. Root modunda geçici bir test servisini durdur. Etkin olmayan servisin listede kaldığını doğrula.
3. Geçmişte işlemi bul, Geri Al önizlemesini aç ve onayla. Servisin çalıştığını doğrula.

Ayrı hesaplar kullan. Boş sunucuya tam kurtarma ve eşzamanlı root oturumları hâlâ inceleniyor. Ayrıca yedek al. Hatalarda REVISION dosyasındaki sürümü, Linux dağıtımını, adımları ve beklenen sonucu yaz. Hassas konularda [güvenlik politikasını](../SECURITY.tr.md) izle.

## Kaynaktan derleme

Amaçlanan sürümün temiz kopyasında Go 1.26.12+, Git, Bash, tar ve govulncheck PATH üzerinde olmalı. `bash scripts/package-preview.sh` kaynağı ve Linux amd64 ikilisini tarar. Arşiv ve SHA256 dosyasını dist/ altına yazar. Özet, dosya bütünlüğünü denetler. Yayıncının kimliğini doğrulamaz.
