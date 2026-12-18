# Atlas Panel belgeleri

[English](README.md)

## Atlas’ı çalıştır

- [Yapay zekâ asistanına verilecek kurulum talimatı](../KURULUM.md#yapay-zekâ-ile-kurulum)
- [Hızlı başlangıç](../README.tr.md#atlası-dene) · [Ayrıntılı kurulum ve kurtarma](../KURULUM.md)
- [Cockpit, Webmin, 1Panel ve Atlas karşılaştırması](#hangi-panel-hangi-iş-için)
- [Yapılandırma örneği](../config.example.yaml)
- [Güvenlik ve özel bildirim](../SECURITY.tr.md)
- [Değişiklik günlüğü](../CHANGELOG.tr.md)

## Uygulamayı tanı

- [Mimari ve istek yolları](engineering-map.tr.md) bileşenleri kod ve testlerle eşleştirir.
- [Teknik rehber](development.tr.md) süreçleri, yetkileri, [API uçlarını](development.tr.md#5-api-haritası) ve veri saklama biçimini açıklar.
- [Doğrulama](VERIFICATION.tr.md) CI, tarayıcı ve Linux kabul koşullarını içerir.
- [Performans ölçümü](PERFORMANCE.tr.md) deneyleri tekrarlamak için gereken adımları gösterir.

## Katkıda bulun

- [Yerel kurulum ve değişiklik önerileri](../CONTRIBUTING.tr.md) · [İlk katkı örnekleri](starter-issues.tr.md)
- [Tarayıcı testleri](../e2e/README.md) · [Arayüz bağımlılıkları](vendor-prepare.md)
- [Kodlama asistanı kuralları](../AGENTS.tr.md) · [İsteğe bağlı yerel kontroller](atlas-agent-guardrails.tr.md)

## Sürüm ve inceleme

- [Önizleme](preview-0.1.0.tr.md) · [Üçüncü taraf bildirimleri](../THIRD_PARTY_NOTICES.tr.md)
- [Kararlılık](STABILIZATION.tr.md) · [Kaynak incelemesi](SOURCE_ANALYSIS.tr.md) · [Güvenlik incelemesi](SECURITY_ANALYSIS.tr.md)
- [Değişiklik önerisi şablonu](../.github/pull_request_template.tr.md) · [Claude talimatları](../CLAUDE.tr.md)

## Hangi panel hangi iş için?

| İhtiyacın | Nereden başlamalı? |
| --- | --- |
| Birden fazla sunucuyu yönetmek ve servis günlüklerini incelemek | **Cockpit** çoklu sunucu özelliği açıksa [SSH ile birden fazla sunucuya](https://docs.cockpit-project.org/cockpit-guide/latest/guide/multi-host.html) bağlanabilir. [systemd günlüklerini](https://docs.cockpit-project.org/cockpit-guide/latest/guide/feature-journal.html) doğrudan gösterir. Atlas tek sunucuyu yönetir. |
| Bir yöneticinin yaptığı değişiklikleri araştırmak | **[Webmin](https://webmin.com/docs/modules/webmin-actions-log/)** işlem kayıtlarını kullanıcı, modül ve tarihe göre süzer. Dosya değişikliklerini ayrıntılı görmek için önceden kayıt açmak gerekir. |
| Uygulama kurmak, yedeklemek ve geri yüklemek | **[1Panel](https://1panel.pro/docs/v2/user_manual/appstore/installed/)** kurulu uygulamaları yönetir ve uygulama yedeklerini geri yükler. |
| Tek bir işlemi bulup geri almak | **Atlas** desteklenen servis ve dosya işlemlerini geçmiş kaydına bağlar. Örneğin bir kopyayı geri alırken sonradan yapılan düzenlemeyi fark ederse varsayılan olarak silmeyi durdurur. |

## Teknik ayrıntılar

| Bileşen | Nasıl çalışır? |
| --- | --- |
| [Panel ve yardımcı süreç](engineering-map.tr.md) | Go ile yazılan panel, gömülü arayüzü HTTPS üzerinden sunar. Panel, systemd isteklerini Unix soketi üzerinden imzalı mesajlarla ayrı bir yetkili sürece iletir. Panel, hesabın root oturumunu denetler. Yardımcı süreç, imzalı istekte root modu işaretinin bulunmasını şart koşar. |
| [İşlem geçmişi ve geri alma](engineering-map.tr.md#durum-ve-yaşam-döngüsü) | Atlas, özet değerleriyle birbirine bağlanan işlem kayıtlarını ve geri alma bilgilerini SQLite’ta tutar. Dosya içeriklerini ayrı saklar. Her geri alma kaydı, ilgili işleme bağlıdır. |
| [Hesapların ayrılması](engineering-map.tr.md#kimlik-ve-yetkiler) | Root modu açıkken bile dosya işlemleri ve terminal, hesaba bağlı Linux kullanıcısının yetkileriyle çalışır. Landlock, dosya işlemlerini yürüten süreci sınırlar. Bu kısıtlama terminale uygulanmaz. |

[Yapılandırma](../config.example.yaml) · [API ve veri saklama rehberi](development.tr.md) · [Testler ve doğrulama](VERIFICATION.tr.md)
