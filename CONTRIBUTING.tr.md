# Atlas Panel’e katkı

[English](CONTRIBUTING.md)

Atlas, Go ve SQLite kullanır. Web arayüzü ikili dosyaya gömülüdür. Çoğu Go ve tarayıcı testi geçici yerel sunucuda çalışır. Gerçek Linux davranışını systemd kullanan geçici bir Linux makinesinde doğrula. [Mimari harita](docs/engineering-map.tr.md)

## Yerel panel

[go.mod](go.mod) sürümünü kur ve depo kökünde çalıştır.

```sh
atlas_dev_dir="$(mktemp -d)"
ATLAS_DATA_DIR="$atlas_dev_dir" \
  ATLAS_SOCKET_PATH="$atlas_dev_dir/atlas-panel.sock" \
  ATLAS_FILE_ROOTS="$atlas_dev_dir" \
  ATLAS_LISTEN_ADDR=127.0.0.1:2024 \
  go run -mod=vendor ./cmd/atlas-panel
```

[Yerel paneli](https://127.0.0.1:2024) aç. Veri dizinindeki setup.token dosyasından tek kullanımlık kodu oku. Geçici hesap kullan. HTTPS sertifikası kendinden imzalıdır. Linux’ta dosya işlemleri için yardımcı süreç ve Landlock gerekir. İki platformda da geçici çalışma alanı için Playwright kullanabilirsin. [Kurulum](KURULUM.md) · [Tarayıcı testleri](e2e/README.md)

## Görev seçimi

[Mevcut sorunları](https://github.com/s222-5/atlas-panel/issues) ve [açık değişiklikleri](https://github.com/s222-5/atlas-panel/pulls) kontrol et. Gerekirse önerdiğin davranışı PR’da açıkla. [İlk katkı örneklerine](docs/starter-issues.tr.md) bak. İlgisiz düzenlemeleri ayrı tut.

Kararlılık aşamasında tekrarlanabilir hata örneği, regresyon testi, kurulum düzeltmesi ve iki dilde daha açık metinler değerlidir. Yetki, kalıcı veri, geri alma veya bağımlılık değişikliklerini önce yöneticiyle görüş. Özellik isteğinde kullanıcı sorununu ve gözlenebilir sonucu yaz. Sürüm taahhüdü verilmez.

Hassas olmayan hatalarda [formu](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) Türkçe veya İngilizce doldur. Commit, işletim sistemi, adımlar, beklenen ve gerçek sonuçları ekle. Geçici veri kullan. Kimlik bilgilerini ve sunucu ayrıntılarını kaldır.

## Kodlama asistanıyla çalışma

[Görev rehberlerinden](AGENTS.tr.md#görev-rehberleri) başla. Asistana sorunun tekrarını, beklenen sonucu ve [ilgili alanı](docs/engineering-map.tr.md) ver. Gizli günlükleri ve kimlik bilgilerini paylaşma. Farkı incele, ilgili kontrolleri tekrarla ve taklit ortamda yapılanları belirt. [Yerel kontroller ve kancalar](docs/atlas-agent-guardrails.tr.md) isteğe bağlıdır. Katkı için asistan veya kanca gerekmez.

## Doğrulama

Değişen Go dosyalarını biçimlendir ve CI kontrollerini uygula.

```sh
CGO_ENABLED=0 go build -mod=vendor ./...
go vet -mod=vendor ./...
go test -mod=vendor -race -count=1 ./...
```

Kullanıcı akışları için Node.js 24 ve kilitli Playwright bağımlılıklarını kullan.

```sh
cd e2e
npm ci --ignore-scripts
npx --no-install playwright install --only-shell chromium
npm test
```

Tek dosya için `npm test -- files.spec.js` çalıştır. Kurulu Chrome ve Linux bağımlılıkları [tarayıcı rehberinde](e2e/README.md) açıklanır.

## Değişiklik önerisi gönderme

[PR şablonunda](.github/pull_request_template.tr.md) kullanıcı etkisini, doğrulamayı ve kalan boşlukları anlat. Yararlıysa görüntü ekle. Yardımcı süreç, IPC ve hesap yalıtımında yetki sınırını ve varsa geçici Linux sonuçlarını belirt. Görüntü ve günlüklerden gizli bilgileri çıkar.

Geçen, başarısız ve çalıştırılmayan kontrolleri ayır. Go derlemesi systemd kurulumunu, tarayıcı testleri gerçek Linux hesap ayrımını doğrulamaz. Belge değişikliklerinde kaynak ve bağlantı incelemesi yeterli olabilir. Çalıştırmadığın testleri geçmiş gösterme.

Bakımı [s222-5](https://github.com/s222-5) yürütür. Genel sorular, tasarım kararları ve test kanıtlarını ilgili kayıt veya PR’da tut. Kapsam, birleştirme ve yayımlama kararlarını yönetici verir.
