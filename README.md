# payment-shared

Kode Go bersama untuk Payment Orchestration Gateway. Repository ini dipasang sebagai submodule di [payment-platform](https://github.com/shoelfikar/payment-platform), yang memuat dokumentasi dan cara menjalankan seluruh sistem.

| Folder | Isi |
|---|---|
| `proto/` | Kontrak gRPC dan event Kafka |
| `gen/` | Kode Go hasil generate dari `proto/`. Jangan diubah dengan tangan |
| `kit/rpc` | gRPC antar service dengan mTLS dan daftar pemanggil per method |
| `kit/db` | Koneksi Postgres dan migrasi saat service mulai |
| `kit/events` | Outbox, inbox, percobaan ulang, dan dead letter topic untuk Kafka. Tabelnya ada di migrasi service, dan ujinya di payment-platform |
| `kit/support` | Metode yang bisa di-refund di tiap provider |
| `kit/telemetry` | Trace ke Jaeger dan log JSON yang memuat ID trace |
| `kit/devcert`, `cmd/dev-certs` | Sertifikat untuk pengembangan dan tes. Jangan dipakai di produksi |
| `kit/config` | Pembaca konfigurasi. Menolak Xendit key yang bukan test mode |

```bash
make test
make lint
make vuln
make proto   # setelah mengubah proto/
```
