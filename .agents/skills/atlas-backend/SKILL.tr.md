# HTTP ve veri saklama davranışı

[English](SKILL.md)

Önce [depo kurallarını](../../../AGENTS.tr.md) oku. Düzenleme öncesi [mevcut davranışı incele](../atlas-preserve/SKILL.tr.md).

[Rotadan](../../../internal/server/server.go) başlayıp [mimariyi](../../../docs/engineering-map.tr.md) ve [mevcut API’yi](../../../docs/development.tr.md) incele.

1. Ara katmanlardan işleyiciye, işlemi yapan hesaba, depoya ve denetim kaydına ilerle. Oturum, rol ve etkin root modu ayrı denetimlerdir. Arayüz düğmeleri değişse bile sunucuda sahipliği doğrula.
2. Görev gerektirmedikçe istek ve yanıt biçimini koru. Normal HTTP rotasından başarıyı, reddi ve kaydedilen durumu sına.
3. SQLite başlangıç DDL’sini SQL referansıyla karşılaştır. Uyumluluk etkileniyorsa yeni ve mevcut verilerle açılışı dene. Kayıt biçimi değişiyorsa göçü ve zincir denetimini oku.
4. Giriş ve kurtarmada süre, iptal ve tek kullanımlık tüketimi mevcut oturum ve test yardımcılarıyla doğrula.

`go test ./internal/server ./internal/auth ./internal/rootmode ./internal/db` veya ilgili paketleri çalıştır. İstek biçimi veya kurtarma akışı değiştiyse tarayıcı senaryosu ekle. [HTTP](../../../internal/server/) · [Göç](../../../internal/db/migrate_test.go)
