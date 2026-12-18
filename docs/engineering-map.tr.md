# Atlas Panel mimari haritası

[English](engineering-map.md)

İsteklerin geçtiği kodu ve testleri burada bulabilirsin. [Teknik rehber](development.tr.md) API alanlarını, yapılandırmayı ve arayüzü açıklar. Geçerli davranışı bağlantılardaki kaynak kod belirler.

```mermaid
flowchart LR
    Browser[Tarayıcı] -->|HTTPS ve WebSocket| Panel[Atlas paneli]
    Panel -->|oturum, denetim ve geri alma| DB[(SQLite)]
    Panel -->|özgün dosya| Blobs[Geri alma deposu]
    Panel -->|imzalı Unix soketi| Helper[Yetkili yardımcı]
    Helper --> Systemd[systemd]
    Helper --> Worker[Dosya işçisi]
    Helper --> Shell[PTY kabuğu]
    Worker --> Home[(Ev dizini)]
    Shell --> Home
```

[Başlangıç kodu](../cmd/atlas-panel/main.go) depoyu, HTTP sunucusunu, IPC istemcisini ve geri alma motorunu bağlar. Dosya işçisi ve PTY hesabın Linux kimliğiyle çalışır. Landlock dosya işçisini sınırlar.

## Bir değişikliği izle

| Alan | İstek yolu | Testler |
| --- | --- | --- |
| Kurulum ve hesap güvenliği | [server.go](../internal/server/server.go) → [auth_login.go](../internal/server/auth_login.go) veya [auth_me.go](../internal/server/auth_me.go) → [auth](../internal/auth/) → [db](../internal/db/) | [login_test.go](../internal/server/login_test.go), [me_sessions_stream_test.go](../internal/server/me_sessions_stream_test.go), [auth.spec.js](../e2e/tests/auth.spec.js) |
| systemd ve root modu | [services.go](../internal/server/services.go) → [rootmode](../internal/rootmode/) → [ipc](../internal/ipc/) → [register.go](../internal/services/register.go) | [manager_test.go](../internal/rootmode/manager_test.go), [ipc_test.go](../internal/ipc/ipc_test.go), [services_flow_test.go](../internal/server/services_flow_test.go), [services-audit.spec.js](../e2e/tests/services-audit.spec.js) |
| Çalışma alanı ve kabuk | [workspaces.go](../internal/server/workspaces.go) veya [terminal.go](../internal/server/terminal.go) → [workspace](../internal/workspace/) → [file_worker.go](../internal/workspace/file_worker.go) veya [shell.go](../internal/workspace/shell.go) | [files_test.go](../internal/workspace/files_test.go), [files_mutate_flow_test.go](../internal/server/files_mutate_flow_test.go), [terminal_test.go](../internal/terminal/terminal_test.go) |
| Dosyalar ve yükleme | [server.go](../internal/server/server.go) → [filesystem.go](../internal/filemanager/filesystem.go) → [filemanager](../internal/filemanager/) veya [transfer](../internal/transfer/) | [files_trash_flow_test.go](../internal/server/files_trash_flow_test.go), [files_transfer_flow_test.go](../internal/server/files_transfer_flow_test.go), [files.spec.js](../e2e/tests/files.spec.js) |
| Denetim ve geri alma | [server](../internal/server/) → [audit.go](../internal/audit/audit.go) → [undo.go](../internal/undo/undo.go) and [undo.go](../internal/db/undo.go) → [audit_undo.go](../internal/server/audit_undo.go) | [audit_test.go](../internal/audit/audit_test.go), [engine_api_test.go](../internal/undo/engine_api_test.go), [audit_undo_test.go](../internal/server/audit_undo_test.go), [services-audit.spec.js](../e2e/tests/services-audit.spec.js) |
| Gömülü arayüz | [embed.go](../web/embed.go) → [index.html](../web/index.html) → [app.js](../web/js/app.js) → [router.js](../web/js/core/router.js) | [embed_test.go](../web/embed_test.go), [tests](../e2e/tests/) |

## Paketler arası sözleşmeler

### Kimlik ve yetkiler

HTTP oturumu işlemi yapan hesabı belirler. Root modu aynı kullanıcının oturumlarında paylaşılabilir. Normal çalışma alanı doğrulanmış hesaptan seçilir. Servis değişiklikleri HTTP ve yardımcı süreçte root modu gerektirir. Yeni rota tek başına IPC yetkisi vermez. Root modu dosya ve terminalin Linux kimliğini değiştirmez.

[Motor](../internal/undo/undo.go), Linux üzerinde dosya geçmişini ilk işlem sahibinin alanında uygular. Kaydı görme hakkı ve işletim sistemi yetkisi ayrı denetlenir. [Alan bağlantısı](../cmd/atlas-panel/main.go)

### Durum ve yaşam döngüsü

SQLite hesapları, oturumları, root durumunu, denetim ve geri alma bilgilerini saklar. İçerik, TLS dosyaları ve geçici yüklemeler veri dizininde bulunur. Yükleme oturum bilgisi bellektedir. Her uçtan uca senaryo yeni kaynaklarla başlar.

Panel ve rescue aynı özel veri dizini kilidini kullanır. [SQLite başlangıcı](../internal/db/) [şemayı](../internal/db/schema.go) uygular. Tek seferlik JSON göçü işlemi tamamlamadan zinciri doğrular. [Göç testleri](../internal/db/migrate_test.go) eski kurulumlarla uyumluluğu korur.

[Denetim kayıtları](../internal/audit/audit.go) sıra ve özetle bağlanır. Geri alma kayıtları aynı işlem kimliğinde gruplanabilir. Parametre ve göç değişikliklerinde [zincir doğrulamasını](../internal/db/chain.go) koru.

### Geri alma ve dosyalar

Yazma ve yüklemelerde içerik kanıtı tutulur. Yeni kopya, ZIP oluşturma ve arşiv açmada yazılan baytların özeti işçiden her geri alma kaydına aktarılır. Kullanılabilir özeti olmayan eski oluşturma kayıtları varsayılan olarak çakışır. Sonradan okumak yazma anındaki kanıtın yerini tutmaz.

Önizlemeden sonra uygulama anında tekrar denetim yapılır. İşçi son yol bileşenini koruyarak yerine konan sembolik bağlantıları saptar. Zincirleme geri alma en yeni bağımlı işlemle başlar. Sonraki adım çakışırsa HTTP yanıtı tamamlanan kimlikleri içerebilir. Denetimle uygulama arasında dış değişiklik olabilir.

Dosya türü, yol, çakışma veya yineleme değiştiğinde hem yerel [motoru](../internal/undo/undo.go) hem [Linux işçisini](../internal/workspace/file_worker.go) incele.

### Tarayıcı yaşam döngüsü

go:embed ile gelen yollar ve import map hedefleri ikiliye gömülmelidir. Görünüm değiştiğinde süren istekleri hesaba kat. Dinleyicileri, zamanlayıcıları ve WebSocket bağlantılarını temizle. İki dilde aynı anahtarları kullan. Tarayıcı testleri dış istekleri engeller, aynı geçici sunucuda API ve arayüzü doğrular.

| Ortam | Kanıt |
| --- | --- |
| Go testleri | Veri, motor, HTTP, IPC, desteklenen PTY ve gömülü içerik bütünlüğü |
| [Playwright](../e2e/README.md) | Gerçek arayüz ve HTTP, geçici SQLite, taklit servisle imzalı IPC ve taklit terminal bağlantısı |
| Geçici Linux kurulumu | Gerçek servisler, yardımcı başlangıcı, soket izinleri, UID/GID, Landlock ve kullanıcı kabukları |
