# Linux çalışma alanları ve yardımcı süreç

[English](SKILL.md)

Önce [depo kurallarını](../../../AGENTS.tr.md) oku. Düzenleme öncesi [mevcut davranışı incele](../atlas-preserve/SKILL.tr.md).

[İsteği](../../../internal/server/workspaces.go) [çalışma alanına](../../../internal/workspace/), [IPC’ye](../../../internal/ipc/) ve [systemd birimlerine](../../../systemd/) kadar izle. Süreç sorumluluğunu değiştirmeden önce [kimlik kurallarını](../../../docs/engineering-map.tr.md) oku.

- Süreci ve Linux kullanıcısını belirle. Çalışma alanını doğrulanmış hesaba bağla. Kurtarma ve geri almada asıl işlem sahibinin kimliğini koru. Root modu çalışma alanı kimliğini değiştirmez.
- İmzalı protokolü ve yardımcı taraftaki doğrulamayı koru. Yeni işleyiciler ve taşınan servis işlemlerinde her iki girişte yetkiyi denetle. Yardımcı hatasını çağırana bildir.
- Yerel dosya yöneticisini ve işçiyi izle. Hata aktarımı, eksik gövdeler ve yeniden deneme sonrası durumu sına. Landlock işlemi yapan iş parçacığında uygulanır.
- Kabuk için hesap hazırlama, PTY, WebSocket temizliği ve denetim olaylarını incele. Dosya yalıtımıyla kabuk kimliğini ayrı sına.

`go test ./internal/workspace ./internal/ipc ./internal/services ./internal/terminal ./internal/server` ile başla. Go ve tarayıcı ortamları protokolü ve HTTP’yi sınar. Hesap oluşturma, Landlock, systemd başlangıcı ve soket sahipliğini [geçici Linux kurulumunda](../../../KURULUM.md) doğrula.
