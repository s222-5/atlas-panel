import json
import collections

VALUES = {
    'en': {
        "files.transfers": "Transfers",
        "files.transferSummary": "{active} active · {done} done · {total} total",
        "files.transferCancelAll": "Cancel all",
        "files.transferClear": "Clear finished",
        "files.transferSkipped": "Skipped",
        "files.transferCancelled": "Cancelled",
        "files.transferHashing": "Hashing…",
        "files.conflictPolicy": "On existing file",
        "files.conflictOverwrite": "Overwrite",
        "files.conflictRename": "Rename",
        "files.conflictSkip": "Skip",
    },
    'tr': {
        "files.transfers": "Aktarımlar",
        "files.transferSummary": "{active} etkin · {done} tamamlandı · {total} toplam",
        "files.transferCancelAll": "Tümünü iptal et",
        "files.transferClear": "Bitenleri temizle",
        "files.transferSkipped": "Atlandı",
        "files.transferCancelled": "İptal edildi",
        "files.transferHashing": "Hash hesaplanıyor…",
        "files.conflictPolicy": "Aynı adlı dosyada",
        "files.conflictOverwrite": "Üzerine yaz",
        "files.conflictRename": "Yeniden adlandır",
        "files.conflictSkip": "Atla",
    },
}

for lang, vals in VALUES.items():
    path = 'web/locales/%s.json' % lang
    with open(path) as fh:
        data = json.load(fh, object_pairs_hook=collections.OrderedDict)
    data.update(vals)
    with open(path, 'w') as fh:
        json.dump(data, fh, ensure_ascii=False, indent=2)
        fh.write('\n')
print('locales updated')
