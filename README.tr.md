# Atlas Panel

**Linux sunucunun tamamı tek bir sade panelde.**

Tarayıcından servisleri yönet, dosyalara göz at, kaynak kullanımını izle, terminali aç ve desteklenen değişiklikleri geri al.

Açık kaynak · Kendi sunucunda çalışır · Tek çalıştırılabilir dosya · [MIT](LICENSE)

[22 saniyelik demoyu izle](docs/media/atlas-demo-tr.mp4?raw=true) · [Linux VM’de dene](#atlası-dene) · [English](README.md)

[![Atlas Panel’de bir systemd servis işleminin geri alma önizlemesi](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-tr.mp4?raw=true)

Demo, gerçek arayüzde bir test servisini durdurmayı, işlemi denetim kaydında bulmayı ve servisi önceki durumuna döndürmeyi gösteriyor.

## Atlas ile neler yapabilirsin?

- **Sunucunu yönet.** CPU, bellek, disk ve ağ kullanımını izle. systemd servislerini başlat, durdur, yeniden başlat, etkinleştir veya devre dışı bırak.
- **Dosyalarla ve terminalle çalış.** Hesabına ayrılan Linux çalışma alanında dosyaları aç, düzenle ve aktar. Tarayıcı terminalini hesabının Linux kimliğiyle kullan.
- **Değişiklikleri izle ve geri al.** İşlemi hangi hesabın yaptığını gör. Desteklenen dosya ve servis işlemlerini önizleyip geri al. Bir klasör kopyasını tek işlemde geri alabilirsin.

Atlas, Go uygulamasını, SQLite’ı ve web arayüzünü tek bir çalıştırılabilir dosyada sunar. Panel sınırlı yetkilerle çalışır. systemd ve çalışma alanı işlemlerini, imzalı bir Unix soketi üzerinden ayrı bir yardımcı süreç yürütür. Servis değişiklikleri süreli root modu gerektirir. [Mühendislik haritası](docs/engineering-map.md)

## Atlas’ı dene

systemd kullanan bir Linux test VM’si kullan. Depo kökünden derlemek için **Go 1.26.12 veya üzeri**, Linux dosya çalışma alanları için **Landlock ABI 3 veya üzeri** gerekir.

```sh
scripts/build.sh
sudo scripts/install.sh
sudo cat /run/atlas-panel-setup/setup.token
```

Kodu özel bir terminalde okuyun. Kod 15 dakika geçerlidir ve kullanıldığında silinir. Kurulum yarım kaldıysa `sudo systemctl restart atlas-panel` ile yeni kod alın.

VM’nin `2024` portundaki HTTPS adresini aç. İlk yöneticiyi oluşturmak için bu dosyadaki tek kullanımlık kurulum kodunu gir. Atlas varsayılan olarak kendinden imzalı bir sertifika üretir. Panele özel ağ veya VPN üzerinden eriş. [Kurulum ve hesap kurtarma](KURULUM.md) · [Örnek yapılandırma](config.example.yaml)

## Önizleme durumu

Atlas erken önizleme aşamasında. Şimdiki hedef kararlılık: hataları yeniden üretmek, çalışan iş akışlarını korumak ve özellikleri genişletmeden önce değişiklikleri doğrulamak. Değerlendirme için gözden çıkarılabilir bir test VM’si kullan.

Yeni dosya kopyalama, ZIP oluşturma ve arşiv açma işlemleri yazılan içeriğin özetini kaydeder. Varsayılan geri alma, içerik sonradan değişmişse durur. Kullanılabilir içerik özeti olmayan eski oluşturma kayıtları da çakışma verir; bu kayıtlar dosyanın güvenle silinebileceği anlamına gelmez. Zorla uygulama açık bir geçersiz kılma seçimidir. Geri alma, yedeklerin yerine geçmez ve dış süreçlerin eşzamanlı dosya değişikliklerine karşı atomik işlem garantisi sağlamaz.

## Katkıda bulun

Projenin bakımını [s222-5](https://github.com/s222-5) yürütüyor. Hataları yeniden üretmek, belgeleri düzeltmek ve odaklı regresyon testleri eklemek yararlı katkılardır. Başka bir katkıcının sonucunu tekrarlayabilmesi için denediğin commit’i ve ortamı belirt. İngilizce ve Türkçe bildirimler kabul edilir.

[Katkı rehberi](CONTRIBUTING.md) · [Başlangıç görevleri](docs/starter-issues.md) · [Açık konular](https://github.com/s222-5/atlas-panel/issues) · [Doğrulama](docs/VERIFICATION.md) · [Güvenlik bildirimi](SECURITY.md)

### Yapay zekâ destekli geliştirme

Bir kodlama asistanıyla çalışıyorsan önce [görev rehberlerinden](AGENTS.md#task-guides) uygun olanı seç. [Mühendislik haritası](docs/engineering-map.md) ilgili kodu ve testleri gösterir. Örneğin durdurulan bir servis listeden kayboluyorsa [hata düzeltme rehberiyle](.agents/skills/atlas-repair/SKILL.md) başla. Testte hatayı yeniden üret ve sonucu geçici bir Linux sanal makinesinde doğrula.

[İsteğe bağlı yerel kontroller](docs/atlas-agent-guardrails.md) · [Geliştirici rehberi](ATLAS_DEVELOPER_AND_AI_GUIDE.md)

## Lisans

Atlas’ın birinci taraf kodu [MIT lisansı](LICENSE) ile sunulur. Paketlenen bağımlılıkların kendi lisansları geçerlidir; [üçüncü taraf bildirimlerine](THIRD_PARTY_NOTICES.md) bak.
