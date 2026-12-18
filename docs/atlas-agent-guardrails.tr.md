# Katkıda bulunanlar için yerel kontroller

[English](atlas-agent-guardrails.md)

[Görev rehberlerini](../AGENTS.tr.md#görev-rehberleri) her düzenleyicide açabilirsin. Kanca kurmak isteğe bağlıdır.

## İstediğinde çalıştır

Tam depo kopyasında go.mod sürümü, Git, Python 3 ve Node.js kullan. Yarış algılayıcısı desteklenen bir sistemle C derleyicisi gerektirir.

```sh
python3 -B -m unittest discover -s scripts -p 'test_atlas_agent_hook.py'
sh scripts/atlas-verify.sh
```

İlk komut, komut sınıflandırmasını sınar ve pre-push betiğine yapay Git başvuruları gönderir. Uzak sunucuya bağlanmaz. CI’daki Contributor checks işi kanca kurmadan bu testleri, örnek JSON’u ve kabuk sözdizimini kontrol eder.

İkinci komut Go testlerini ve Linux derlemesini de yürütür. [Tarayıcı](../e2e/README.md) ve [Linux kabul testlerini](VERIFICATION.tr.md) ayrıca çalıştır. Uygulanamayanları kaydet.

## İsteğe bağlı bütünleştirmeler

[İki Git kancasını](../.githooks/), `git config --show-origin --get core.hooksPath` çıktısını ve Git dizinindeki kancaları incele. Mevcut kancaları koru ve kontrolleri elle çalıştır.

Kanca ve özel yol yoksa `git config --local core.hooksPath .githooks` ikisini etkinleştirir. Commit denetimi tüm değişikliklerin hazırlama alanında olmasını ister, izlenmeyen dosyaları reddeder. Gönderim denetimi main güncellemelerini ve uzak silmeleri engeller. Yalnız bu ayarı kendin yaptıysan `git config --local --unset core.hooksPath` ile geri al.

[Asistan örneği](examples/atlas-hooks.json) etkin değildir. Önce [Python işleyicisini](../scripts/atlas_agent_hook.py) incele. Git durumunu okuduğu için yerel dosya adları sohbete girebilir. Durdurma uyarısı ilgisiz dosyalarda da tetiklenebilir. Uyarıyı kaldırmak için başkasının çalışmasını hazırlama.

Filtre yaygın açık komutları tanır. Takma adlar, değişkenler ve örtük hedefler gözden kaçabilir. Gerçek hedefi ve farkı kontrol et. Kancalar erişim denetimi veya test kanıtı sağlamaz.
