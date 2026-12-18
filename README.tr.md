# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**Linux sunucunu tarayıcıdan yönet. Servis ve dosya değişikliklerini aynı ekrandan incele ve geri al.**

[Kurulum](KURULUM.md) · [Yapay zekâ ile kur](KURULUM.md#yapay-zekâ-ile-kurulum) · [22 saniyelik demo](docs/media/atlas-demo-tr.mp4?raw=true) · [Teknik ayrıntılar](docs/README.tr.md#teknik-ayrıntılar) · [English](README.md)

## Yanlış servis mi durduruldu? Kim durdurmuş?

Bakım sırasında siten açılmıyor. Atlas’ta `nginx.service` durmuş görünüyor. Servis panelden durdurulduysa süper kullanıcı, **Denetim kaydı** ekranında hangi hesabın bunu ne zaman yaptığını görebilir.

Geri alınabilen bir kayıtta **Geri al**’ı seç. Önizlemede servis adını kontrol et. Onayladığında Atlas, systemd’den servisi başlatmasını ister. Sonucu Servisler ekranından kontrol edebilirsin.

![Atlas’ta bir test servisi için Geri Al onayı](docs/media/atlas-demo.jpg)

Atlas tek bir sunucuda çalışır. Aynı panelden kaynak kullanımını izleyebilir, dosyaları düzenleyebilir ve terminal açabilirsin.

## Atlas’ı dene

[**Adım adım kurulum**](KURULUM.md) · [Önizleme paketini indir](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

Özel ağında **x86-64 Linux** çalıştıran bir test sanal makinesi kullan. Kurulum rehberi, paneli internete açmadan SSH üzerinden bağlanmayı gösterir. Hazır paket için Go gerekmez.

**İlk denemede bir servisi durdurmana gerek yok.**

1. **Dosyalar → Yeni dosya** ile `deneme.txt` oluştur. **Kopyala** ile `kopya.txt` adıyla bir kopyasını oluştur.
2. **Denetim kaydı** ekranında kopyalama işlemini bul. **Geri al**’ı seçip önizlemeyi onayla.
3. Dosyalar’a dön. Özgün dosya yerinde kalmalı, kopya silinmiş olmalı.

Bir kez daha kopyala ve bu kez kopyayı düzenleyip kaydet. **Kopyalama** kaydında tekrar **Geri al**’ı seç. Atlas sonraki düzenlemeyi algıladığında çakışma uyarısı gösterir. **İptal**’i seçerek düzenlediğin kopyayı koru.

Bu önizlemeyi üretim verileriyle kullanma. Sunucuda systemd, dosya işlemleri için Landlock ABI 3+ gerekir.

Geri alma yalnızca desteklenen panel işlemlerini kapsar. Terminal komutlarını geri alamazsın. Ayrıca yedek tut. Servis değişiklikleri süreli root modu gerektirir. Bu yetki aynı hesabın oturumları arasında paylaşıldığı için ayrı hesaplar kullan.

[Diğer panellerle karşılaştır](docs/README.tr.md#hangi-panel-hangi-iş-için) · [Tüm belgeler](docs/README.tr.md) · [Katkıda bulun](CONTRIBUTING.tr.md)

[Hata bildir](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) · [Güvenlik bildirimi](SECURITY.tr.md) · [MIT lisansı](LICENSE) · [Üçüncü taraf bildirimleri](THIRD_PARTY_NOTICES.tr.md)
