# Değişiklik günlüğü

[English](CHANGELOG.md)

Atlas önizleme aşamasında. Henüz kararlı sürüm yok.

## [0.1.0-preview.1](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

İlk önizlemeyi özel ağdaki geçici bir Linux sanal makinesinde dene. Bu sürüm [#8](https://github.com/s222-5/atlas-panel/pull/8), [#9](https://github.com/s222-5/atlas-panel/pull/9) ve [#2](https://github.com/s222-5/atlas-panel/pull/2) değişikliklerini içerir.

### Düzeltmeler

- systemd bellekteki tanımı kaldırsa bile durdurulan servisler görünür kalıyor. Eski yenileme yanıtları yok sayılıyor.
- Yardımcı süreç başlatma koşullarını bekliyor ve hazır olduğunu systemd’ye bildiriyor.
- İlk yönetici kodu geçici bir dosyadan okunuyor ve 15 dakika sonra geçerliliğini yitiriyor.
- Kopyalama, ZIP oluşturma ve arşiv açma sırasında yazılan içeriğin özeti saklanıyor. Geri alma varsayılan olarak sonraki düzenlemeleri algılıyor. Yeterli bilgi içermeyen eski oluşturma kayıtlarında silme yerine çakışma bildiriliyor.
- Dosyanın yerine geçen sembolik bağlantılar geri alma sırasında tür denetiminden geçiyor.
- Mevcut hedefin üzerine ZIP oluşturma engelleniyor. Arşiv yazma hataları bildiriliyor.
- Pano ve Servisler ekranlarında etkin, etkin olmayan, geçişteki ve başarısız durumlar ayrılıyor.
- Engellenen harici yazı tipi isteği, yapay ölçüm geçmişi ve dayanaksız disk etiketi kaldırıldı.
- Geri alma penceresi klavye odağını koruyor ve kapanınca odağı önceki denetime döndürüyor.

### Bakım

- Go 1.26.12 veya üzeri gerekiyor. Paketlemeden önce kaynak kod ve Linux ikilisi taranıyor.
- İsteğe bağlı katkı kancaları yerelde etkinleştirilmeden CI’da sınanıyor.
- Projenin kendi kodu için onaylanan MIT lisansı eklendi. Bağımlılık bildirimleri korundu.
- Go kontrollerine Linux üzerinde tarayıcı testleri eklendi.
- Katkı formları, bakım ve güvenlik bildirim rehberleri ile lisans yolları eklendi.
- Başlangıç hatalarının tekrarı, test sınırları ve Linux kabul koşulları belgelendi.

### Bilinen sınırlar

Boş sunucuya kurtarma ve eşzamanlı oturumlarda root modu hâlâ inceleniyor. Ayrı hesaplar kullan ve üretim verilerinden kaçın. Dışarıdan eşzamanlı değişiklikler dosya işlemlerini etkileyebilir. Arşiv açılırken hata oluşursa önceden çıkarılan dosyalar kalabilir. Zorla işlem seçeneği içerik çakışmalarını atlar.
