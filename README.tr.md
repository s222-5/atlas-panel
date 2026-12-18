# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**Linux sunucunu tarayıcıdan yönet. Desteklenen değişiklikleri doğrudan işlem geçmişinden geri al.**

[Kurulum](KURULUM.md) · [Karşılaştırma](#hangi-panel-hangi-iş-için) · [Teknik ayrıntılar](#teknik-ayrıntılar) · [Mimari](docs/engineering-map.tr.md) · [English](README.md)

Atlas, tek bir Linux sunucusunda çalışan bir web paneli. Kaynak kullanımını izleyebilir, systemd servislerini yönetebilir, dosyaları düzenleyebilir ve terminal açabilirsin.

## Yanlış servis mi durduruldu? Kim durdurmuş?

Bakım sırasında siten erişilemez oldu. Servis listesine baktın, `nginx.service` çalışmıyor. Servis Atlas üzerinden durdurulduysa süper kullanıcı, işlem geçmişinde hangi hesabın servisi ne zaman durdurduğunu görebilir. Diğer kullanıcılar kendi işlemlerini görür.

İlgili kayıtta **Geri Al**’ı seç, önizlemede servis adını kontrol et ve onayla. Servis tekrar çalışmaya başlar. Servis durumunu değiştirmek için süreli root modu gerekir.

![Test sunucusunda bir servis değişikliğini geri almadan önce Atlas’ın gösterdiği onay ekranı](docs/media/atlas-demo.jpg)

**Peki, kopyaladığın dosyayı sonradan biri düzenlediyse?** Kopyalama işlemini geri almak, o kişinin çalışmasını da silerdi. Atlas dosyanın içeriğini kopyalama anındaki kayıtla karşılaştırır. İçerik değişmişse varsayılan olarak silme işlemini durdurur. Onay verdiğinde kontrolü tekrar yapar.

Geri alma yalnızca desteklenen panel işlemlerini kapsar. Terminal komutlarını geri alamazsın. Verilerini ayrıca yedekle.

[22 saniyelik servis demosunu izle](docs/media/atlas-demo-tr.mp4?raw=true)

## Hangi panel hangi iş için?

| İhtiyacın | Nereden başlamalı? |
| --- | --- |
| Birden fazla sunucuyu yönetmek ve servis günlüklerini incelemek | **Cockpit** çoklu sunucu özelliği açıksa [SSH ile birden fazla sunucuya](https://docs.cockpit-project.org/cockpit-guide/latest/guide/multi-host.html) bağlanabilir. [systemd günlüklerini](https://docs.cockpit-project.org/cockpit-guide/latest/guide/feature-journal.html) doğrudan gösterir. Atlas tek sunucuyu yönetir. |
| Bir yöneticinin yaptığı değişiklikleri araştırmak | **[Webmin](https://webmin.com/docs/modules/webmin-actions-log/)** işlem kayıtlarını kullanıcı, modül ve tarihe göre süzer. Dosya değişikliklerini ayrıntılı görmek için önceden kayıt açmak gerekir. |
| Uygulama kurmak, yedeklemek ve geri yüklemek | **[1Panel](https://1panel.pro/docs/v2/user_manual/appstore/installed/)** kurulu uygulamaları yönetir ve uygulama yedeklerini geri yükler. |
| Tek bir işlemi bulup geri almak | **Atlas** desteklenen servis ve dosya işlemlerini geçmiş kaydına bağlar. Örneğin bir kopyayı geri alırken sonradan yapılan düzenlemeyi fark ederse varsayılan olarak silmeyi durdurur. |

## Atlas’ı dene

[Adım adım kurulum ve sorun giderme](KURULUM.md) · [Hazır paketi indir](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

Özel ağda veya VPN arkasında **x86-64 Linux, systemd ve Landlock ABI 3+** kullanan boş bir test sanal makinesi seç. Hazır paket için Go gerekmez. Bu önizlemeyi üretim verileriyle kullanma.

1. Bilgisayarından SSH ile bağlan ve paketin SHA-256 değerini doğrula.
2. Paneli ilk açılıştan önce yalnızca sunucudan erişilecek şekilde ayarla ve kurucuyu çalıştır.
3. SSH tüneli üzerinden sertifikayı doğrula. Tek kullanımlık kodla 15 dakika içinde ilk hesabı oluştur.

Her kullanıcıya ayrı hesap aç. Root modu aynı hesabın diğer oturumlarında da geçerlidir.

## Teknik ayrıntılar

| Bileşen | Nasıl çalışır? |
| --- | --- |
| [Panel ve yardımcı süreç](docs/engineering-map.tr.md) | Go ile yazılan panel, gömülü arayüzü HTTPS üzerinden sunar. Panel, systemd isteklerini Unix soketi üzerinden imzalı mesajlarla ayrı bir yetkili sürece iletir. Her iki süreç de root modunu kontrol eder. |
| [İşlem geçmişi ve geri alma](docs/engineering-map.tr.md#durum-ve-yaşam-döngüsü) | Atlas, özet değerleriyle birbirine bağlanan işlem kayıtlarını ve geri alma bilgilerini SQLite’ta tutar. Dosya içeriklerini ayrı saklar. Her geri alma kaydı, ilgili işleme bağlıdır. |
| [Hesapların ayrılması](docs/engineering-map.tr.md#kimlik-ve-yetkiler) | Root modu açıkken bile dosya işlemleri ve terminal, hesaba bağlı Linux kullanıcısının yetkileriyle çalışır. Landlock, dosya işlemlerini yürüten süreci sınırlar. Bu kısıtlama terminale uygulanmaz. |

[Yapılandırma](config.example.yaml) · [API ve veri saklama rehberi](docs/development.tr.md) · [Testler ve doğrulama](docs/VERIFICATION.tr.md)

## Geri bildirim ve geliştirme

[Hata bildirirken](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) Atlas sürümünü, Linux dağıtımını ve hatayı tekrarlama adımlarını yaz. Türkçe veya İngilizce yazabilirsin. [Güvenlik sorunlarını özel olarak bildir](SECURITY.tr.md).

[Kurulum ve kurtarma](KURULUM.md) · [Katkı rehberi](CONTRIBUTING.tr.md) · [Tüm belgeler](docs/README.tr.md)

[MIT lisansı](LICENSE) · [Üçüncü taraf bildirimleri](THIRD_PARTY_NOTICES.tr.md)
