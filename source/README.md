# Telegram Dice Bot

Bot grup untuk melempar dadu animasi Telegram dengan saldo koin yang disimpan per akun Telegram di MongoDB. Telegram menentukan nilai lemparan dan mengirim animasi langsung ke chat, jadi semua anggota grup melihat hasil yang sama.

## Menjalankan

1. Buat bot melalui [@BotFather](https://t.me/BotFather) dan salin tokennya.
2. Salin `.env.example` menjadi `.env`, lalu isi `TELEGRAM_BOT_TOKEN`, `MONGODB_SRV`, dan `MONGODB_NAME`.
3. Jalankan `go run .` dari direktori proyek.
4. Tambahkan bot ke grup Telegram. Gunakan `/dice` untuk lemparan biasa atau `/dice 🎯` untuk memilih animasi.

Setiap anggota mendaftarkan akun sendiri dengan `/register`. Akun baru mendapat 1.000 koin. Perintah `/balance` menampilkan saldo dan statistik; `/daily` memberi 500 koin setiap 24 jam. Taruhan `/dice` default-nya 100 koin; gunakan `/dice 250 🎯` untuk taruhan 250 koin dan animasi darts. `/all 🎯` atau `/dice all 🎯` mempertaruhkan seluruh saldo. Peluang menang ditingkatkan: 🎲🎯🎳 menang pada 5–6, 🏀⚽ pada 4–5, sedangkan 🎰 tetap jackpot pada 64. Hadiah total tetap 2x taruhan. Pesan bot menyebut pemain yang menjalankan perintah. Perintah `/roll` adalah alias `/dice`; `/help` menampilkan bantuan.

Pinjaman tersedia lewat `/pinjam <jumlah>` hingga 500 koin, dengan tenggat 24 jam. Cek sisa pinjaman lewat `/hutang`, lalu cicil memakai `/bayar <jumlah>` atau lunasi dengan `/bayar all`. Saat pinjaman jatuh tempo, bot mencoba mengirim peringatan ke chat pribadi; jika gagal, bot menyebut peminjam di grup tempat ia meminjam. Setelah peringatan, peminjam tidak dapat mengambil pinjaman baru selama 48 jam. Tidak ada denda keterlambatan.

Untuk peternakan, `/pet ayam` membeli ayam seharga 300 koin dan `/pet sapi` membeli sapi seharga 800 koin. `/pet` menampilkan hewan dan stok. Tiap ayam menghasilkan satu telur setiap 12 jam; tiap sapi menghasilkan satu susu setiap 12 jam. Ambil hasil dengan `/panen`, lalu jual memakai `/jual telur <jumlah|all>` (25 koin) atau `/jual susu <jumlah|all>` (35 koin). Jual ternak hidup dengan `/jual ternak ayam|sapi [jumlah]`: ayam laku 150 koin dan sapi 400 koin. `/jual daging ayam|sapi [jumlah]` langsung memotong ternak dan menjual hasil daging: ayam memberi 180 koin, sapi 600 koin. Kedua cara menjual ternak memberi nilai di bawah harga beli dan hewan yang dijual akan dihapus dari peternakan.

Bot menerima perintah meskipun privacy mode grup aktif. Untuk menyebut bot secara eksplisit, gunakan bentuk `/dice@NamaBot`.

Emoji yang didukung: `🎲`, `🎯`, `🏀`, `⚽`, `🎳`, dan `🎰`. Nilai dan animasi mengikuti Telegram Bot API. Jalankan `go test ./...` untuk unit test.

Jangan commit `.env` atau membagikan token bot. Proses ini menggunakan long polling; pastikan tidak ada proses bot lain yang menjalankan polling dengan token yang sama.
