# Atlas Panel kaynak incelemesi

[English](SOURCE_ANALYSIS.md)

14 Aralık 2026 tarihinde main dalındaki `757718731cd576eaf5d9fad5feef064a0d34f356` için kısmi statik incelemedir. Üretime hazırlık belgesi veya tam denetim değildir. [PR #8](https://github.com/s222-5/atlas-panel/pull/8) sonrasındaki durumu değerlendirirken [doğrulama sonuçlarını](VERIFICATION.tr.md) incele.

## Kapsam

Tam Git ağacında vendor/, web/vendor/ ve docs/media/ dışında 172 dosya vardı. Bunların 115’i Go dosyasıydı ve 36’sı test içeriyordu. Ayrıca 16 uygulama JavaScript modülü ve dört Playwright senaryo dosyası vardı. Sayılar o sürümün envanteridir.

## Mimari

[İstek yolları](engineering-map.tr.md) Go panelini, gömülü arayüzü, SQLite’ı ve yetkili işlemleri HTTP’den ayıran imzalı Unix soketini gösterir. Dosya işçisi hesap kimliğiyle ve Landlock altında çalışır. PTY aynı hesap kimliğini kullanır, dosya işçisinin Landlock sınırını devralmaz. Hedef systemd ve dosyalar için Landlock ABI 3+ kullanan Linux’tur. Go tabanı 1.26.12’dir.

| Bileşen | Kaynak | İnceleme |
| --- | --- | --- |
| Kimlik | [crypto](../internal/auth/crypto.go), [session](../internal/auth/session.go), [middleware](../internal/server/middleware.go) | Argon2id, eski uyumluluk ve CSRF var. Oturum süresi, hız sınırı ve eşzamanlı girişi incele |
| Yardımcı ve servisler | [IPC signer](../internal/ipc/signer.go), [services](../internal/services/services.go) | İmzalı mesajlar ve türü belirli işlemler var. Linux’ta tekrar, soket ve yetki denetimini doğrula |
| Çalışma alanları | [Landlock](../internal/workspace/landlock_linux.go), [worker](../internal/workspace/file_worker.go) | Gerçek Linux’ta yol sınırlarını, sembolik bağlantıları, arşiv açmayı ve hesap ayrımını incele |
| Denetim ve kurtarma | [engine](../internal/undo/undo.go), [audit](../internal/audit/audit.go) | Özet zinciri ve içerik deposu var. Toplu geri alma açığı ilk öncelik |
| Veritabanı | [initialization](../internal/db/db.go), [migrations](../internal/db/migrate.go) | WAL, yabancı anahtarlar, kilit bekleme süresi, kurtarma, kesintili göç ve tutarlılığı doğrula |
| Arayüz | [dashboard](../web/js/views/dashboard.js), [router](../web/js/core/router.js) | Durum ve ölçüm sorunları için değişiklik önerildi. Eski istekleri ve kapanış temizliğini incele |
| Terminal | [handler](../internal/server/terminal.go), [PTY](../internal/terminal/pty.go) | HTTPS kaynağı denetleniyor. Gerçek kimlik, oturum iptali ve alt süreç temizliğini sına |

## İlk sürümde doğrulanan kusurlar

- [Kopyalama](../internal/server/files_mutate.go) ve [arşiv açma](../internal/server/files_transfer.go) yalnız yolu [kaydettiği](../internal/undo/undo.go) için sonraki düzenlemeler kaybolabiliyordu. Doğrudan işlem, işçi ve eski kayıt uyumluluğu birlikte ele alınmalıydı.
- Pano ve Servisler ekranlarında failed ve inactive aynı kırmızı Stopped etiketiyle görünüyordu. [PR #4](https://github.com/s222-5/atlas-panel/pull/4)
- Pano yapay ölçüm geçmişi ve sabit disk etiketiyle açılıyordu. CSP harici yazı tipini engelliyordu. [PR #5](https://github.com/s222-5/atlas-panel/pull/5)
- Geri alma penceresinde klavye odağı sorunu [ilk katkı görevlerinde](starter-issues.tr.md) belgelenmişti.

## Başlangıç doğrulaması

[İlk CI çalışması](https://github.com/s222-5/atlas-panel/actions/runs/47622060418) ile PR #4 ve #5 kendi kontrollerinden geçti. O dönemde Go biçimi, modüller, vet, testler, yarışlar, JS sözdizimi ve Linux derlemesi denetleniyordu. Playwright henüz yoktu. Yeni yerel tam test, kapsam oranı, üretim dağıtımı, tam güvenlik denetimi veya performans ölçümü kaydedilmemişti. Sonraki denemeler ve tarayıcı işi [ayrıca belgelendi](VERIFICATION.tr.md).

## Yön

Kararlılık sırasında mimariyi ve çalışan davranışı koru. Sürüm koşullarından sonra küçük incelenmiş değişiklikler, ölçülen kaynak bütçeleri ve erişilebilir katkı görevleriyle devam et. [Kararlılık](STABILIZATION.tr.md) · [Güvenlik](SECURITY_ANALYSIS.tr.md) · [Ölçümler](PERFORMANCE.tr.md)
