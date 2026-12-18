# Atlas Panel tarayıcı regresyon testleri

[English](README.en.md)

## Çalıştırma

Go sürümünün tabanı `go.mod` içinde tanımlıdır. CI, Node.js 24 ve Playwright
kilit dosyasına karşılık gelen Chromium sürümünü kullanır. Depo kökünden çalıştırın.

```sh
cd e2e
npm ci --ignore-scripts --registry=https://registry.npmjs.org
npx --no-install playwright install --only-shell chromium
npm test
```

GitHub’ın geçici Ubuntu çalıştırıcısında tarayıcı kütüphaneleri için kurulum
komutu `--with-deps` ile çalışır. Uyumlu bir Chrome zaten kuruluysa yerelde
`ATLAS_E2E_USE_SYSTEM_CHROME=1 npm test` kurulmuş olan tarayıcı sürümünü
kullanır. Tek dosya için `npm test -- files.spec.js`, test listesini görmek
için `npm test -- --list` çalıştırın.

`npm run report` HTML raporunu açar. Başarısız senaryoların ekran görüntüleri
ve izleri `test-results/` altında tutulur. İz için
`npx --no-install playwright show-trace <trace.zip>` kullanın. Testler tek
worker ile ve otomatik yeniden deneme olmadan çalışır. Tek test 45 saniye,
tüm koşu sekiz dakika ile sınırlıdır.

## Yalıtım ve bakım

- Playwright, koşu başında test fikstürü ikilisini derler. Her senaryo rastgele
  bir loopback HTTPS portu, geçici SQLite veritabanı, dosya kökü, aktarım ve
  undo dizinleri ile başlar. Fikstür üretim yapılandırmasını okumaz. Jeton
  ve parolalar sadece kullan-at test hesaplarına aittir.
- Fikstür, gerçek gömülü arayüzü ve HTTP işleyicilerini sunar. Servis
  istekleri imzalı geçici Unix soketinden bellek içi runner’a gider.
  Yardımcı yok senaryosu aynı IPC istemcisini eksik sokete yönlendirir.
- Test sunucusu terminal WebSocket yükseltmesini engeller. Terminal
  arayüzünde bağlantı yaşam döngüsü Playwright ile taklit edilir. Mevcut
  Go testleri arasında ayrı bir PTY testi bulunur.
- Worker’ın stdin borusu kapanınca sunucu kapanır. Kapanma gecikirse yalnız
  o senaryonun alt süreci durdurulur. Fikstür geçici dizinleri siler.
  Kendinden imzalı TLS yalnız test bağlamında kabul edilir.
- Tarayıcı dış HTTP isteklerini engeller. Beklenen HTTP hataları senaryoda
  metot, rota ve durum koduyla tanımlanır ve sonuçları doğrulanır. Tanılama
  beklenmeyen HTTP, ağ ve konsol hatalarını bildirir. Fikstür hesabının
  yapılandırılmış kök dışındaki ev dizini sorgusu ve Chromium’un indirme
  navigasyonu istisnası dar kapsamlıdır. Harici yazı tipi istisnası yoktur.
- Görünür adlar, erişilebilir roller ve etiketler tercih edilir. Etiketsiz
  metrikler ve dosya bölmeleri için mevcut tanımlayıcılar kullanılır.
  Ekran görüntüleri tanılama içindir. Görsel referans karşılaştırması yoktur.

## Kapsam matrisi

| Alan | Korunan senaryolar | Kalan kapsam |
| --- | --- | --- |
| Kimlik | İlk kurulum, yanlış ve tekrar kullanılan jeton, hatalı giriş, geçerli giriş, yenileme, çıkış, oturum iptali, oturumsuz HTTP reddi, CSRF, çerez öznitelikleri, TOTP kurma, giriş, kapatma ve kurtarma kodunun ikinci kullanımının reddi | Oturum zaman aşımı, hız sınırı, toplu iptal ve root için TOTP tarayıcıda yok. |
| Rol ve root | Superuser ve normal kullanıcı, hesap yönetimi UI/API kapısı, farklı hesaplar arasında root yalıtımı, aynı hesabın oturumları arasında root durumunun paylaşılması, çıkış sonrası devam, elle bitirme, sunucu zaman aşımı, ayrıcalıksız servis reddi | Admin/operator/viewer matrisi ve işletim sistemi kimliğiyle dosya yalıtımı doğrulanmadı. |
| Kontrol paneli | Gerçek CPU/RAM/ağ gösterimi, helper yokken servis hatası, geçici metrik arızasında uyarı ve toparlanma, hızlı gezinme | Uzun kesintiler, grafik ayrıntıları ve donanım çeşitleri kapsam dışı. |
| Dosyalar | Dizin ve dosya oluşturma, gezinme, düzenleme/kaydetme, yeniden adlandırma, arama, kopyalama, taşıma, çift panel, yükleme ve indirmede bayt eşitliği, çöpe taşıma ve hem geri alma hem de çöp kutusu arayüzünden geri yükleme | Arşivler, medya, izin/sahip, büyük dosya ve kesinti sonrası aktarım, çoklu seçim, sürükle-bırak ve çift paneller arası doğrudan kısayollar kapsam dışı. |
| Terminal | xterm, taklit WebSocket bağlantısı, boyut ve tuş çerçevesi, kopma, tekrar bağlanma ve gezinirken soketi kapatma | Gerçek WebSocket yükseltmesi, PTY temizliği, PTY audit ve Linux kabuğu için ayrı bir izole ortam gerekir. |
| Servisler | İmzalı IPC ile sentetik birimi listeleme, başlatma, durdurma, yeniden başlatma, etkinleştirme ve devre dışı bırakma, undo/redo ile durum değişimi, root yokken ret, helper yokken 503 ve UI hatası | Aktif, pasif, başarısız ve geçiş durumlarının iki görünümdeki sunumu da test edilir. Gerçek systemd ve Linux servis birimlerinin dağıtımı kapsam dışı. |
| Denetim / undo | Kullanıcı atfı ve görünürlük, başka hesabın işlemi üzerinde ret, arayüzden önizleme, geri alma ve yineleme, yazma sonrasında çakışmasız önizleme, sonraki yazmayla çakışma ve 409’da içeriğin korunması, bir klasör kopyasındaki iki dosyanın önizlemede listelenmesi ve tek onayla geri alınması | Cascade, force, onay kuyruğu ve sistem olayları tarayıcı kapsamı dışında. |
| Arayüz | Masaüstü ve 390 px dar görünümde gezinme, yapılandırılmış klasör kökünde başlayan yol çubuğu, diyaloglar, açık/koyu tema, Türkçe/İngilizce ile `html[lang]` ve tercih kalıcılığı, konsol ve ağ hataları | Undo diyalogunda Tab/Shift+Tab, Escape ve odağın açıcıya dönmesi test edilir. Diğer tarayıcılar, fiziksel dokunmatik cihazlar, tam klavye/ekran okuyucu taraması ve görsel regresyon kapsam dışı. |

## CI ve doğrulama sınırı

[Atlas CI](../.github/workflows/ci.yml), Go doğrulamasından ayrı bir Browser regressions işiyle bu senaryoları çalıştırır. Kesin sonucu test edilen commit’in Actions koşusundan okuyun. `npm test -- --list` yalnız test keşfini doğrular; tarayıcı senaryolarının geçtiğini göstermez. Unix soketi veya loopback dinleme izni olmayan bir ortamda fikstür çalışmaz; bu kısıtı kaldırmak için üretim kodunu veya testleri zayıflatmayın. Gerçek Linux kurulum kabulü için [doğrulama kılavuzunu](../docs/VERIFICATION.md) kullanın.
