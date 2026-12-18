# İlk katkı örnekleri

[English](starter-issues.md)

Başlamadan önce [açık sorunları](https://github.com/s222-5/atlas-panel/issues) ve [değişiklikleri](https://github.com/s222-5/atlas-panel/pulls) incele. Örnekteki işe hâlâ ihtiyaç olduğunu doğrula.

## Kurulumu geçici Linux sanal makinesinde tekrarla

Yeni gelen biri [kurulum rehberini](../KURULUM.md) ek bilgi olmadan uygulayabilmeli. Commit, dağıtım, çekirdek ve systemd sürümünü kaydet. Temiz makinede eksik gereksinimi, komutu veya anlaşılmayan çıktıyı belirt. Küçük bir düzeltme öner. Başka biri aynı ortamda adımı tekrarlayabilmeli. Üretim sunucusu kullanma ve tek sonucu genelleme.

## Bir arayüz mesajını iki dilde iyileştir

İşlemi veya kurtarma adımını açıklayan mesajın ekranını, rotasını ve denetimini ekle. Mevcut anahtarlarla [iki sözlüğü](../web/locales/) güncelle. Yetkiyi ve tasarımı değiştirme. `go test ./web` çalıştır, iki dilde görünümü göster ve anlatılan kurtarma adımını dene.

## Tekrarlanabilir kaynak ölçümü yap

Geçici Linux makinesinde [ölçüm yöntemini](PERFORMANCE.tr.md) uygula. Komutları, donanım sınırlarını, commit’i, senaryoyu ve arındırılmış ham sonuçları paylaş. Boşta ve yük altındaki ölçümleri ayır. Beklenmedik sonucu tekrarlamadan optimizasyon yapma. Başkası deneyi tekrarlayabilmeli. Tek ölçümü genel performans iddiasına dönüştürme.
