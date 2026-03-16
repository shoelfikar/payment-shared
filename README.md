# payment-shared

Kode Go bersama untuk Payment Orchestration Gateway. Repository ini dipasang sebagai submodule di [payment-platform](https://github.com/shoelfikar/payment-platform), yang memuat dokumentasi dan cara menjalankan seluruh sistem.

| Folder | Isi |
|---|---|
| `kit/config` | Pembaca konfigurasi. Menolak Xendit key yang bukan test mode |

```bash
make test
make lint
make vuln
```
