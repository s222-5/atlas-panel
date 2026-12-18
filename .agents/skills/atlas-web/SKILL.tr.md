# Gömülü arayüzü değiştir ve sına

[English](SKILL.md)

Önce [depo kurallarını](../../../AGENTS.tr.md) oku. Düzenleme öncesi [mevcut davranışı incele](../atlas-preserve/SKILL.tr.md).

[Görünümleri](../../../web/js/views/), [index.html](../../../web/index.html) ve [app.js](../../../web/js/app.js) dosyalarını incele. HTTP ucunu [haritadan](../../../docs/engineering-map.tr.md) bul.

- Gömme kurallarını, yolları, içe aktarmaları ve mevcut yerel bileşenleri koru. HTML ve statik rotaları doğrula.
- Çeviri yardımcılarını kullan. Anahtarları iki dile birlikte ekle. Erişilebilir roller ve etiketlerle sına.
- Görünüm açılıp kapanırken odağı, eski yanıtları ve temizliği izle. Pencereleri, eşzamansız önizlemeleri, gezinmeyi ve terminal soketinin kapanıp yeniden bağlanmasını dene.
- Geçici hesaplarla Playwright kullan. Beklenen hatalara yalnız dar kapsamlı istisna ve sonuç doğrulaması ekle. Beklenmeyen hata kontrollerini koru.

`go test ./web` ile çeviri ve gömmeyi sına. e2e/ içinde `npm test -- <file>` çalıştır. Chromium veya kurulu Chrome için [rehbere](../../../e2e/README.md) bak. Etkilenen geniş ve dar düzenlerle iki dili doğrula.
