# برنامه‌ریز زندگی (Go + SQLite)

مدیریت وظایف، تقویم جلالی، عادت‌ها، یادآوری‌ها، گزارش‌ها، امور مالی و دستیار برنامه‌ریز. کل پروژه با **Go** نوشته شده و فقط یک فایل اجرایی تولید می‌کند (قالب‌ها، استایل، فونت و مهاجرت‌های دیتابیس داخل فایل اجرایی هستند).

## اجرا
1. Go نسخه‌ی ۱.۲۲ یا بالاتر را نصب کن (https://go.dev/dl/).
2. در ویندوز `setup.bat` را اجرا کن (یا دستی: `go mod tidy` و `go run ./cmd/lifeplanner`).
3. مرورگر: `http://127.0.0.1:5000`

اگر دانلود ماژول‌ها کند یا بسته بود، قبل از اجرا پروکسی در دسترس را تنظیم کن: `set GOPROXY=https://goproxy.io,direct`

درایور SQLite پیش‌فرض `modernc.org/sqlite` است (Go خالص؛ بدون نیاز به کامپایلر C).

## متغیرهای محیطی
`HOST`، `PORT` (پیش‌فرض 127.0.0.1:5000)، `PLANNER_DATA_DIR` (پوشه‌ی دیتابیس/آواتار/کلید؛ پیش‌فرض `instance`)، `PLANNER_DB`، `SECRET_KEY`، و برای دستیار هوش مصنوعی (اختیاری) `AI_API_KEY`، `AI_API_URL`، `AI_MODEL`.

## ساخت APK
APK با GitHub Actions ساخته می‌شود (در رایانه‌ی خودت نیازی به Android Studio نیست):
1. پروژه را در یک مخزن گیت‌هاب بریز: `git remote add origin <آدرس>` و `git push -u origin main`
2. تب **Actions** ▸ «Build APK» (با هر push خودکار اجرا می‌شود؛ یا Run workflow).
3. فایل را از **Releases ▸ latest ▸ life-planner.apk** یا از Artifacts دانلود کن و روی گوشی نصب کن (اجازه‌ی نصب از منبع ناشناس لازم است).

ساخت دستی (نیاز به Android SDK/NDK و gomobile):
```
go mod tidy && go get golang.org/x/mobile@latest
go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init
gomobile bind -target android -androidapi 26 -o android/app/libs/lifeplanner.aar ./mobile
gradle -p android assembleDebug
```
در اندروید سرور Go داخل خود برنامه روی `127.0.0.1` اجرا و در WebView نمایش داده می‌شود. اعلان‌ها با Notification اندروید نمایش داده می‌شوند و فقط وقتی برنامه باز/زنده است کار می‌کنند.

## تست
- `go test ./planner/` (واحد) 
- سرور را اجرا کن و `python tests/http_suite.py http://127.0.0.1:5000` را بزن (۱۴۹ بررسی؛ نیاز به `pip install requests`).
- روی ماشینی که gcc و libsqlite3 دارد: `go test -tags cgosqlite ./planner/`

## ساختار
`cmd/lifeplanner` (اجرای وب) · `mobile` (ورودی اندروید) · `planner` (lib، db، core، domain، routes، قالب‌ها، static، migrations) · `android` (پروژه‌ی WebView) · `.github/workflows/build-apk.yml`

## محدودیت‌ها
یادآوری‌ها در اندروید فقط تا زمانی که پردازش برنامه زنده است ارسال می‌شوند؛ ابزار انتخاب رنگ از صفحه (EyeDropper) در WebView نیست؛ APK با کلید debug امضا می‌شود (برای انتشار در استور باید امضای release بسازی).
