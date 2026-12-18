# Üçüncü taraf bildirimleri

[English](THIRD_PARTY_NOTICES.md)

Atlas, üçüncü taraf kaynak kodu ve tarayıcı bileşenleri içerir. Kaynak kodu veya derlenmiş paketleri yeniden dağıtırken özgün telif ve lisans bildirimlerini koru. Atlas’ın kendi koduna uygulanan [MIT lisansı](LICENSE) diğer bileşenlerin koşullarını değiştirmez.

| Bileşen | Sürüm listesi | Lisanslar |
| --- | --- | --- |
| Go bağımlılıkları | [go.mod](go.mod), [vendor/modules.txt](vendor/modules.txt) | [vendor/](vendor/) altında her bağımlılığın LICENSE dosyası ve diğer bildirimleri |
| CodeMirror, Lezer ve tarayıcı yardımcıları | [Tarayıcı paketleri](web/vendor/MANIFEST.json) | [web/vendor/cm/](web/vendor/cm/) altındaki LICENSE dosyaları |
| xterm.js | [Tarayıcı paketleri](web/vendor/MANIFEST.json) | [xterm](web/vendor/xterm/LICENSE-xterm), [fit eklentisi](web/vendor/xterm/LICENSE-addon-fit), [web-links eklentisi](web/vendor/xterm/LICENSE-addon-web-links) |

[Bağımlılıkları hazırlama](docs/vendor-prepare.md) adımlarını izle. Güncellemelerde paket içeriklerini incele ve gerekli bildirimleri koru. Her paketin özgün lisans metni geçerlidir.
