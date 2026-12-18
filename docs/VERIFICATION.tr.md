# Doğrulama ve kanıtlar

[English](VERIFICATION.md)

Önizleme sonuçlarında tam commit, araç sürümleri, ortam ve komutu kaydet. Test keşfi, çapraz derleme ve çalışan üretim kurulumu farklı şeyler gösterir.

## Otomatik kontroller

[Atlas CI](../.github/workflows/ci.yml), main’e yönelik PR ve gönderimlerde üç iş çalıştırır.

- **Contributor checks** isteğe bağlı kanca yapılandırmasını, kabuk sözdizimini ve kanca politikalarını denetler.
- **Atlas Verification** Go modüllerini, biçimi, statik analizi, testleri, yarışları, JavaScript sözdizimini ve yardımcı başlangıç sırasını denetler. CGO kapalı Linux derlemesiyle kaynak sürümüne göre önizleme denetimi veya paket doğrulaması yapar.
- **Browser regressions** go.mod sürümünü, Node 24 ve kilitli bağımlılıkları kurar. Bağımlılıkları tarar ve Playwright testlerini çalıştırır.

İncelenen commit’te üçünü de kontrol et. Aşağıdaki tarihsel kanıtlar yalnız [PR #8](https://github.com/s222-5/atlas-panel/pull/8) kapsamına aittir.

## Geri alma regresyonları

Go overlay ile değişmemiş `757718731cd576eaf5d9fad5feef064a0d34f356` üzerinde HTTP testleri iki sorunu tekrarladı. Kopyalama veya arşiv sonrası düzenlemeler varsayılan geri almada silinebiliyor, ZIP mevcut hedefin üzerine yazabiliyordu. Düzeltmeden sonra testler geçti.

- Boş dosya ve tamamlanmış ZIP dahil yazılan baytların özeti doğrulandı.
- Tek dosya ve dizin kopyası, ZIP oluşturma, ZIP/TAR açma ve seçilen üyeler sınandı.
- Önizlemeden sonra düzenleme, grubu koruyan çakışma ve temiz tekrar denendi.
- Eski kayıtlar için güvenli davranış ve mevcut içerik kanıtıyla uyumluluk denetlendi.
- İşçide değiştirilen sembolik bağlantılar, asıl işlem sahibinin geçmişi ve uygulama anındaki doğrulama sınandı.
- Mevcut ZIP hedefinin değişmediği denetlendi.

Geçici dizinlerdeki işçi testleri gerçek UID/GID veya Landlock uygulamasını kanıtlamaz. Kontrol ve yazma arasında dışarıdan değişiklik olabilir.

## PR #8 ortam sınırları

Go 1.26.0 ile tam testte Unix soketi izni verilmediği için TestCallPing, TestCallUnknownType, TestServiceListAndActionFlow, TestServiceActionUndoRoundTrip ve TestHelperRootGate başarısız oldu. Diğer paketler geçti. Bu ortam hataları tam başarı sayılmadı.

Sürüm denetimi bilgisi eklenemediği için yerel derleme `-buildvcs=false` gerektirdi. Bu seçenek VCS bilgisini kaldırır ve normal CI’da kullanılmaz. Değişmemiş komutlar için Linux çalıştırıcısına bak.

## Kararlı sürümden önce Linux kabulü

systemd ve Landlock ABI 3+ kullanan temiz bir sanal makine seç. Makine adını, commit’i, sistem ve çekirdek sürümünü, komutları, sonuçları ve arındırılmış günlükleri adayla sakla.

1. [Kurulumu](../KURULUM.md) uygula. Panel ve yardımcı kullanıcılarıyla soket sahipliğini doğrula. İki geçici hesap oluştur.
2. Dosya işçisi ve terminal kimliğini doğrula. Sembolik bağlantılar ve arşivler dahil iki alanda izin ve retleri dene.
3. Geçici systemd biriminde root başlangıcı, süre sonu, servis işlemleri ve geri almayı sına. Üretim servisine dokunma.
4. Oturum iptali ve terminal temizliğini dene. Oturumsuz ve yetkisiz işlemlerin reddini doğrula.
5. Veri dizinini tutarlı yedekle. SQLite ve içerikleri başka geçici örneğe yükle. İlk makineyi koruyarak kurtarma ve kesintileri sına.

CI test ortamı bu koşulları karşılamaz. [Ölçüm yöntemini](PERFORMANCE.tr.md) kullan. Programlama dili veya ikili boyutundan performans sonucu çıkarma.
