# Atlas Panel

**Linux sunucunun tamamı tek bir sade panelde.**

Atlas, kendi sunucunda çalışan bir web paneli. Tek bir Linux sunucusunun kaynak kullanımını izle, systemd servislerini yönet, dosyaları düzenle ve tarayıcıdan terminal aç.

[v0.1.0-preview.1 sürümünü indir](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) · [22 saniyelik demoyu izle](docs/media/atlas-demo-tr.mp4?raw=true) · [Kurulum](#atlası-dene) · [English](README.md)

[![Atlas işlem geçmişinde bir servis değişikliğinin geri alma önizlemesi](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-tr.mp4?raw=true)

**Yanlış servisi mi durdurdun?** İşlem geçmişinden servisi kimin durdurduğunu gör. **Geri Al** ile ne değişeceğini incele. Onayladığında servis yeniden başlar. Servis değişiklikleri için süreli root modu gerekir.

Desteklenen dosya işlemlerini de geri alabilirsin. Örneğin biri kopyaladığın dosyayı sonradan düzenlediyse Atlas varsayılan olarak dosyayı silmeden durur. Geri alma terminal komutlarını kapsamaz. Verilerini ayrıca yedekle.

## Atlas’ı dene

Özel ağ veya VPN üzerinden eriştiğin, systemd kullanan bir **x86-64 Linux test sanal makinesi** seç. Dosya çalışma alanları için Landlock ABI 3 veya üzeri gerekir. Üretim verilerini kullanma. Root modu aynı hesabın diğer oturumlarında da geçerli olduğu için her kullanıcıya ayrı hesap aç.

1. [Sürüm sayfasındaki Assets bölümünden](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) **linux-amd64.tar.gz** ile biten paketi ve **.sha256** dosyasını indir. Paket uygulamayı ve kurulum betiğini içerir. Go kurman gerekmez.
2. İki dosyanın bulunduğu dizinde şu komutları çalıştır.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
sudo bash scripts/install.sh
```

Kurulum betiği `atlas-panel` sistem hesabını oluşturur, paneli ve yetkili yardımcı süreci başlatır. İlk yönetici hesabı için tek kullanımlık kodu yalnızca senin görebildiğin bir terminalde oku.

```sh
sudo cat /run/atlas-panel-setup/setup.token
```

`https://<sunucu-ip>:2024` adresini aç ve kodu 15 dakika içinde gir. Atlas varsayılan olarak kendinden imzalı sertifika kullanır. Kurulum bitmeden kodun süresi dolarsa `sudo systemctl restart atlas-panel` komutunu çalıştırıp yeni kodu oku.

<details>
<summary>Kaynak koddan derleme</summary>

Go 1.26.12 veya üzeriyle sanal makinede depo kökünden çalıştır. Ardından yukarıdaki ilk yönetici adımlarını izle.

```sh
scripts/build.sh
sudo scripts/install.sh
```

</details>

## Geri bildirim ve geliştirme

[Hata bildirirken](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) Atlas sürümünü, Linux dağıtımını ve hatayı tekrarlama adımlarını yaz. Türkçe veya İngilizce yazabilirsin. [Güvenlik sorunlarını özel olarak bildir](SECURITY.md).

[Kurulum ve kurtarma](KURULUM.md) · [Katkı rehberi](CONTRIBUTING.md) · [Mimari](docs/engineering-map.md) · [Yapay zekâ ile geliştirme](AGENTS.md#task-guides) · [Doğrulama](docs/VERIFICATION.md)

[MIT lisansı](LICENSE) · [Üçüncü taraf bildirimleri](THIRD_PARTY_NOTICES.md)
