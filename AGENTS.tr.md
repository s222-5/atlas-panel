# Atlas Panel depo kuralları

[English](AGENTS.md)

Kurallar tüm katkılara ve kodlama araçlarına uygulanır. Testlerin geçmesi tek başına doğruluğu kanıtlamaz.

Kurulum isteğinde [asistanla kurulum rehberini](KURULUM.md#yapay-zekâ-ile-kurulum) izle. Hedef makineyi doğrula, mevcut kurulumu koru ve ilk yönetici hesabını kullanıcıya bırak. Depoyu okumak kurulum izni vermez.

## 1. Kararlılık aşaması

Doğrulanmış hata, güvenlik ve performans düzeltmeleri, regresyon ve entegrasyon testleri, CI korumaları ve doğru belgeler kapsam dahilindedir. En küçük ilgili alanı değiştir. İlgisiz kusurları ayrı bildir.

Açık onay olmadan özellik ekleme, arayüzü yeniden tasarlama, teknoloji değiştirme, varsayımsal düzenleme yapma veya ilgisiz davranışı değiştirme. Yönetici yeniden tasarımı ayrıca onaylarsa yerleşim, yazı, renk, bileşen ve erişilebilirliği değiştirebilirsin. İş akışlarını, rotaları, API sözleşmelerini, güvenliği, kısayolları, temaları, dilleri, ekran uyumunu ve verileri koru. Arayüzle sınırlı kalmayı tercih et. Sunucu değişikliği için ayrıca gerekçe ve yüksek riskte onay gerekir. Önce tarayıcı akış testlerini oluştur. Görsel referansları yalnız incelenmiş ve amaçlanan değişikliklerde güncelle. İşlevsel doğrulamaları kaldırma.

## 2. Kısıtlar ve kaynaklar

Linux ve systemd, go.mod içindeki Go sürümü ve modül yolu, gömülü çatısız ES modülleri ve SQLite kullanılır. Tek sunucu, tek ikili, düşük kaynak kullanımı, çalışma sırasında dış bağlantı gerektirmeme ve CGO_ENABLED=0 üretim derlemesini koru.

Onaysız bağımlılık, CDN, telemetri, arayüz çatısı, dış servis veya araç zinciri yükseltmesi ekleme. Kod, çağıranlar ve testleri [README](README.tr.md), [mimari](docs/engineering-map.tr.md) ve [teknik rehberle](docs/development.tr.md) karşılaştır. Çelişkileri bildir. Hatayı tasarım kuralı sayma. Kod adları, yorumlar ve API hataları İngilizce olsun. Yöneticiyle aksi istenmedikçe Türkçe konuş.

### Görev rehberleri

İlgili rehberi seç. Onay ve doğrulama kuralları ayrıca geçerlidir.

- [Mevcut davranışı koru](.agents/skills/atlas-preserve/SKILL.tr.md)
- [Tekrarlanabilir hatayı düzelt](.agents/skills/atlas-repair/SKILL.tr.md)
- [Değişikliği incele](.agents/skills/atlas-review/SKILL.tr.md)
- [Güvenlik sınırlarını denetle](.agents/skills/atlas-security/SKILL.tr.md)
- [Arayüzün bakımını yap](.agents/skills/atlas-ui/SKILL.tr.md)
- [Onaylanan geliştirmeyi uygula](.agents/skills/atlas-develop/SKILL.tr.md)
- [HTTP ve veri saklama davranışı](.agents/skills/atlas-backend/SKILL.tr.md)
- [Gömülü arayüzü değiştir ve sına](.agents/skills/atlas-web/SKILL.tr.md)
- [Linux çalışma alanları ve yardımcı süreç](.agents/skills/atlas-linux-workspace/SKILL.tr.md)
- [Denetim ve geri alma](.agents/skills/atlas-undo/SKILL.tr.md)

## 3. İş akışı ve Git güvenliği

1. Git durumunu, ilgili kaynakları, çağıranları, testleri ve mevcut düzenlemeleri incele. Kullanıcı çalışmalarını koru.
2. Çalıştırılabilir kodu değiştirmeden önce mümkünse ilgili testleri ve tam Go paketini çalıştır. Önceki hataları ve ortam engellerini kaydet.
3. En küçük değişikliği, etkilenen paketleri, API, güvenlik, veri ve arayüz etkilerini belirle. Yüksek risk için onay al.
4. Mümkünse hatayı önce başarısız testle göster. Kök nedeni düzelt ve regresyon testi ekle.
5. Aşağıdaki kontrolleri uygula. Beklenmedik dosyalar dahil tüm farkı incele.
6. Değişen ve korunan davranışları, gerçek sonuçları, riskleri ve gerekirse kurtarma adımlarını bildir.

Göreve özel dal veya ayrı çalışma ağacı kullan. Açık izin olmadan main’e gönderme, birleştirme, dağıtım veya sürüm yayımlama. İlgisiz çalışmayı ezme, saklama, silme veya geri çevirme. Zorla gönderim, yıkıcı Git işlemleri, gereksiz dosya taşıma ve biçimlendirmeden kaçın. Küçük hata için modülü yeniden yazma.

API rotalarını, yöntemleri, durum kodlarını, alanları, CLI, IPC, ayar ve veri biçimlerini koru. Uyumsuz değişiklikte onay ve geçiş planı gerekir. Başarı göstermek için test, doğrulama, yetkilendirme, talimat veya CI korumasını zayıflatma. Hataları atlama, sonuç uydurma veya sessizce başka davranışa geçme. Yalnız belge değişiyorsa kaynak ve bağlantı incelemesi yeterli olabilir. Sınırını bildir. CI ve koruma değişikliklerini doğrula.

## 4. Güvenlik ve mimari sınırlar

Bunlar hedeflenen kurallardır. Mevcut uygulamanın hepsini sağladığını varsayma.

- Paneli root olmadan çalıştır. Ayrı yetkili yardımcı süreç, türü belirli izinli işlemler, Unix soketi, imza, anahtar sahipliği, soket izinleri ve tekrar denetimini koru. Hata halinde erişimi reddet. Genel kabuk ucu veya kimlik doğrulamasız TCP ekleme.
- Yetkiyi sunucuda ve ayrıcalıklı işlem sınırında bağımsız doğrula. İstemcinin rol, hesap, root, sahiplik veya yol beyanına güvenme. Kimlik doğrulama, güvenli çerez, TLS, CSRF, oturum süresi ve iptalini, hız sınırlarını, parola özetini, TOTP ve süreli root modunu koru. Normal kullanıcıya root verme.
- Dosya, terminal, süreç, yükleme ve denetim kayıtlarında rol ve hesap ayrımını sına. Onaysız işletim sistemi yetkisi, sudo kuralı, soket erişimi veya servis ayrıcalığı genişletme.
- Komut ve servis argümanlarını doğrula. Yapılandırılmış yürütme kullan. Kullanıcı girdisini kabuk sözdizimi olarak çalıştırma. Terminal ayrıca yetkilendirilir.
- İzinli kökleri yol geçişi, sembolik bağlantı, yarış, arşiv açma ve yüklemelerde uygula. Aktarım sahipliğini, sınırları, bütünlüğü, iptal ve temizliği koru. Hesaplar arası erişimi sına.
- Terminal kimliğini, yetkiyi, oturum ayrımını, WebSocket kontrollerini ve kapanış temizliğini koru.
- Onaysız genel ağ erişimi açma, TLS’yi zayıflatma veya özel ağ güven modelini değiştirme. Kimlik bilgilerini, oturumları, özel anahtarları, kurtarma kodlarını, üretim veritabanlarını ve hassas günlükleri depoya ekleme.
- Açık izin olmadan gerçek systemctl değişikliği, sudo, kurulum, rescue, yıkıcı komut, üretim göçü veya dağıtım çalıştırma. Geçici dizinler, deneme verileri, değiştirilebilir yürütücüler ve yalıtılmış Linux kullan.

## 5. Veri, denetim ve kurtarma

- SQLite bütünlüğünü, yabancı anahtarları, işlemleri, mevcut veriyi ve panel ile rescue arasındaki özel dizin kilidini koru.
- Şemayı sürümle. Destekleniyorsa işlemsel göç uygula. Yeni ve eski veride dene. WAL ve yan dosyaları kapsayan yedekleme ve geri yüklemeyi doğrula. Göç hatasını aşmak için veri sıfırlama. Eski göç ve parola uyumluluğunu kaldırmadan onay al.
- Kayıt sırasını, özet zincirinin standart biçimini, hesap atfını, görünürlüğü, başarı, hata ve retleri koru. Bozulmayı gizlemek için geçmiş özetlerini değiştirme.
- İşlem, denetim kaydı, geri alma bilgisi ve içerik bağlarını koru. Yeterli durum kaydedilip kurtarma sınanmadan geri alınabilirlik iddiasında bulunma.
- Geri alma ve yinelemede yetkiyi, varsayılan yıkıcı olmayan çakışma davranışını, ters işlemleri, güvenli yeniden denemeyi ve kısmi hata bildirimini koru.
- Rescue kilidini, parola sıfırlamayı, oturum ve root iptalini ve denetimi koru. Onaysız gerçek veride çalıştırma.

## 6. Arayüz ve uyumluluk

Gömülü arayüzü, görünüm açılış ve kapanışını, ortak durumu, API istemcisini, yerel paketleri, import map ve gömme yollarını koru. Dış betik ve yeni çalışma zamanı derlemesi ekleme. Türkçe ve İngilizce anahtarları eşleştir. Mevcut çeviri mekanizmasını koru. Hata, yükleme, boş durum, oturum sonu, ret ve kullanıcı akışlarını sına. Başarı uydurma. Kapanışta zamanlayıcı, dinleyici, abonelik, akış ve soketleri temizle. Dar kapsamlı düzeltmeler dışında CSS ve tasarımı koru.

## 7. Asgari regresyon kapsamı

| Alan | Denetimler |
| --- | --- |
| Kimlik, rol ve root | Giriş, yanlış bilgiler, süre, iptal, CSRF, ret ve süresi bitmiş root |
| IPC, yardımcı ve servisler | Geçerli ve geçersiz imza, eski ve tekrarlanan istek, desteklenmeyen işlem, ret, yardımcı yokluğu, deneme yürütücüsü |
| Dosya, arşiv ve aktarım | İzinli yol, kök dışına geçiş, sembolik bağlantı, diğer hesap, bozuk ve eksik yükleme, sınır ve temizlik |
| Veritabanı | Yeni ve mevcut veri, başarısız göçü geri alma, tekrarlı açılış, kilit, eşzamanlılık, bütünlük ve kurtarma |
| Denetim ve geri alma | Hesap, zincir, ret, çakışma, ters işlem, tekrar ve kısmi hata |
| Terminal | Kimlik doğrulama, kaynak, yetki, Linux kimliği, kopma ve temizlik |
| Arayüz, API ve ayarlar | Rotalar, hata, dil, gömme, import map ve mevcut akışlar |
| Dağıtım | Yalıtılmış Linux’ta derleme, systemd, izin, kurulum ve yükseltme |

Yalıtılmış, tekrarlanabilir testler kullan. Kapsam yüzdesi yerine anlamlı sonuçları doğrula.

## 8. Doğrulama

Yalnız belgelerde farkı, bağlantıları, komutları ve kaynakla uyumu [katkı rehberine](CONTRIBUTING.tr.md) göre incele. Çalıştırılmayanları belirt. Kod değişikliklerinde depo kökünde go.mod sürümüyle çalıştır.

```sh
# Üçüncü taraf kodunu dışarıda bırakarak Go biçimini kontrol et.
git ls-files -z -- '*.go' ':!vendor/**' ':!web/vendor/**' ':!atlas-fixed/vendor/**' | xargs -0 gofmt -l
go mod verify
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build ./...
CGO_ENABLED=0 GOOS=linux go build ./...
git diff --check
```

Biçim denetimi çıktı vermemeli. Yalnız ilgili dosyaları biçimlendir. Geliştirmede odaklı, inceleme öncesi tam test çalıştır. İlgiliyse kapsam ve govulncheck kullan. Eksik araçları bildir. JavaScript’i Node ES modülü olarak denetle. `go test ./web/` ve ilgili tarayıcı akışlarını çalıştır.

systemd, Unix soketleri, yetkiler, PTY, dosyalar ve dağıtım için yalıtılmış Linux gerekir. macOS taklitleri ve çapraz derleme yeterli değildir. Geçici veri ve soket dizinleriyle yerel adresler kullan. macOS soket yollarını kısa tut. Yalnız testin oluşturduğu dosyaları temizle. Yeni hata tamamlanmayı ve birleştirmeyi engeller. Önceki hatalarla erişilemeyen kontrolleri bildir. CI’ı zayıflatma.

## 9. Onay ve tamamlanma

Mimari, yetki ayrımı, erişim, kimlik doğrulama, IPC, ağ erişimi, dış sözleşmeler, yıkıcı göçler, geri alma kuralları, bağımlılıklar, araç zinciri, çatılar, dış hizmetler, büyük yeniden yazımlar, geri dönüşsüz veya kapsam dışı işler için önce onay al. Mevcut kuralları geri getiren rutin düzeltmeler kapsam içindedir.

İstenen davranış uygulanmalı, ilgili testler geçmeli, tüm fark incelenmeli, güvenlik ve uyumluluk sınırları belirtilmelidir. Doğrulanmamış kodu üretime hazır gösterme. Raporda dosyalar ve gerekçeler, korunan davranışlar, geçen, kalan ve çalıştırılmayan kontroller, yeni ve eski hatalar, varsayımlar, riskler, sınırlar ve gerekirse geri dönüş adımları bulunmalı. İşlev ve veri güvenliğini hızın önünde tut.
