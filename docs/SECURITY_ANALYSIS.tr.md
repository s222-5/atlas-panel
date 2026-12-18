# Güvenlik inceleme planı ve mevcut kanıtlar

[English](SECURITY_ANALYSIS.md)

14 Aralık 2026 tarihli kısmi kaynak incelemesidir. Bağımsız denetim veya açık bulunmadığı garantisi yoktur. Geçici Linux sistemleri, deneme hesapları ve üretim dışı veri kullan.

## Güven sınırları

Tarayıcıdan HTTPS paneline, oradan imzalı IPC ile ayrıcalıklı yardımcıya ve systemd, dosya işçisi veya PTY’ye geçilir. SQLite ve geri alma deposu hassas durum saklar. Root modu ayrıcalıklı panel işlemlerini denetler. Çalışma alanının Linux kimliği değişmemelidir. Landlock dosya işçisini sınırlar. Tüm kabuk süreçlerini kapsamaz.

## Gözlenen denetimler

- [Argon2id](../internal/auth/crypto.go) 64 MiB bellek, üç geçiş ve dört paralel hat kullanır. Eski PBKDF2 desteklenir.
- [Ara katman](../internal/server/middleware.go) çift gönderimli CSRF karşılaştırması ve CSP uygular.
- [IPC imzası](../internal/ipc/signer.go) HMAC-SHA256 kullanır.
- [Terminal](../internal/server/terminal.go) HTTPS WebSocket kaynağının eşleşmesini arar.
- [Landlock ABI 3+](../internal/workspace/landlock_linux.go) hesap bazlı dosya erişimini sınırlar.
- [Denetim kaydı](../internal/audit/audit.go) ve [içerik adresli geri alma](../internal/undo/undo.go) birlikte çalışır.

Kontrollerin varlığı doğru uygulandıklarını kanıtlamaz. Tüm veriyi yeniden yazabilen saldırgana karşı özet zinciri tek başına yeterli değildir.

## Sürüm için gereken doğrulamalar

| Alan | Kabul kanıtı |
| --- | --- |
| Geri alma | Sonraki düzenlemeler korunur, çakışma istenmeyen kısmi silme yaratmaz, doğrudan ve işçi yolları sınanır, eski kayıtlar güvenle ele alınır |
| Kimlik | Başka hesabın verisini okuma, yazma ve geri alma reddedilir. PTY UID/GID, root süresi ve iptali doğrulanır |
| Yardımcı | Geçersiz, eski ve tekrarlanan istekler reddedilir. Soket izinleri ve çağıran denetlenir. Yalnız izinli işlemler systemd’ye ulaşır |
| Dosyalar | Yol geçişi, sembolik bağlantı, arşivden kaçış, yükleme boyutu ve yarım aktarım sınanır. Başka hesap etkilenmez |
| Oturum | Hatalı bilgiler, hız sınırı, çıkış, süre, iptal ve CSRF denetlenir. Canlı terminal gerektiğinde kapanır |
| Kurtarma | Veritabanı, WAL ve içerik tutarlılığı, kesinti, yedekleme, geri yükleme ve göç sınanır |
| Dağıtım | systemd, veri izinleri, TLS ve özel ağ erişimi incelenir |
| Bağımlılıklar | govulncheck ve paket lisansları incelenir. Araç sürümü, commit, tarih ve işlem gerektiren bulgular kaydedilir |

Toplu geri almada veri kaybı başlangıçta tekrarlanmış ve PR #8 ile düzeltilmiştir. [Doğrulama kapsamına](VERIFICATION.tr.md) bak. Diğer satırlar inceleme görevleridir. Kanıtsız başarı veya açık bildirme.

## Bildirim

[Özel bildirim politikasını](../SECURITY.tr.md) izle. Form kapalıysa hassas içerik yayımlamadan özel iletişim iste. Bu belge GitHub ayarını açmaz. Önizlemeyi özel ağdaki geçici makinede değerlendir.
