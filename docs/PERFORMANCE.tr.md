# Performans ölçüm yöntemi

[English](PERFORMANCE.md)

Burada yayımlanmış ölçüm yok. Aşağıdaki değerler geçici hedeflerdir.

## Ortam

Commit SHA, derleme seçenekleri, dağıtım, çekirdek, mimari, işlemci modeli, sanal çekirdek sayısı, RAM, depolama türü, Go ve tarayıcı sürümleri ile panel ve yardımcının sanal makinede çalışıp çalışmadığını kaydet. systemd ve Landlock ABI 3+ kullanan geçici bir Linux sanal makinesinde aynı yükü en az üç kez uygula. Panel ve yardımcı süreç için ayrı ve toplam sonuçları, örnek sayısını, ortancayı ve üst yüzdelikleri bildir.

| Ölçüt | Geçici hedef | Sonuç |
| --- | --- | --- |
| Boşta toplam RSS | Giriş ve parola hesaplama dışında 50 MiB altı | Ölçülmedi |
| Boşta toplam CPU | 5 dakikada bir mantıksal çekirdeğin %1’inden az | Ölçülmedi |
| Sürüm ikilisi | 50 MiB altı | Ölçülmedi |
| Hafif yerel API p95 | Belirtilen hafif yükte 100 ms altı | Ölçülmedi |
| Açılıştan sağlıklı HTTPS yanıtına | Hazır veri dizininde 3 saniye altı | Ölçülmedi |
| Çalışma sırasında gerekli dış istek | 0 | Uçtan uca ölçülmedi |

Önce başlangıç değerlerini ölç. Hedefler donanıma uymuyorsa kanıtla güncelle. Gerilemeleri gizleme.

## Yöntem

1. `scripts/build.sh` ile derle. Seçenekleri ve bayt boyutunu kaydet.
2. Isınma sonrasında önce tarayıcı kapalıyken, sonra tek pano açıkken beşer dakika RSS, CPU, servis süreçleri ve sistem yükünü örnekle. systemd, ps veya pidstat kullan. Makine yüzdesiyle çekirdek yüzdesini karıştırma.
3. Oturum açmış deneme hesabıyla /api/system/metrics gibi okuma uçlarını giriş, aktarım ve servis değişikliklerinden ayrı ölç. Eşzamanlılık, istek sayısı, p50/p95/p99, hata oranı ve TLS kapsamını belirt.
4. Hız sınırlarını koruyarak 1, 5 ve 10 eşzamanlı giriş dene. Argon2id her hesaplama için 64 MiB bellek parametresi kullanır. Kimlik doğrulamayı zayıflatmadan tepe RSS, gecikme ve retleri izle.
5. Sabit sayı ve boyutta dosyalarla listeleme, aktarım, içerik ve temizliği doğrula. Pano ve terminal arasında tekrar geçiş yap. Temizlik sonrası belleği ve alt süreç sayılarını karşılaştır.
6. En az 30 dakika karma yükte sızıntı, çökme, zaman aşımı ve veritabanı çekişmesini kaydet.
7. Kurulumdan sonra dış ağı engelle. Tarayıcı akışlarını ve istek günlüklerini incele.

## Sonuç şablonu

| Commit ve ortam | Yük | Tekrar | Ortanca ve p95 | Tepe RSS | Hatalar | Ham kanıt |
| --- | --- | --- | --- | --- | --- | --- |
| Bekliyor | Bekliyor | — | — | — | — | — |

Yalnız tekrarlanabilir sonuçları, sınırları ve hassas verilerden arındırılmış ölçüm bağlantılarını yayımla. Panelleri karşılaştırırken eşdeğer ortam ve yük kullan.
