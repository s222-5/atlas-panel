# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**Linux sunucunu tarayıcıdan yönet. Desteklenen değişiklikleri doğrudan işlem geçmişinden geri al.**

[Hızlı kurulum](#atlası-dene) · [Teknik ayrıntılar](#teknik-ayrıntılar) · [Mimari](docs/engineering-map.md) · [Önizleme sürümünü indir](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) · [English](README.md)

Atlas, tek bir Linux sunucusunda çalışan bir web paneli. Kaynak kullanımını izleyebilir, systemd servislerini yönetebilir, dosyaları düzenleyebilir ve terminal açabilirsin.

## Yanlış servis mi durduruldu? Kim durdurmuş?

Bakım sırasında siten erişilemez oldu. Servis listesine baktın, `nginx.service` çalışmıyor. Servis Atlas üzerinden durdurulduysa süper kullanıcı, işlem geçmişinde hangi hesabın servisi ne zaman durdurduğunu görebilir. Diğer kullanıcılar kendi işlemlerini görür.

İlgili kayıtta **Geri Al**’ı seç, önizlemede servis adını kontrol et ve onayla. Servis tekrar çalışmaya başlar. Servis durumunu değiştirmek için süreli root modu gerekir.

![Test sunucusunda bir servis değişikliğini geri almadan önce Atlas’ın gösterdiği onay ekranı](docs/media/atlas-demo.jpg)

**Peki, kopyaladığın dosyayı sonradan biri düzenlediyse?** Kopyalama işlemini geri almak, o kişinin çalışmasını da silerdi. Atlas dosyanın içeriğini kopyalama anındaki kayıtla karşılaştırır. İçerik değişmişse varsayılan olarak silme işlemini durdurur. Onay verdiğinde kontrolü tekrar yapar.

Geri alma yalnızca desteklenen panel işlemlerini kapsar. Terminal komutlarını geri alamazsın. Verilerini ayrıca yedekle.

[22 saniyelik servis demosunu izle](docs/media/atlas-demo-tr.mp4?raw=true)

## Teknik ayrıntılar

| Bileşen | Nasıl çalışır? |
| --- | --- |
| [Panel ve yardımcı süreç](docs/engineering-map.md) | Go ile yazılan panel, gömülü arayüzü HTTPS üzerinden sunar. Panel, systemd isteklerini Unix soketi üzerinden imzalı mesajlarla ayrı bir yetkili sürece iletir. Her iki süreç de root modunu kontrol eder. |
| [İşlem geçmişi ve geri alma](docs/engineering-map.md#state-and-lifecycle) | Atlas, özet değerleriyle birbirine bağlanan işlem kayıtlarını ve geri alma bilgilerini SQLite’ta tutar. Dosya içeriklerini ayrı saklar. Her geri alma kaydı, ilgili işleme bağlıdır. |
| [Hesapların ayrılması](docs/engineering-map.md#identity-and-privileges) | Root modu açıkken bile dosya işlemleri ve terminal, hesaba bağlı Linux kullanıcısının yetkileriyle çalışır. Landlock, dosya işlemlerini yürüten süreci sınırlar. Bu kısıtlama terminale uygulanmaz. |

[Yapılandırma](config.example.yaml) · [API ve veri saklama rehberi](ATLAS_DEVELOPER_AND_AI_GUIDE.md) · [Testler ve doğrulama](docs/VERIFICATION.md)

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

[Kurulum ve kurtarma](KURULUM.md) · [Katkı rehberi](CONTRIBUTING.md) · [Yapay zekâ ile geliştirme](AGENTS.md#task-guides)

[MIT lisansı](LICENSE) · [Üçüncü taraf bildirimleri](THIRD_PARTY_NOTICES.md)
