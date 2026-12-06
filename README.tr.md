# Atlas Panel

**Linux sunucunu tarayıcıdan yönet. Neyin değiştiğini gör. Desteklenen işlemleri geri al.**

Atlas Panel, tek bir Linux sunucusu için kendi sunucunda çalıştırabileceğin bir yönetim paneli. Sistem durumunu izle, systemd servislerini yönet, dosyaları düzenle ve aynı arayüzden terminal aç. Bir değişikliği geri alman gerektiğinde denetim kaydında işlemi kimin yaptığını ve geri almanın neleri etkileyeceğini görebilirsin.

[22 saniyelik demoyu izle](docs/media/atlas-demo-tr.mp4?raw=true) · [Linux VM’de dene](#atlası-dene) · [English](README.md)

[![Atlas Panel’de bir systemd servis işleminin geri alma önizlemesi](docs/media/atlas-demo.jpg)](docs/media/atlas-demo-tr.mp4?raw=true)

Demo, gerçek arayüzde bir test servisini durdurmayı, işlemi denetim kaydında bulmayı ve servisi önceki durumuna döndürmeyi gösteriyor.

## Atlas ile neler yapabilirsin?

- **Sunucunu yönet.** CPU, bellek, disk ve ağ kullanımını izle. systemd servislerini başlat, durdur, yeniden başlat, etkinleştir veya devre dışı bırak.
- **Dosyalarla ve terminalle çalış.** Hesabına ayrılan Linux çalışma alanında dosyaları aç, düzenle ve aktar. Tarayıcı terminalini hesabının Linux kimliğiyle kullan.
- **Değişiklikleri izle ve geri al.** İşlemi hangi hesabın yaptığını gör. Desteklenen dosya ve servis işlemlerini önizleyip geri al. Bir klasör kopyasını tek işlemde geri alabilirsin.

Atlas, Go uygulamasını, SQLite’ı ve web arayüzünü tek bir çalıştırılabilir dosyada sunar. Panel sınırlı yetkilerle çalışır. systemd ve çalışma alanı işlemlerini, imzalı bir Unix soketi üzerinden ayrı bir yardımcı süreç yürütür. Servis değişiklikleri süreli root modu gerektirir. [Mühendislik haritası](docs/engineering-map.md)

## Atlas’ı dene

systemd kullanan bir Linux test VM’si kullan. Depo kökünden derlemek için **Go 1.26 veya üzeri**, Linux dosya çalışma alanları için **Landlock ABI 3 veya üzeri** gerekir.

```sh
scripts/build.sh
sudo scripts/install.sh
sudo journalctl -u atlas-panel -n 50 --no-pager
```

VM’nin `2024` portundaki HTTPS adresini aç. İlk yöneticiyi oluşturmak için panel günlüğündeki tek kullanımlık kurulum kodunu gir. Atlas varsayılan olarak kendinden imzalı bir sertifika üretir. Panele özel ağ veya VPN üzerinden eriş. [Kurulum ve hesap kurtarma](KURULUM.md) · [Örnek yapılandırma](config.example.yaml)

## Önizleme durumu

Atlas, kopyalanan ve arşivden çıkarılan dosyaları toplu geri alma için yollarıyla takip eder. Bu dosyalarda sonradan yapılan düzenlemeler gözden kaçabilir. Toplu geri almayı onaylamadan önce etkilenen yolları incele ve düzenlediğin dosyaların kopyasını al.

Bir iş akışını yerelde denemek veya bir düzeltmeye katkıda bulunmak için geliştirme rehberine ve başlangıç görevlerine göz at. [Katkı rehberi](CONTRIBUTING.md) · [Başlangıç görevleri](docs/starter-issues.md) · [Playwright testleri](e2e/README.md)
