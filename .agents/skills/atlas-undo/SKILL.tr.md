# Denetim ve geri alma

[English](SKILL.md)

Önce [depo kurallarını](../../../AGENTS.tr.md) oku. Düzenleme öncesi [mevcut davranışı incele](../atlas-preserve/SKILL.tr.md).

İlk değişiklikten kayda, geri alma bilgisine, önizlemeye ve uygulamaya ilerle. [HTTP](../../../internal/server/audit_undo.go), [motor](../../../internal/undo/undo.go), [depo](../../../internal/db/undo.go) ve [mimariyi](../../../docs/engineering-map.tr.md) incele.

- İşlem sahipliğini, servis geri alma ve yinelemede root denetimini ve gerçek dosya işçisinde ilk hesabın yetkilerini koru.
- Bir denetim kimliği birden çok kayda bağlanabilir. Tüm grubu önizle ve uygula. Kısmi sonuçlarda tamamlanan kimlikleri ve tekrar denemeyi koru. Zincirleme sırayı değiştirirken en az iki yeni düzenlemeyle sına.
- İlk yazılan baytları veya durumu temel al. Özeti olmayan eski kayıtları hesaba kat. Önizlemeden sonra uygulama anında [dosya işçisinde](../../../internal/workspace/file_worker.go) de yeniden doğrula.
- İçerik kaydı oluşturmayı, yineleme başvurularını ve temizliği izle. Kurtarma verisini işlemin ömrü boyunca sakla.

[Motor](../../../internal/undo/engine_api_test.go) ve [HTTP testlerini](../../../internal/server/audit_undo_test.go) kullan. Toplu önizleme veya çakışma değiştiğinde [tarayıcı senaryolarını](../../../e2e/tests/services-audit.spec.js) çalıştır. İlgisiz içerik korunmalı.
