# Atlas – Proje Tasarım Belgesi

Beyin fırtınası sonuç belgesi · 15 Ekim 2026 · Durum: Kodlama onayı bekleniyor (kullanıcı «başla» demeden kod yazılmayacak)

Bu belgede **(Karar)** etiketi kullanıcının verdiği kararları, **(Öneri)** etiketi ise kullanıcının «teknoloji dışında her şey senin önerin olur» yetkisiyle kabul ettiği önerileri gösterir.

**Proje adı:** Atlas **(Karar)**. Çalıştırılabilir dosya ve systemd servisi adı: `atlas-panel` **(Karar)**; MongoDB Atlas CLI ve Ariga Atlas gibi `atlas` adlı araçlarla aynı sunucuda çakışmamak için.

## 1. Amaç

Linux sunucuya kurulan, çok hızlı çalışan, tarayıcıdan (bilgisayar ve tablet) kullanılan bir yönetim paneli. Ana hedef: sunucuda yapılan işleri komut yazmadan, tıklayarak yapabilmek. Panel aynı zamanda tarayıcıda Explorer benzeri bir dosya yöneticisi ve yerelden sunucuya scp mantığıyla dosya aktarımı sağlar. Her iş hesap bazlı kaydedilir ve geri alınabilir.

## 2. Kapsam ve Kısıtlar

- Sadece Linux **(Karar)**.
- Her kurulum sadece kurulduğu sunucuyu yönetir; çoklu sunucu ve sunucudan sunucuya aktarım yok **(Karar)**.
- İnternete açık değil; sadece özel ağ (VPN) üzerinden erişilir **(Karar)**. Ters proxy ile internete açma seçeneği reddedildi.
- İlk sürüm tam fonksiyonlu olacak; amaç bir kez yapıp bir daha dokunmamak **(Karar)**.
- Gerçekçi not: root yetkisiyle çalışan bir yazılım için sıfır bakım mümkün değil. Bağımlılıklar en aza indirilir, tek dosya olarak dağıtılır, yılda bir güncelleme hedeflenir **(Öneri)**.
- Sandbox ilk sürümde yok; mimari ileride isteğe bağlı «güvenli çalıştır» eklenmesine yer bırakır **(Öneri)**.

## 3. Teknoloji Kararları

| Alan | Seçim | Not |
| --- | --- | --- |
| Sunucu dili | Go | Tek çalıştırılabilir dosya, hızlı, az bellek **(Karar)** |
| Arayüz | Saf JavaScript (ES modülleri + Web Components) | Framework ve derleme adımı yok **(Karar)** |
| Terminal | xterm.js | Sabit sürüm, programa gömülü **(Karar)** |
| Metin düzenleyici | CodeMirror 6 | Bir kerelik paketlenir, sonuç dosya projeye gömülür **(Karar)** |
| Veritabanı | SQLite (tek dosya) | CGO gerektirmeyen saf Go sürücü tercih edilir **(Öneri)** |
| Canlı veri | WebSocket | CPU, süreç, log akışı, terminal **(Öneri)** |
| Arayüz dosyaları | Brotli ile önceden sıkıştırılıp Go programına gömülür | go:embed **(Öneri)** |

Hazır kütüphaneler sabit sürümle programa dahil edilir, çalışma anında dışarıdan hiçbir şey indirilmez; VPN içinde internet olmasa da panel çalışır.

## 4. Mimari

İki süreçli yapı önerilir **(Öneri)**:

1. **Panel süreci (yetkisiz kullanıcı):** HTTPS, WebSocket, oturumlar, giriş doğrulama, SQLite, arayüz dosyalarını sunma. Ele geçirilse bile doğrudan root olamaz.
2. **Yardımcı süreç (root):** Sadece panel sürecinden, yerel bir Unix soketi üzerinden gelen, türü belli ve doğrulanmış istekleri çalıştırır (dosya işlemi, servis kontrolü, paket işlemi, terminal başlatma). Her istek hangi hesaptan geldiğini ve root modunun açık olup olmadığını taşır; yardımcı süreç bunu doğrulamadan işlem yapmaz. Serbest komut çalıştırma yalnızca terminal özelliği üzerinden mümkündür.

Her panel hesabı arka planda bir Linux kullanıcısına bağlanır; normal moddaki işlemler o kullanıcının yetkisiyle yapılır, böylece Linux dosya izinleri otomatik uygulanır. Root modunda işlemler root yetkisiyle yapılır. Bağlantının tam ayrıntıları (hesap oluştururken Linux kullanıcısının otomatik açılması vb.) kodlama sırasında netleştirilecek.

## 5. Erişim ve Ağ

- Panel sadece özel ağ arayüzünü (ör. WireGuard / Tailscale adresi) dinler; dinleme adresi ayarlanabilir olur **(Karar)**.
- Yerleşik HTTPS (kendi imzalı sertifika üretimi veya verilen sertifika) **(Öneri)**.
- VPN bağlantıyı hızlandırmaz, asıl kazancı güvenliktir; WireGuard'ın ek yükü ihmal edilebilir düzeydedir.
- VPN içinde bile parola + 2FA zorunludur; VPN'e giren herkes panele giremez.
- Panel dışarıya hiçbir bağlantı kurmaz, telemetri yoktur **(Öneri)**.

## 6. Hesaplar ve Yetki Seviyeleri **(Karar)**

| Seviye | Kim | Yetkiler |
| --- | --- | --- |
| 1. Superuser | Tek kişi | Hesap oluşturma/silme/dondurma, seviye değiştirme, hesap bazlı root süresi belirleme, tüm kayıtları görme, herkesin işlemini geri alma, sunucuda iş yapma |
| 2. Yönetici | Birden fazla olabilir | Normal çalışır; root modunu başlatarak yetkili iş yapabilir |
| 3. Normal kullanıcı | Birden fazla olabilir | Sadece normal işler; root moduna geçemez |

- İlk kurulumda hesap yokken tek seferlik «superuser oluştur» ekranı çıkar. Araya girilmemesi için ilk kurulumda sunucuda üretilen tek kullanımlık bir kod istenir **(Öneri)**.
- Superuser da root işi yapacağı için kendi root modunu aynı mekanizmayla süreli başlatır **(Öneri)**.
- Superuser parolası/2FA'sını kaybederse sunucunun kendi terminalinden çalıştırılan bir kurtarma komutu superuser'ı sıfırlar **(Öneri)**.
- 2FA için TOTP ve kurtarma kodları **(Öneri)**.

## 7. Root Modu **(Karar)**

- Sudo mantığıyla çalışır: kullanıcı parola/2FA ile yeniden doğrulama yaparak root modunu başlatır.
- Süre hesap bazlıdır ve superuser tarafından belirlenir. Süre belirlenmemişse varsayılan 10 dakika **(Öneri)**.
- Ekranda belirgin renk ve geri sayım gösterilir. «Şimdi bitir» butonu vardır. Superuser başkasının root modunu zorla sonlandırabilir.
- Çıkış yapılması, bağlantı kopması veya uzun süre işlem olmaması root modunu bitirir **(Öneri)**.
- Süre dolduğunda çalışan işlem **kesilmez**; yeni root işlemi başlatılamaz. Süresi belirsiz veya verilen süreyi aşan işler devam eder ve bu durum ayrıntıyla kayda yazılır **(Karar)**.
- Root modunda işlem başlamadan önce o işlem için geri dönüş kaydı alınır.

## 8. İlk Sürüm Özellik Listesi **(Öneri, kullanıcı tarafından kabul edildi)**

### 8.1 Hesap ve giriş

İlk kurulum, parola + TOTP 2FA, art arda hatalı girişte engelleme, oturum yönetimi, hesap oluşturma/silme/dondurma, seviye değiştirme, hesap bazlı root süresi, superuser kurtarma komutu.

### 8.2 Dosya yöneticisi

Gezinme, oluşturma, yeniden adlandırma, taşıma, kopyalama, silme (geri alma alanına), metin düzenleme, resim/metin önizleme, izin ve sahip değiştirme (kutucuklarla), sıkıştırma/açma, arama, sürükle-bırak ve dokunmatik uzun basma menüsü.

Bölünmüş görünüm (split view): iki klasör yan yana açılır, dosyalar bir panelden diğerine sürüklenerek veya «Sağa kopyala / Sağa taşı» ile aktarılır. Sağ tık menüsü: aç, düzenle, indir, kopyala, taşı, çoğalt, yeniden adlandır, sıkıştır, izinler, özellikler, çöpe taşı; her birinin klavye kısayolu vardır (F5, F6, F2, Del). Ayrıca yol çubuğu, yukarı butonu, sıralama, liste/ızgara görünümü, arama ve alt kısımda aktarım şeridi bulunur. Çoklu seçim için Ctrl/Shift; dokunmatik cihazda uzun basma. **(Karar)**

Klasör ağacı ve ikinci (sağ) panel açılıp kapanabilir; ikisi aynı anda açık olmaz: biri açılınca diğeri otomatik daralıp kenarda ince bir şeride döner. Ağaçta Favoriler ve Çöp kutusu da bulunur. **(Karar)**

Arşiv ve önizleme: zip ve tar ailesi (tar, tar.gz) sanal klasör olarak gezilir; seçilen dosyalar çıkarılır (çıkarma bir işlemdir: kayda düşer, geri alınabilir). Sınırlar: toplam boyut ve dosya sayısı, iç içe arşiv derinliği, yol (zip slip) ve sembolik bağ kontrolü; şifreli arşivde parola sorulur ve saklanmaz. RAR/7z ilk sürümde yok. Önizleme Boşluk tuşu veya uzun basma ile çalışır (tablet dahil); fare üzerine gelince önizleme isteğe bağlı ayardır (yarım saniye bekleme, ilk 64 KB sınırı, önbellek). Metin, kod, JSON, Markdown, CSV, resim ve arşiv listesi önizlenir; içerik her zaman düz metin olarak çizilir. Hover kaydedilmez, açılan önizleme kaydedilir; root modunda önizlenen dosyalar her zaman kaydedilir. **(Karar: eklenecek; ayrıntılar Öneri)**

### 8.3 Dosya aktarımı (scp benzeri)

Yerelden sunucuya yükleme ve sunucudan yerele indirme; parçalı yükleme, kaldığı yerden devam, klasör desteği, ilerleme/hız/kalan süre, hash ile bütünlük doğrulama, aynı isimli dosyada üzerine yaz / yeniden adlandır / atla seçeneği, çoklu dosya kuyruğu. Klasör indirilirken sunucu akış halinde sıkıştırır.

### 8.4 Sunucu yönetimi (komutsuz)

- Servisler: başlat, durdur, yeniden başlat, açılışta çalıştır
- Süreçler: listeleme, sonlandırma
- Ağ: açık portlar ve bağlantılar, güvenlik duvarı kuralları
- Paketler: kurma, kaldırma, güncelleme
- Sistem kullanıcıları ve grupları
- Zamanlanmış görevler (cron / systemd timer) görsel arayüzle
- Sistem logları görüntüleyici
- Kaynak izleme: CPU, RAM, disk, ağ (canlı)
- Yeniden başlatma / kapatma

### 8.5 Terminal

Tarayıcıda gerçek terminal. Her komut hesaba bağlı kaydedilir; komut sonrası değişen dosyalar kayda düşer. İlk sürümde terminal komutlarının tam geri alınabilirliği **garanti edilmez**, kayıtta bu açıkça belirtilir **(Öneri)**.

Terminal özellikleri: çoklu sekme, bölünmüş terminal, çıktıda arama, kopyala/yapıştır, temizle, yazı boyutu, tam ekran, komut geçmişi (aranabilir, tıklayınca yazılır), kayıtlı kısa komutlar (snippet), bağlantı kopsa da oturumun açık kalması, tablet için ekranda Esc/Tab/Ctrl/Alt/ok tuşları satırı, bağlantı durumu ve «her komut denetim kaydına yazılır» bilgisi. Root modunda komut istemi (prompt) görsel olarak değişir. **(Karar)**

### 8.6 Arayüz ve altyapı

Tablet/telefon uyumlu dokunmatik arayüz, ana ekrana eklenebilir (PWA), koyu/açık tema, tek dosyayla kurulum, systemd servisi olarak çalışma, panelin kendi veri yedeği, güncelleme yolu.

## 9. Kayıt Sistemi (Audit Log) **(Karar)**

- Hesap bazlı: kim, ne zaman, hangi IP/cihaz, hangi mod (normal/root), hangi işlem, hedef, sonuç.
- Şimdilik tüm seviyeler için aynı genel detay; ileride yetki yükseldikçe detay artırılabilecek şekilde her kayda seviye ve mod bilgisi eklenir.
- **Dilden bağımsız saklanır:** Kayıt metin değil olay kodu + parametrelerdir (ör. olay: dosya\_sil, kullanıcı, yol). Gösterim anında seçili dile çevrilir **(Öneri)**.
- Sadece eklenebilir (append-only) ve zincirleme hash ile korunur; arkadan değiştirme fark edilir **(Öneri)**.
- Kimse kayıtlardan muaf değildir; superuser dahil kayıt silemez, sadece görür.
- Görünürlük: superuser hepsini, diğerleri kendi kayıtlarını görür **(Öneri)**.
- Filtreleme: kullanıcıya, tarihe, işlem türüne, moda göre arama.
- İşlem kaydı kalıcıdır; geri alma verisi ise süreli tutulur (bkz. bölüm 10).

## 10. Geri Alma Sistemi **(Karar)**

- Kapsam: sadece işlemin dokunduğu dosyalar ve ayarlar; tüm sistem anlık görüntüsü alınmaz.
- Kayıt tabanlı çalışır: her işlemde geri almak için gereken bilgi o anda saklanır.
  - Ters işlemi olanlar (taşıma, yeniden adlandırma, izin/sahip değişikliği, yeni oluşturma, servis durumu, paket kur/kaldır): eski değer kaydedilir.
  - Eski içerik gerekenler (düzenleme, üzerine yazma, silme): işlemden önce eski içerik, içeriğe göre adreslenen bir depoda saklanır; aynı içerik bir kez tutulur.
  - Geri alınamayanlar (veritabanına yazma, dışarıya giden istek, yeniden başlatma vb.): «geri alınamaz» olarak işaretlenir ve işlemden önce uyarı verilir.
- **İşlem bazlı geri alma:** Kayıttan tek işlem seçilir. Sonradan aynı dosya değiştirildiyse çakışma uyarısı çıkar; seçenekler: iptal / ilgili işlemlerle birlikte geri al / yine de geri al.
- **Zaman bazlı geri alma:** «Şu saate dön» denir; sonraki işlemler sondan başa sırayla geri alınır. Başlamadan önce etkilenecek işlemlerin tam listesi gösterilip onay istenir. Kullanıcı veya klasör filtresiyle sınırlanabilir.
- **Yetki:** Herkes sadece kendi işlemlerini geri alabilir; superuser hepsini geri alabilir **(Karar)**.
- Geri alma da bir işlemdir, kayda düşer ve geri alınabilir (yeniden uygula).
- Root modunda yapılmış bir işlemin geri alınması da root modu gerektirir **(Öneri)**.
- Saklama: geri alma verisi varsayılan 7 gün ve bir boyut sınırı ile tutulur; süre dolunca işlemin «geri al» butonu «süresi doldu» olur, ama kayıt kalıcıdır. Çok büyük dosyalarda uyarı verilir **(Öneri)**.

## 11. Arayüz ve Dil Desteği

- Şimdilik İngilizce; dil eklemek kolay olacak **(Karar)**.
- Tüm metinler anahtarlarla çağrılır, çeviriler dil başına ayrı JSON dosyasındadır (en.json, tr.json ...). Yeni dil = bir dosya eklemek; eksik çeviri İngilizceye düşer.
- Dil seçimi hesap bazlıdır. Tarih/sayı/boyut biçimleri tarayıcının Intl özelliğiyle yapılır.
- Sunucu mesajları ve kayıtlar kod + parametre olarak gönderilir, çeviri istemcide yapılır.
- Sağdan sola diller için başlangıç/bitiş (logical) CSS özellikleri kullanılır.
- Performans: sunucu tarafı sayfalama, elle yazılmış sanal liste, WebSocket ile canlı veri, önbellek (service worker), anında arayüz geri bildirimi.
- Arayüz mimarisi: ES modülleri, Web Components, yaklaşık yüz satırlık kendi durum yönetimi + yönlendirici + WebSocket yöneticisi.

## 12. Güvenlik İlkeleri

En az yetki ilkesi (yetkisiz panel süreci + typed isteklerle çalışan root yardımcısı), parola özeti için argon2id, TOTP 2FA, giriş hız sınırlama, oturumların cihaz/IP ile ilişkilendirilmesi, CSRF ve WebSocket origin kontrolü, yol geçişi (path traversal) ve sembolik bağ saldırılarına karşı doğrulama, kaynak sınırları, güvenli varsayılanlar, dışa bağlantı ve telemetri yok. Kodlama bittikten sonra ayrı bir güvenlik gözden geçirmesi yapılır.

## 13. Kurulum, Güncelleme ve Bakım

- Tek dosya (atlas-panel) + systemd servisi (atlas-panel.service); kurulum betiği kullanıcıyı, dizinleri ve servisi hazırlar **(Öneri)**.
- Güncelleme: yeni dosyayı yerine koyup servisi yeniden başlatmak; veritabanı şeması sürümlü ve geriye dönük uyumlu **(Öneri)**.
- Panelin kendi veritabanı ve ayarları için yedekleme komutu/butonu.
- Bağımlılıklar az sayıda ve sabit sürümle tutulur; yılda bir güvenlik güncellemesi kontrolü önerilir.

## 14. Henüz Netleşmemiş Teknik Ayrıntılar

Bunlar kodlama sırasında kendi önerimle karara bağlanıp kullanıcıya bildirilecek:

- Desteklenecek dağıtımlar (öneri: Debian/Ubuntu ve RHEL ailesi) ve paket yöneticileri (apt, dnf)
- Güvenlik duvarı altyapısı (ufw / firewalld / nftables algılama)
- Geri alma deposunun konumu ve boyut sınırı
- Oturum süresi, boşta kalma süresi
- Görsel tasarım dili ve tema renkleri
- Panel hesabı ile Linux kullanıcısı eşleşmesinin ayrıntıları

## 15. Önerilen Geliştirme Sırası

1. Çekirdek: proje iskeleti, panel + yardımcı süreç ayrımı, SQLite şeması, dil (i18n) altyapısı
2. Hesaplar, giriş, 2FA, ilk kurulum ve kurtarma komutu
3. Kayıt sistemi ve geri alma deposu (tüm işlemler bunun üzerinden geçeceği için erken yapılır)
4. Root modu
5. Dosya yöneticisi ve dosya aktarımı
6. Terminal
7. Sunucu yönetimi modülleri (servisler, süreçler, ağ, paketler, cron, loglar, izleme)
8. PWA, tablet uyumu, tema, kurulum betiği, güncelleme/yedek
9. Test ve güvenlik gözden geçirmesi

## 16. Web Sunucu Yönetimi Modülü **(Öneri, onay bekliyor)**

Çekirdek hazır olduktan sonra, aynı altyapıyı (hesaplar, kayıt, geri alma, root modu) kullanan bir web sunucusu yönetim modülü eklenir. cPanel, aaPanel ve CloudPanel gibi panellerin işlerinden Atlas'a uygun olanlar:

| Alan | Ne yapar | Öncelik |
| --- | --- | --- |
| Siteler (virtual host) | Nginx (önce) ve Apache için site ekleme/silme/etkinleştirme, alan adı, kök dizin, HTTP→HTTPS yönlendirme, ters proxy | Yüksek |
| Yapılandırma | Form tabanlı ayar + ham düzenleyici; test et → uygula → hata varsa otomatik geri al | Yüksek |
| SSL/TLS | Let's Encrypt ile otomatik alma ve yenileme, sertifika listesi, bitiş uyarısı, kendi sertifikasını yükleme | Yüksek |
| Loglar ve trafik | Erişim/hata loglarını canlı izleme, filtreleme, en çok istenen adresler, durum kodu özeti, log döndürme | Yüksek |
| Veritabanı | MariaDB/MySQL/PostgreSQL: veritabanı ve kullanıcı oluşturma/silme, yedek alma/geri yükleme | Orta |
| Yedekleme | Site + veritabanı zamanlanmış yedek, saklama süresi, geri yükleme, isteğe bağlı uzak hedef (SFTP/S3) | Orta |
| Çalışma ortamları | PHP-FPM sürümleri ve havuzları, Node/Python uygulamalarını servis olarak çalıştırma | Orta |
| Güvenlik | fail2ban, IP engelleme/izin listesi, hız sınırlama, dizin parolası (basic auth) | Orta |
| Dağıtım | Git'ten çekme, yayınla butonu, sürümler arası geri dönüş, ortam değişkenleri | Düşük |
| Önbellek ve performans | gzip/brotli, önbellek başlıkları, proxy önbelleği temizleme | Düşük |
| İzleme ve uyarı | Site ayakta mı, sertifika/disk uyarısı, bildirim (e-posta/Telegram/webhook) | Düşük |
| Docker | Konteyner ve imaj yönetimi (ayrı modül) | Düşük |
| Kapsam dışı | DNS sunucusu ve e-posta sunucusu yönetimi (çok büyük ve riskli) | — |

- Modül mimarisi: yeni modül çekirdeğe dokunmadan eklenebilir; her modül yalnızca çekirdeğin sunduğu typed yardımcı isteklerini kullanır.
- Her değişiklik denetim kaydına düşer ve geri alınabilir; yapılandırma değişiklikleri uygulanmadan önce test edilir (örn. nginx -t), başarısız olursa eski hale otomatik döner.
- Dış bağlantı çelişkisi: Bölüm 5'te panelin dışarıya bağlantı kurmadığını yazdık. Let's Encrypt, güncelleme kontrolü ve bildirimler dışarı bağlantı gerektirir. Öneri: bu özellikler varsayılan kapalıdır, sadece superuser açar ve hangi adreslere bağlanılacağı açıkça gösterilir.
- Kapsam uyarısı: bu modül tek başına bir panel kadar büyük olduğu için aşamalara bölünmüştür (Bölüm 17).

## 17. Yol Haritası

| Aşama | İçerik | Durum |
| --- | --- | --- |
| 0. Tasarım | Bu belge ve ekran çizimleri | Devam ediyor. Çizilecekler: giriş/ilk kurulum, hesap yönetimi, tablet düzeni, snippet ve bölünmüş terminal, çakışma pencereleri, arşiv ve önizleme |
| 1. Çekirdek (v1.0) | Mimari, hesaplar, kayıt, geri alma, root modu, dosya yöneticisi (split, ağaç, sağ tık, aktarım, arşiv, önizleme), terminal, sistem yönetimi, PWA, kurulum | Devam ediyor — tamamlanan: mimari (§4), hesaplar ve ilk kurulum (§8.1), denetim kaydı (§9), geri alma deposu (§10), root modu (§7), servis yönetimi (§8.4 ilk kısım) ve buna bağlı arayüz; kalan: dosya yöneticisi, terminal, sistem yönetiminin diğer modülleri, PWA, kurulum betiği |
| 2. Web sunucu modülü, ilk kısım | Siteler, yapılandırma, SSL, loglar, veritabanı oluşturma, yedekleme | Öneri |
| 3. Genişleme (v1.x) | Çalışma ortamları, güvenlik araçları, dağıtım, önbellek, izleme/uyarı, Docker | Sonra |
| 4. Mobil ve diller | Mobil uyumlu düzen, ek dil dosyaları, ızgara görünümü | Sonra |
| 5. İleri seçenekler | Sandbox / güvenli çalıştır, terminal komutları için kapsamlı geri alma (dosya izleme), RAR/7z, uzak yedek hedefleri | İhtiyaca göre |

Bakım notu: Aşama 1 ve 2'den sonra bile güvenlik güncellemeleri için yılda en az bir kez kontrol önerilir.

Güncelleme notu (kod tarafı, 16 Ekim 2026): Çekirdek işlevler — iki süreçli mimari, hesaplar ve ilk kurulum, denetim kaydı, geri alma deposu, root modu ve servis yönetimi — tamamlanıp test edildi (build, vet, birim/entegrasyon testleri, `-race` ve canlı duman testi ile doğrulandı). Aşama 1'in bu belgedeki kalan payı da teslim edildi: **kurtarma komutu** `atlas-panel rescue` (superuser parolasını tek seferlik yeniler, TOTP'yi kapatır, oturumları ve aktif root oturumunu sonlandırır, `RECOVERY_RESET` denetim kaydı düşer) ve §10'da sözü edilen **geri almanın uçları**: denetim kaydı listesi (`GET /api/audit` — superuser her şeyi, normal kullanıcı yalnız kendi izini), önizleme (`POST /api/undo/preview` — çakışma ve root modu gereksinimini önceden gösterir), onaylı geri alma (`POST /api/undo` — çakışırsa 409; strateji: iptal, kademeli, üzerine yazma), yeniden uygulama (`POST /api/redo`; kapsam: servis aç/kapa, dosya oluştur/sil/yeniden adlandır) ve kişisel işlem akışı. Geri alma deposu şimdilik JSON dosyalarında; SQLite + argon2id geçişi ağ erişimi gerektirdiği için sırada (mevcut depo arayüzü aynen korunarak sürdürülecek).

## 18. Çalışma Kuralı

Kodlamaya, kullanıcı açıkça «başla» demeden geçilmez. Bu belge onaylanana veya düzeltilene kadar sadece tasarım konuşulur.
