# Kararlılık ve sürekli geliştirme

[English](STABILIZATION.md)

Atlas geliştirilmekte olan bir önizlemedir. Kararlılık çalışmaları bakım sürecinin bir aşamasıdır. Aşağıdaki plan [PR #8](https://github.com/s222-5/atlas-panel/pull/8) hazırlığını belgeler. Bir daldaki değişiklik ancak yönetici birleştirip yayımladığında sürüme girer.

## Öncelikler

| Öncelik | İş | Durum ve kanıt |
| --- | --- | --- |
| P0 | Kopya ve arşiv geri alırken sonraki düzenlemeleri eski kayıt ve işçi yolunda koru | PR #8 düzeltmesi ve [regresyon testleri](VERIFICATION.tr.md) |
| P0 | UID/GID, Landlock, yardımcı soketi, root ve servisler | Geçici Linux kabulü gerekli |
| P0 | Kurulum, yedek ve kurtarma | Geçici Linux kabulü gerekli |
| P1 | Pano ve servislerde systemd durumları | PR #4, PR #8’e alındı. Tarayıcı testi eklendi |
| P1 | Yerel yazı tipi ve gerçek ölçüm geçmişi | PR #5, PR #8’e alındı. Gömme ve tarayıcı testleri eklendi |
| P1 | Geri alma odağı ve Escape | PR #7, PR #8’e alındı. Tarayıcı testi eklendi |
| P1 | CI tarayıcı testleri | PR #8 ile ayrı Linux işi eklendi. Adayın kontrollerine bak |
| P1 | Terminal, oturum ve bağımlılıklar | Daha geniş doğrulama ve tarama gerekli |
| P2 | Kaynak ölçümü ve kanıta dayalı iyileştirme | Yöntem belgelendi. Başlangıç ölçümü iddiası yok |
| P2 | Katkı ve bakım belgeleri | Formlar, PR şablonu, iki dilde rehber ve bildirim politikası hazırlandı |

## Kararlı sürüm öncesinde

- [ ] P0 dağıtım ve kurtarma koşulları tekrarlanabilir kanıtla karşılandı.
- [ ] Aynı aday Go, race, vet, Linux derlemesi ve tarayıcı testlerinden geçti.
- [ ] Gerçek Linux dağıtım ve kurtarma kabulü hata ve retler dahil geçti.
- [ ] Bağımlılık bulguları ve bildirimleri incelendi. Engelleyici bulgu kalmadı.
- [ ] Başlangıç kaynak ölçümü ve sürüm sınırları kaydedildi.
- [x] Yönetici proje kodunun MIT lisansını onayladı. Bağımlılık lisansları ayrı kaldı.
- [ ] Özel bildirim formunu duyurmadan önce GitHub ayarı doğrulandı.
- [ ] Yönetici birleştirme ve sürümü onayladı.

Yol tabanlı dosya işlemleri tüm dış değişikliklere karşı atomik değildir. Arşivde sonraki öğe başarısız olursa tamamlananlar kalabilir. Bu sınırlar PR #8’deki içerik doğrulama düzeltmesinden bağımsızdır.

## Bakım

Sorunları sınıflandır, regresyonları izle, küçük değişiklikler gönder, sürüm notlarını ve kullanıcı geri bildirimlerini güncel tut. Yapay zekâ tekrarlama ve incelemede yardımcı olabilir. Doğrulama, birleştirme ve yayımlama sorumluluğu yöneticidedir. Yeni ürün ve arayüz çalışmalarında güvenlik ve veri sözleşmelerini koru.
