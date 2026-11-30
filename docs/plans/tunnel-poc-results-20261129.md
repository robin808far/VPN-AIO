# نتایج POC تونل — 2026-11-29

آخرین به‌روزرسانی: 2026-11-30 (نتیجهٔ diagnostic v3، qualification conntrack، contract محصول و lifecycle disposable). r2 نخست ۵۶ PASS/۰ FAIL/۳ SKIP داشت؛ اجرای پیگیری با conntrack ۵۷ PASS/۰ FAIL/یک SKIP صریح AES-GCM داشت و sold-port accounting/counter reload را پاس کرد؛ benchmark پرتلفات با loss اجرا و نتایج throughput ثبت شد. Diagnostic v3 روی کپی disposable C-TUNNEL، با assertion اصلی، ۱۰ case را اجرا کرد: ۸ PASS و ۲ FAIL؛ failureهای udpmux هنوز علت ریشه‌ای/fix اثبات‌شده ندارند. `v7.1.2` release شده؛ validation attempt 2 موفق است اما commit قدیمی را اجرا کرده و Containerfile محلی را validate نمی‌کند. lifecycle entrypoint با capability لازم در container بدون network ۲۹/۲۹ PASS شد. contract ذخیره‌سازی Tunnel اضافه شده، ولی engine/UI/runtime/install/provisioning پیاده‌سازی نشده‌اند. طرح گیت‌های بعدی و آزمون Linux/Linux و MikroTik/Linux در [roadmap](tunnel-module-roadmap-20261129.md) ثبت شده است.

این گزارش برای توسعه و انتخاب فنی است. نام مخزنها در این سند، نام نمایشی پنل نیستند. مطابق درخواست کاربر، پنل نام خود تونل/پروتکل یا نام دلخواه مدیر را نشان می‌دهد.

## محیط و بازتولید

- سورس NeoTunnel: commit `51c8257f0603c35bae25a746e9a783852b90b981`؛ سورس C-TUNNEL: commit `5702a87a2650d9a3a870be178e6e277d32e48e37`.
- build: `go1.27.4 windows/amd64` با `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`. این build مربوط به موتورهای مستقل تونل است؛ روش مناسبی برای باینری پنل دارای SQLite نیست.
- runtime: `ubuntu-test`، Ubuntu 24.04.5، kernel `6.8.0-149-generic`، amd64، چهار CPU؛ `unshare -m -n`، mount propagation خصوصی و `/etc` کپی‌شده. loopback در اجرای معتبر C-TUNNEL بالا است.
- `sweden` در این POC میزبان آزمون نیست؛ آخرین مشاهدهٔ read-only آن سرویس production فعال بود. آزمون بین دو سرور مستقل یا روی مسیر واقعی ایران/خارج انجام نشده است.
- آزمون‌های namespace هر دو سر را روی یک ماشین اجرا می‌کنند. ارقام سرعت loopback/veth، ظرفیت اینترنت یا مقایسهٔ کنترل‌شدهٔ کارایی دو engine نیستند.
- dependency جدید نصب نشده است؛ دسترسی Docker Hub برای image مربوط به Go با 403 شکست خورد و از Go موجود استفاده شد.

مسیر موقت محلی اولیه: `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-poc-20261129\`. ورودی‌های قابل بازتولید، logها، شش فایل زمان و audit در `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-poc-preserved-20261129\` حفظ شده‌اند. هر دو مسیر تاریخی سرور `/tmp/vpn-aio-tunnel-poc-20261129/` و `/tmp/vpn-aio-tunnel-e2e-20261129/` حذف و نبودشان تأیید شده است؛ این مسیرهای remote دیگر برای اجرا موجود نیستند.

## C-TUNNEL: آزمون‌های Linux

۲۳ باینری آزمون از snapshot بالا ساخته شدند. manifest نگاشت فایل‌ها به package در `ctunnel-linux-tests/packages.txt` است.

### اجرای نخست: fixture نامعتبر

runner اولیه در network namespace، `lo` را بالا نبرده بود. فقط ۱۱ پکیج اجرا شدند و تست‌های شبکه با `network is unreachable` شکست خوردند. این نتیجه برای ارزیابی engine معتبر نیست.

### اجرای مجدد با loopback بالا

تمام ۲۳ پکیج اجرا شدند: ۲۱ PASS و دو FAIL. موارد مهمی که پاس شدند:

- `cmd/ctunnel-engine`، شامل batch/GSO/GRO و مسیرهای reverse؛
- `pkg/l4`، شامل انتقال واقعی TCP/UDP روی transportهای پشتیبانی‌شده، direct و reverse و counters؛
- `agent`, `catalog`, `cli`, `crypto`, `dpi`, `eoip`, `health`, `localproxy`, `netscore`, `notify`, `pathctl`, `pck`, `schedule`, `socks`, `speedtest`, `sponsor`, `tcpmss`, `tgrelay`, `tunnel`.

پاس‌شدن package به‌معنی آزمون end-to-end همهٔ قابلیت‌های محصول یا interop واقعی MikroTik نیست؛ برای مثال بخشی از آزمون‌های مدیریت تونل از runnerهای ساختگی استفاده می‌کنند.

### شکست webpanel: مسیر فایل fixture

تنها شکست `pkg/webpanel` در `TestRouteListMatchesHandler` بود: تست فایل نسبی `panel.go` را از cwd می‌خواند. همان فایل از snapshot pinشده در cwd آزمون قرار گرفت؛ اجرای کامل همان test binary دو بار PASS شد. هیچ تستی حذف یا assertionی تضعیف نشد.

بنابراین شواهد تجمیعی، اجرای موفق ۲۲ package را دارند؛ suite یکپارچهٔ ۲۳/۲۳ هنوز سبز نیست.

### شکست باقی‌مانده: سنجش دانلود UDP mux

در `pkg/conntest` فقط `TestLayer4RowsCarryRealTunnels` شکست خورد. ردیف `udpmux` در اجرای کامل ۱۵/۱۵ probe را دریافت کرد، upload حدود `100.9 Mbit/s` و download صفر گزارش کرد.

آزمون بدون تغییر سورس سه بار تکرار شد:

| تکرار | نتیجه | Download | Upload | Probe |
|---|---|---:|---:|---:|
| ۱ | FAIL | 0 | 133.2 Mbit/s | 15/15 |
| ۲ | PASS | حدود 1 Mbit/s، گرد‌شده در log | حدود 150 Mbit/s | assertion موفق |
| ۳ | FAIL | 0 | 140.6 Mbit/s | 15/15 |

این شکست تکرارپذیر در آزمون اندازه‌گیری reverse-L4 است. علت ریشه‌ای و سهم deadline، multi-stream، transport یا گزارش‌دهی هنوز مشخص نیست. `TestTransportsCarryTCPAndUDP/udpmux` و `TestDirectModeL4CarriesTCPAndUDP/direct-udpmux` در پکیج مستقل `l4` پاس شدند؛ پس ادعای «UDP mux هیچ ترافیکی عبور نمی‌دهد» از این نتایج پشتیبانی نمی‌شود.

مسیرهای تاریخی شواهد سرور (پیش از حذف موقت‌ها؛ اکنون کپی محلی موجود است):

بررسی source-only pinned در 2026-11-30 نشان داد `conntest/layer4.go` خطاهای `errD/errU` را به نتیجه منتقل نمی‌کند و V2 نرخ را 0.1 Mbit/s گرد می‌کند؛ `speedtest.go` برای U روی loopback از ACKهای برنامه استفاده می‌کند و خطای worker پس از readiness ممکن است propagate نشود. این‌ها gap تشخیصی‌اند، نه علت اثبات‌شده. Diagnostic بعدی اجرا و جزییاتش در بخش بعد ثبت شده است؛ یادداشت source-only: `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-integrated-prep-20261130\ctunnel-measurement-triage.md`.

### Diagnostic اندازه‌گیری خام C-TUNNEL — 2026-11-30

- روی کپی disposable از clean pinned checkout با HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37` انجام شد؛ source اصلی و dependencies دست‌نخورده‌اند. پوشهٔ محلی: `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-20261130\`.
- instrumentation فقط با `CTUNNEL_L4_DIAGNOSTIC=1`، raw `errD/errU`, context، echo count، آماده‌شدن stream handshakeها، cumulative bytes/application ACK، window و نرخ قبل از packing را log می‌کند. assertion upstream حفظ شد. `CTUNNEL_L4_ONLY`, `CTUNNEL_L4_STREAMS`, `CTUNNEL_L4_WARMUP` و `CTUNNEL_L4_WINDOW` فقط برای workloadهای جداگانهٔ diagnostic هستند.
- `gofmt`, `go test ./pkg/speedtest ./pkg/conntest` روی کپی Windows با exit 0 (conntest 134.711s) و cross-compile Linux/amd64 test binary موفق شدند.
- اجرای اصلی `TestLayer4RowsCarryRealTunnels`, تمام sequence و assertion اصلی: exit 0؛ هفت transport PASS، echo 15/15. udpmux چهار handshake موفق، `errD=nil`, `errU=nil`, context سالم، raw responder D=`151.482`, U=`6.672 Mbit/s`؛ مقدار نمایشی با packing به Down≈7 و Up≈152 نگاشت شد.
- udpmux تنها، ۴ streams، warmup 350ms/window 1.1s: ۱ PASS (raw U=6.191) و ۲ FAIL (raw U=0)؛ در هر سه ready=4/4، echo 15/15 و errorها nil بودند. raw D حدود 157–162 Mbit/s.
- udpmux تنها، ۱ stream و همان window: ۳/۳ PASS، raw U=`16.644`, `10.484`, `3.571 Mbit/s`. با ۴ stream، warmup 800ms/window 3s: ۳/۳ PASS، raw U=`2.271`, `24.628`, `8.738 Mbit/s`. این نشان می‌دهد اندازه‌گیری به concurrency/timing حساس است، اما workloadهای diagnostic جای PASS اجرای اصلی را نمی‌گیرند و علت نهایی/fix ثابت نشده است.
- **بازبینی read-only بعدیِ source و logهای محلی:** در دو failure چهار-stream/۱٫۱s، responder-D حدود 21.6–21.8 MB دریافت کرد، اما در raw responder-U counter ACK از صفر به صفر ماند؛ receiver همین responder-U را به public `DownMbps` نگاشت می‌کند. هر چهار stream handshake-ready بودند، echo پیشین ۱۵/۱۵ بود و `errU`/`ctx_err` nil ثبت شدند. این فقط ثابت می‌کند counter برنامه‌ای ACK در پنجره تغییر نکرد؛ به‌تنهایی ثابت نمی‌کند که sender هیچ بایتی ننوشته یا هیچ ترافیکی روی tunnel نرفته است.
- سورس کپی diagnostic نشان می‌دهد خطای `Write` در goroutine فرستنده و خطای خواندن ACK بعد از readiness به نتیجهٔ `runDirectionN` منتقل نمی‌شوند؛ در responder هم خطای نوشتن ACK باعث خروج goroutine ACK می‌شود، بدون آنکه شمارش byte کلاینت آن را ببیند. بنابراین `errU=nil` سلامت streamها را تضمین نمی‌کند. در همین تکرارها sample تقریباً ۱٫۱s بود و `ctx_err=nil`؛ اتمام deadline برای این دو failure شاهد ندارد، اما علت دقیق هنوز مشخص نیست.
- **گام تشخیصی v2 (ثبت تاریخی):** instrumentation قبلی per-stream شامل bytes موفق/خطای write، bytes خوانده‌شده در receiver، ACKهای تولید/ارسال/خوانده‌شده، خطای هر مرحله و timestamp مرزی کامل نبود. این gap با diagnostic v3 در بخش بعد پوشش داده شد؛ assertion اصلی، transport و workload اصلی حفظ شدند و نتیجهٔ v3 جایگزین ادعای رفع failure نیست.
- Logها: `original-sequence.log`, `udpmux-stream-comparison.log`, `udpmux-long-window.log` در کپی disposable. هیچ تغییر upstream/product یا انتخاب engine انجام نشد.

### Diagnostic اندازه‌گیری خام v3 — 2026-11-30، تکمیل‌شده

- کپی مستقل v3 در `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-v3-20261130\` ساخته شد؛ فقط checkout pinned C-TUNNEL با HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37` و instrumentation خارج از مخزن محصول بود. assertion اصلی و workload حفظ شدند؛ dependency یا source محصول تغییر نکرد.
- گیت محلی پاس شد: `bash -n run-ack-window-v3.sh` با Git Bash، `go test -count=1 ./pkg/speedtest ./pkg/conntest` و cross-compile تست Linux/amd64. باینری diagnostic hash=`7893e24d3659e5ecec9f73b8cca63d0f08689fc86b83a85e459f44beb85523ea`.
- preflight فقط‌خواندنی `ubuntu-test` در `2026-11-30T18:43:26Z` پاس شد: root جدید absent، process/netns آزمایشی absent، `VPN-AIO.service`/`neotunnel.service`/`ctunnel-agent.service` not-found/inactive و CPU فاقد AES بود. خروجی محلی: `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-v3-20261130-preflight-latest.txt`.
- runner در `2026-11-30T18:49:38Z` داخل root دقیق `/tmp/vpn-aio-ctunnel-udpmux-diag-v3-20261130` و namespace خصوصی اجرا شد. ۱۰ case ثبت شد: sequence اصلی exit=1؛ چهار-stream کوتاه caseهای ۱ و ۲ PASS و case ۳ FAIL؛ تک-stream کوتاه ۳/۳ PASS؛ چهار-stream بلند ۳/۳ PASS. summary hash=`55810d2000b97d6bc67927b1bbf399cd6f2b877b081c7acc9080ac29761aec48`.
- در دو failure، همهٔ ۴ stream ready و assertion probe برابر ۱۵/۱۵ بود. در failure sequence اصلی، receiverهای server حدود `0.36–1.02 MB` خواندند و ACK تولید/نوشتند، اما client هیچ ACK داخل پنجره نخواند؛ در پایان `EOF`/`broken pipe` ثبت شد. در failure چهار-stream کوتاه نیز server read/ACK محدود و client ACK داخل پنجره صفر بود. در runهای PASS، server read و client ACKهای مثبت و متناسب با پنجره ثبت شدند. این شواهد تفاوت receiver/ACK timing یا worker behavior را نشان می‌دهد، اما علت ریشه‌ای transport یا fix را تعیین نمی‌کند.
- audit read-only پس از اجرا در `2026-11-30T18:55:07Z` PASS شد: process/netns/link/route/rule/nft/service نامرتبط باقی نماند. پس از حفظ logها، فقط فایل‌های شناخته‌شدهٔ همان root حذف شدند و `EXACT_V3_CLEANUP_CONFIRMED` ثبت شد. evidence محلی در `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-v3-20261130-evidence\` نگه‌داری شده است.
- یک خطای wrapper در verify اولیهٔ staging به‌علت quoting PowerShell/`awk` رخ داد؛ artifactها دوباره با hash تأیید شدند و اجرای نهایی معتبر بود. این خطا نتیجهٔ موتور نیست. یک خطای شمارش تکراری ACK در instrumentation پیش از اجرا اصلاح و گیت محلی دوباره PASS شد.
- نتیجهٔ v3 برای انتخاب engine کافی نیست. گام بعدی، بدون ادعای رفع failure، بازبینی این evidence و سپس qualification مستقل Linux/Linux است؛ شاخهٔ MikroTik همچنان به model/RouterOS/topology/VLAN نیاز دارد.

- `ctunnel-linux-tests/results/`: همهٔ ۲۳ log و summary اجرای کامل؛
- `ctunnel-linux-tests/focused/results-repeat2/`: سه تکرار conntest و اجرای کامل webpanel از cwd صحیح؛
- کپی محلی هر دو مجموعه در `evidence-lo-up/` نگه‌داری شد: ۲۷ فایل، مجموعاً ۵۳٬۱۵۳ بایت.

## NeoTunnel: وضعیت آزمون end-to-end

اجراهای قبلی این موارد را روی namespaceهای Linux پاس کردند: L3 با GRE/IPIP/6to4، L2 با GRETAP/VXLAN/GENEVE/L2TPv3/EoIP، TCP و connection transports، forward شفاف با IP واقعی کلاینت، PROXY protocol، relay، SOCKS/HTTP egress، IPsec، WireGuard، obfuscation اختصاصی، pair/catch-up، panel/API، آمار و smart queue.

محدودیت شواهد قبلی:

- پیش از r2 مدرکی از exit موفق کل e2e ثبت نشده بود؛ عبارت «اجرای ۱ کامل» فقط به مراحل مشاهده‌شده اشاره داشت. r2 بعداً به انتها رسید، ولی شاخه‌های SKIP آن تأییدنشده‌اند و نتیجه‌اش به اجرای ۱ نسبت داده نمی‌شود.
- دو شکست TCP ناشی از نام باینری بودند: harness از `pkill -HUP -f "neotunnel daemon"` استفاده می‌کند، درحالی‌که نام واقعی فایل `neotunnel-linux-amd64` بود. symlink کافی نبود چون harness `realpath` اجرا می‌کند؛ کپی واقعی با نام `neotunnel` مراحل TCP را پاس کرد.
- آخرین اجرای قبلی در شمارش اتصال sold-port متوقف شد؛ میزبان نه `/proc/net/nf_conntrack` دارد و نه ابزار `conntrack`. ادعای نبودِ واقعی اتصال از آن assertion ممکن نیست.
- codecهای EoIP پاس شدند و EoIP بین namespaceها ترافیک حمل کرد، ولی `TestLoopbackFrames` روی 127.0.0.1 و ::1 شکست خورد؛ این اختلاف هنوز حل نشده است.

harness اصلاح‌شده measurement سقف سرعت را مستقل اجرا می‌کند و فقط بخش وابسته به conntrack را skip می‌کند. skip معادل PASS آن بخش نیست. یک preflight تاریخی به‌خاطر باقی‌ماندن پوشه‌های sandbox متوقف شد و اصلاً تستی اجرا نکرد؛ سپس runner معمول با mount خصوصی مجدد اجرا شد.

نتیجهٔ اجرای قدیمی با timeout ۶۰۰s: rate cap و MTR، failover پورت 8083 در حدود ۱۷s، بازگشت به primary در حدود ۶۲s، عبور از backup مرده برای 8084 و ترتیب پورت‌ها پاس شدند. shell با exit 143/SIGTERM پایان یافت؛ موفقیت کامل suite ثبت نشد.

### ادامه پس از پاک‌سازی — 2026-11-30 محلی

همان باینری و snapshot بدون تغییر engine در محیط تازه و timeout داخلی ۲۴۰۰s اجرا شدند. اجرای نخست دوباره تا port-order پاس شد (backup حدود ۲۰s، بازگشت ۵۹s، backup دوم ۱۲s) و با `a1 did not take the next step of automatic encryption` / exit 1 متوقف شد. log حرکت واقعی از plain به `chacha20-poly1305` را نشان داد؛ assertion فقط عبارت AES-128 را می‌پذیرفت. CPU میزبان AES-NI ندارد و `internal/manage/autocrypt.go:CryptoRungs` در همین حالت ChaCha20 را جلو می‌اندازد.

در کپی مستقل harness، cipher مشاهده‌شده از log خوانده و سپس وضعیت پنل، ping و رخداد cipher بررسی شد. اجرای دوم این مرحله را با ChaCha20 در ~۴۰s پاس کرد؛ در assertion ثابت دوم (`saving auto should keep the current step`) که هنوز AES-128 می‌خواست متوقف شد. این توقف‌ها نقص فرض سخت‌افزاری آزمون‌اند، نه شاهد شکست انتقال یا مجوز PASS کل suite. دو assertion اصلاح شدند؛ باینری ثابت ماند. SHA256 کپی نهایی harness: `635A67DDCC87FAC3D67B832029256AF8518F6F8C2C861436E6873F6C0F8BC0CD`. نتیجهٔ اجرای بعدی اکنون دریافت شده و در زیر آمده است.

logهای این دو تلاش در پوشهٔ preserved با نام‌های `e2e-rerun.log` و `e2e-adaptive-crypto-attempt-1.log` حفظ شدند. branchهای اختیاری `NT_BENCH=1` و migration مختص AES-NI در این اجراها پوشش داده نشده‌اند؛ شاخهٔ conntrack همچنان SKIP است.

نتیجهٔ اجرای سوم (shell `sh_2290430b4001gxcIhc1IIMarzp`): از `2026-11-29T20:34:33+00:00` تا `20:47:13 UTC`، مدت ۷۶۰s، exit 1. backup در ۱۹s، بازگشت primary در ۶۱s، backup دوم در ۱۳s و port-order پاس شدند. a1 پس از ۴۸s به ChaCha20 رفت و عبور ترافیک/API/event پاس شد. در a5، daemon از ChaCha20 به AES-128 رفت و assertion `a5 did not get its NeoObfs layer` شکست خورد. روی این CPU ترتیب plain→ChaCha20→AES-128→AES-256→obfs و فاصلهٔ پیش‌فرض پله‌ها ۵ دقیقه است؛ انتظار obfs در ۱۵۰s از ChaCha20 پیش‌شرط معتبر ندارد. log شامل ۴۳ پیام PASS است که یکی PASS سقف سرعت با SKIP صریح accounting را ترکیب می‌کند؛ این تعداد تست مستقل یا PASS کل suite نیست.

log کامل محلی `e2e-adaptive-crypto-final.log` در پوشهٔ preserved: ۲۱٬۷۱۹ بایت، SHA256 تأییدشده در دو سمت `FDC03906C70C39F01A7686F4DF8DE06C1B88A18004B7E28B274B3F79A5DA0936`.

### نتیجهٔ ادامهٔ متمرکز CPU-aware

پس از تأیید cleanup اجرای سوم، fixture مستقل `e2e-focused-tail.sh` با hash `ECB37EFCEFA0FAB579DDD06CD0F132EFE31BBDB0AA635D9BF8E64E84B3558052` در `20:48:04 UTC` شروع شد. setup/pairing اصلی و assertionهای auto-encryption، pools، PMTUD، safe apply، guard، multi-master و teardown حفظ شده‌اند؛ cipher اول از CPU و مستقل از log انتظار می‌رود و cipher آخر روی این میزبان AES-256 است. benchmark/forwarding/failoverهای قبلاً بررسی‌شده در این fixture تکرار نمی‌شوند؛ PASS احتمالی آن مستقل از suite کامل است.

مهلت اشتباه ۶۰s ابزار محلی اتصال مشاهدهٔ اولیه را متوقف کرد، اما بررسی read-only در `20:49:31 UTC` تأیید کرد همان runner با timeout داخلی ۱۲۰۰s ادامه دارد. a1 در ۴۰s بازیابی شد و a5 از AES-256 شروع شد. آزمون تکراری شروع نشد؛ waiter مبتنی بر رخداد فرآیند با shell `sh_229123e69001WYb9Tx4GlqgIrK` به همان اجرای موجود متصل شد و نتیجه را پس از مشاهدهٔ `focused-end.txt` و `FOCUSED_EXIT_CODE` دریافت کرد. این رخداد پایان یافته و log آن `e2e-focused-tail.log` است.

notification پایان دریافت شد: `20:48:04` تا `20:53:09 UTC`، مدت ۳۰۵s، `FOCUSED_EXIT_CODE=1`. موارد موفق:

- plain→ChaCha20 و ترافیک در ۴۰s؛
- AES-256→لایهٔ obfs در ۴۶s، عبور ترافیک و API و حذف لایه با cipher دستی؛
- address pool، rangeهای دستی، default pool و رد ورودی نامعتبر؛
- PMTUD و ignore-df روی دو peer؛
- نگه‌داشتن safe change با تأیید دوطرفه، و rollback دوطرفه پس از قطع agent (hub در ۶۱s).

guard تا حذف table، دسترسی پنل/peer/forward مجاز و log خاموشی خودکار پیش رفت، اما assertion `guard: ping still closed after it turned off` شکست خورد. علت هنوز engine/fixture طبقه‌بندی نشده است؛ بخش‌های بعدی multi-master و teardown در این اجرا نرسیدند. log `e2e-focused-tail.log`: ۴٬۴۰۳ بایت، SHA256 محلی و remote `53AC1545F48BE15C2D9B5496E338DD2021392724F2A8FA7D289952B1B8A05064`.

### نتیجهٔ تشخیص guard و ادامهٔ مستقل lifecycle

پس از audit پاک، fixture جداگانه با setup اصلی برای ثبت ping قبل از guard، ruleset/routes/neighbors و policy ICMP پس از auto-off آماده و syntax-check شد. شکست ping از نتیجه حذف نمی‌شود؛ اگر تکرار شود FAIL/exit 1 حفظ می‌شود و فقط مراحل مستقل مدیریت چندسرور، حذف peer/تونل محلی، orphan cleanup و teardown ادامه می‌یابند. هدف تشخیص و تکمیل پوشش مراحل مستقل است، نه اعلام PASS کل suite.

اجرای `timeout 900s unshare -m -n` با `/etc` خصوصی، systemctl جعلی و همان باینری در shell `sh_229189e75001fCO3cieWiaW3Tr` از `2026-11-29T20:56:51+00:00` تا `21:00:33 UTC`، مدت ۲۲۲s، با `GUARD_LIFECYCLE_EXIT_CODE=0` پایان یافت. SHA256 harness `C81291AC375AAFA0B3E400ECDF0DFB90400C9BA5070E0D9A6E4C715BB45CFDE0` و runner `F295F159F96F4B66171C14A895A8BDFF1A27FDB2197C11F869F529E6166B4315` ثابت ماندند.

موارد موفق در همین اجرای مستقل:

- ping کلاینت به hub پیش از guard برابر ۲/۲، پس از auto-off برابر ۲/۲ و در بررسی دیرتر ۳/۳؛ table guard در ruleset ذخیره‌شده وجود نداشت؛ route/neighbors و `icmp_echo_ignore_all=0` عادی بودند؛
- دو master با نام تونل یکسان t1 و جابه‌جایی subnet تداخلی، بدون اختلال تونل master اول؛
- حذف local تونل یک master روی peer، عدم بازگشت با push و اطلاع master؛
- حذف peer آفلاین و فراموش‌کردن همان master پس از بازگشت peer، با حفظ تونل master دیگر؛
- تشخیص و حذف interface یتیم با doctor/daemon، همراه حفظ interface نامرتبط؛
- teardown مستقل interfaceها، state، IPsec SAها، policy ruleها و FOU.

log `e2e-guard-lifecycle.log`: ۸٬۷۹۱ بایت، SHA256 محلی/remote یکسان `2C927746389D7C4223C366586D536937DD8A7A5C9A68938294C570800393C0CC`. شکست guard اجرای focused در این اجرای مستقل **تکرار نشد**؛ علت آن همچنان نامشخص است و موفقیت این اجرا جایگزین شکست قبلی یا اثبات رفع engine نیست. هیچ assertion شکست‌خورده‌ای به PASS تبدیل نشد.

### تکرار دنبالهٔ focused با ثبت وضعیت — exit 0

دستور تازهٔ «ادامه بده» گیت باز guard را فعال کرد. preflight فقط خواندنی `2026-11-29T21:22:08+00:00` نبود process موتور، netns، config/unit و not-found/inactive بودن هر دو سرویس را نشان داد؛ tcpdump و ابزارهای لازم موجود بودند. ورودی‌ها پس از بررسی hash در مسیر تازهٔ mode-700 `/tmp/vpn-aio-guard-repro-20261130` قرار گرفتند؛ `sweden` بررسی یا تغییر نشد.

fixture از همان `e2e-focused-tail.sh` با hash اصلی `ECB37EFCEFA0FAB579DDD06CD0F132EFE31BBDB0AA635D9BF8E64E84B3558052` مشتق شد؛ همهٔ assertionها و exit شکست حفظ شده‌اند. snapshotهای route/rule/nft/XFRM با حذف کلیدها و packet trace محدود ICMP/ARP پیش از cleanup اضافه شدند؛ HUP به PIDهای همین دو daemon محدود و netns handleها در mount خصوصی قرار گرفتند. baseline و ثبت state می‌توانند زمان‌بندی را اندکی تغییر دهند؛ موفقیت این fixture، اثبات رفع شکست قبلی یا PASS suite کامل نیست. SHA256 fixture تازه `A35F3B75A9A4C533B0CCC381C146A01C8EB100874284E738074EECDD9B3A7428`، hash باینری ثابت و `bash -n`/hash دوطرفه پیش از launch موفق بودند.

فرمان `timeout 1200s unshare -m -n` با `/etc` خصوصی و `systemctl` جعلی، در shell پس‌زمینه `sh_22932c358001MbT4W7lMhNv98M` با سقف ابزار ۱۳۵۰s اجرا شد. notification، زمان‌های `start.txt`/`end.txt` و marker `FOCUSED_REPRO_EXIT_CODE=0` همگی پایان موفق همین fixture از `2026-11-29T21:25:25+00:00` تا `21:32:50 UTC` (۴۴۵s) را تأیید کردند. log ۱۹ پیام PASS و صفر FAIL دارد؛ این عدد تعداد تست مستقل نیست. setup/pairing، plain→ChaCha20 در ۴۰s، AES-256→obfs در ۴۷s، حذف لایه با cipher دستی، poolها، PMTUD، تأیید safe change و rollback دوطرفه (hub در ۶۲s)، guard، multi-master/removal/offline catch-up، orphan cleanup و down/FOU در همین دنباله پاس شدند. benchmark/forwarding/failoverهای بخش‌های قبلی در این fixture تکرار نشده‌اند.

baseline کلاینت→hub برابر ۲/۲ بود. tcpdump در دو سمت، هنگام guard بسته دو echo-request بدون reply و پس از auto-off در `21:30:33–21:30:34 UTC` دو request با دو reply متناظر ثبت کرد؛ snapshot پس از PASS فاقد جدول guard و دارای `guard.on=false` بود. بنابراین شکست focused قدیمی حتی در این تکرار instrumented همان دنباله نیز تکرار نشد، ولی علتش همچنان نامعلوم است؛ ثبت تشخیصی/baseline و جداسازی handleهای netns می‌توانند timing را تغییر دهند.

شواهد محلی در `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-guard-repro-20261130\`: آرشیو `evidence.tar.gz` با SHA256 دوطرفه `AC93C11CB50D5F20D7533127D8F3A30CB9E703C231A9FD9FD4AA54D12F28E5E4` و ۱۶ فایل manifest تطبیق‌داده‌شده در `verified-evidence/`. log `focused-repro.log` دارای SHA256 `542CA02B6D358E86ECD7CF55173B264167A320881A21482D38B376750652C020` است. `analysis-summary.json`، `host-network-comparison.json` و `cleanup-final.log` نیز حفظ شدند. بررسی حذف setup key و کلیدهای XFRM پاس شد؛ هیچ `/etc` یا identity/state/config خامی منتقل نشد.

### suite یکپارچهٔ CPU-correct — r2 نخست، exit 0 با سه SKIP

fixture کامل از adaptive قبلی با hash ورودی ثابت مشتق شد؛ انتظار first/last cipher مستقل از log و مطابق CPU است، a5 از آخرین پلهٔ IPsec شروع می‌شود و PASS سقف سرعت از SKIP حسابداری conntrack جداست. بلوک guard byte-identical است؛ هیچ baseline ping یا live capture اضافه نشده و snapshot پاک‌سازی‌شده فقط هنگام شکست پیش از cleanup گرفته می‌شود. SHA256 fixture `48AAC5C3860C110B3EA4B172BA15C4C1D94F6CCB6740016ED8CE588130FE9EAD` و همان باینری قبلی استفاده شده‌اند. syntax، شش ورودی CPU، حفظ exitها و حذف نمونهٔ کلیدها از خروجی محلی پاس شدند.

تلاش اولیه `21:55:32–21:55:36 UTC` در 2026-11-29 با exit126 پیش از assertion موتور متوقف شد: chmod باینری منتقل‌شده از Windows انجام نشده بود. شواهد ۱۰فایلی با SHA256 آرشیو `3E942E8865C9DE695F6AF8E7CB5AD8A9F7FAF5C4D80BEF022D90AAAA90A406C3` تطبیق و cleanup دقیق root در `21:56:52 UTC` تأیید شد؛ این شکست staging است، نه engine.

پس از chmod/test-x، preflight و تطبیق هشت ورودی، r2 در `/tmp/vpn-aio-tunnel-integrated-20261130-r2` با `/etc` و netns handles خصوصی، systemctl جعلی، timeout داخلی 2400s و grace 60s در shell `sh_22951688f001yRCJBQmAOR1hjc` شروع شد. notification، `launch-summary.log` و markerهای آرشیوشده، شروع `2026-11-29T21:58:53+00:00`، پایان `2026-11-29T22:14:58+00:00` و مدت ۹۶۵s را تأیید کردند. چهار marker `INTEGRATED_EXIT_CODE`، `OUTPUT_FILTER_EXIT_CODE`، `HOST_AUDIT_EXIT_CODE` و `HARNESS_EXIT_CODE` صفرند و marker نهایی suite حاضر است. مشاهدهٔ قبلی `22:04:38 UTC` صرفاً میانی بود؛ انتظار نتیجه یا اجرای دوبارهٔ همان shell باقی نیست.

log نهایی ۵۶ پیام PASS، صفر FAIL و سه SKIP دارد. مسیرهای L2/L3 و direct/reverse، forwarding/PROXY/relay/SOCKS، panel/graphs، failover، auto-encryption، pool، PMTUD، safe apply/rollback، guard، multi-master و teardown در یک اجرا پاس شدند. در ۹۵٪ loss انتقال به backup در ۲۱s و بازگشت primary در ۶۰s، backup دوم در ۱۲s، plain→ChaCha20 در ۴۹s، لایهٔ obfs در ۴۵s و rollback hub در ۶۱s ثبت شدند. rate-cap مستقل با تنظیم 4 Mbit/s مقدار `609643 B/s` را در محدودهٔ assertion fixture پاس کرد؛ این اندازه‌گیری تضمین دقت مطلق shaping نیست.

سه شاخهٔ اجرا‌نشده که qualification آن‌ها باز است:

- مهاجرت NeoObfs به AES-GCM؛ CPU مشترک دستورهای AES ندارد.
- benchmark اختیاری throughput مسیر پرتلفات؛ `NT_BENCH!=1`. benchmark معمول رتبه‌بندی تونل‌ها اجرا شد.
- sold-port connection/address/quota/relay-accounting و counter-reload؛ conntrack در دسترس نیست. PASS آزمون مستقل rate-cap جایگزین این SKIP نیست.

آرتیفکت‌های محلی در `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-integrated-prep-20261130\attempt-2\`: `evidence.tar.gz` (۸٬۵۴۴ بایت)، `verified-evidence/`، `analysis-summary.json`، `host-network-comparison.json`، `launch-summary.log` و `archive-remote.sha256`. SHA256 آرشیو محلی/remote `8cedd461ba74279cf87667f0dd31e0b6720dd51186bf2d2cdfeea257ee540f07` و هر ۱۲ فایل manifest در نوبت قبل تطبیق داده شدند. بررسی مستقل read-only این ادامه نیز hashها، برابری هر ۱۳ فایل استخراج‌شده شامل manifest، مدت، هشت input hash و markerها/پیام‌ها را تأیید کرد؛ analyzer یا suite دوباره اجرا نشد. چون اجرا موفق بود snapshot شکست تولید نشد.

before/after میزبان فقط در IPv6 RA-route expires (65483→65503) فرق دارند؛ با حذف فقط این فیلد زمان‌دار، address/route/rule برابرند، nft tableها یکسان و module اضافه/حذف نشده است. خروجی ابزار قبلی حذف دقیق root را با `INTEGRATED_CLEANUP_CONFIRMED` در `2026-11-29T22:19:01+00:00` و سپس `BASE_GONE`/`NO_ENGINE_PROCS` و netns خالی تأیید کرد. `attempt-2/cleanup-final.log` محلی وجود ندارد؛ منبع این تأیید، خروجی ثبت‌شدهٔ ابزار است. در این ادامه SSH/audit/cleanup تکرار نشد؛ این گزاره‌ها وضعیت تاریخی پس از اجرا هستند، نه ممیزی لحظه‌ای سرور. `/etc`، identity و state/config خام منتقل نشدند.

guard تاریخی در r2 نیز تکرار نشد؛ این موفقیت علت شکست قبلی را حل نمی‌کند. r2 یک اجرای یکپارچهٔ موفق با SKIP است، نه qualification کامل همهٔ شاخه‌ها، پایداری طولانی‌مدت یا interop واقعی دو میزبان/MikroTik.

### پیگیری qualification با conntrack و benchmark — نتیجه‌دار

- روی `ubuntu-test` در fixture مستقل `/tmp/vpn-aio-tunnel-integrated-20261130-conntrack`; از `2026-11-29T23:18:26Z` تا `23:38:37Z`، مدت ۲۰m11s. `conntrack` فقط با `apt-get download` گرفته و از مسیر `/tmp/ctconntrack-20261130` اجرا شد؛ روی host نصب نشد. تنظیم `NT_BENCH=1` بود.
- `result.txt`, `end.txt`, `evidence/harness-result.txt` و `integrated.log` بررسی شدند: `INTEGRATED_EXIT_CODE=0`, `OUTPUT_FILTER_EXIT_CODE=0`, `HOST_AUDIT_EXIT_CODE=0`, `HARNESS_EXIT_CODE=0`; ۵۷ پیام PASS و صفر FAIL. یک SKIP صریح NeoObfs→AES-GCM ماند چون CPU دستور AES ندارد.
- برخلاف r2 نخست، این بار sold-port rate cap، اتصال/address/quota و relay accounting، و حفظ counters پس از reload PASS شدند. benchmark روی netem با delay 50ms/loss 0.5% اجرا شد و مقادیر throughput در log ثبت شدند؛ این اعداد ظرفیت اینترنت نیستند و benchmark نتیجهٔ pass/fail مستقل ندارد.
- archive remote `evidence.tar.gz`: 8,629 bytes, SHA256 `d4475f2cd881b9472c2b4596f46822a62e3816c57a55345666ee731ac4cd7cb1`. آرشیو به `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-conntrack-followup-20261130` منتقل شد؛ hash آرشیو و manifest/input hashes با فایل‌های استخراج‌شده تطبیق داده شدند.
- `before-audit.txt` و `after-audit.txt` هر دو `INTEGRATED_HOST_AUDIT_PASS` دارند. normalized diff برابر بودن ENGINE_PROCESSES/NAMESPACES/CONFIG_AND_UNIT/HOST_NETWORK را نشان داد؛ تنها تفاوت، بارگذاری `sch_netem` توسط آزمون بود. پس از حفظ و تأیید شواهد، root آزمون و `/tmp/ctconntrack-20261130` با guard حذف و نبودشان تأیید شد. این audit تاریخی است و وضعیت فعلی میزبان را بیان نمی‌کند.
- اجرای پیگیری فقط AES-GCM migration را به‌علت CPU qualify نکرد؛ این تست host-local namespace است و interop واقعی MikroTik، دو میزبان یا production را اثبات نمی‌کند. همچنین نتیجهٔ پیگیری، علت شکست تاریخی guard را تعیین نمی‌کند.

## آثار میزبان و cleanup تاریخی (پیش از r2)

در POC قبلی، installer داخلی NeoTunnel یک systemd unit واقعی ساخت. unit متوقف، disable و حذف شد؛ config میزبان به `recovered-host-state/neotunnel` منتقل شد. در مرحلهٔ ۱ مجاز، کل مسیر قدیمی و پوشهٔ بازیابی disposable حذف و نبود مسیر تأیید شد. کپی‌های `/etc` و فایل‌های identity به محلی منتقل نشدند. اجراهای تازه با `/etc` خصوصی و `systemctl` جعلی انجام شدند؛ پس از adaptive و focused، نبود process/netns/config/unit و باقی‌ماندن چهار nft table پیش‌فرض تأیید شد.

audit نهایی `2026-11-29T21:01:46+00:00` تأیید کرد: هیچ process موتور، netns، interface یا route آزمایشی روی host نیست؛ ip ruleها فقط 0/32766/32767، nft tableها فقط ip/ip6 nat/filter، config/unit غایب و neotunnel/VPN-AIO هر دو not-found/inactive بودند. `/etc/hosts` برابر ۲۲۱ بایت با mtime `2026-11-17T07:05:19.996520336Z` بود. پس از کنترل hash شواهد محلی/remote و بررسی نبود process، فقط مسیر دقیق `/tmp/vpn-aio-tunnel-e2e-20261129` حذف شد. نبود هر دو مسیر و تمیزی نهایی دوباره تأیید شد؛ log محلی `final-host-cleanup.log` شامل `BOTH_REMOTE_TEST_ROOTS_ABSENT` و `FINAL_CLEANUP_CONFIRMED` است. هیچ تستی فعال نیست و آزمون/cleanup پس از restart گزارش‌شدهٔ client تکرار نشد.

audit تازهٔ تکرار focused در `2026-11-29T21:33:13+00:00`، نبود process/netns/config/unit، چهار nft table پیش‌فرض، همان وضعیت سرویس‌ها و metadata ثابت `/etc/hosts` را تأیید کرد. addressها و ruleهای host قبل/بعد یکسان بودند؛ مقایسهٔ خام route فقط در `expires` مسیر IPv6 با `protocol=ra` فرق داشت (65308/65350/65327). تنها با حذف همین فیلد زمان‌دار، تمام address/route/rule سه snapshot قبل/بعد/audit برابر شدند؛ هیچ routeای برای «رفع» این تفاوت تغییر نکرد. پس از تأیید hash آرشیو محلی و نبود executable آزمون، فقط `/tmp/vpn-aio-guard-repro-20261130` حذف شد؛ `FOCUSED_REPRO_CLEANUP_CONFIRMED` در `21:35:04 UTC` نبود مسیر، process/netns/config و شبکهٔ عادی را تأیید کرد. هیچ آزمونی فعال نیست.

## مقایسهٔ موقت و gate بعدی

| موضوع | NeoTunnel | C-TUNNEL |
|---|---|---|
| Linux L2/L3 عملی در namespace | r2 و پیگیری conntrack پایان یافتند؛ پیگیری فقط یک SKIP صریح AES داشت | آزمون‌های codec و package موفق؛ qualification کامل مدیریت kernel جدا لازم است |
| L4 TCP/UDP | مراحل forwarding موفق | آزمون‌های انتقال TCP/UDP مستقیم و معکوس موفق |
| سنجش و مانیتورینگ | API/graphs و sold-port accounting/counter reload پیگیری پاس شدند؛ semantics کامل محصول باز است | packageهای stats موفق؛ سنجش دانلود UDP mux مشکل تکرارشونده دارد |
| safe apply و چند کنترل‌کننده | تأیید/rollback دوطرفه و multi-master/removal در تکرار focused نیز یکجا پاس شدند | qualification عملی مشابه در این POC کامل نشده است |
| guard پس از auto-off | شکست تاریخی focused؛ diagnostic، focused instrumented و r2 پاس؛ علت اختلاف باز | نتیجهٔ قابل مقایسه در این POC ثبت نشده است |
| وابستگی به نصب/مدیریت host | unit واقعی در POC قبلی؛ integration باید بدون installer داخلی باشد | packageهای مدیریت را نمی‌توان به‌تنهایی تأیید نصب/cleanup واقعی دانست |
| MikroTik | EoIP نامزد است؛ دستگاه واقعی آزموده نشده | framing/codec کافی برای ادعای interop نیست |
| انتخاب نهایی | انتخاب نشده | انتخاب نشده |

r2 نخست، پیگیری conntrack، verification آرشیو/audit و guarded cleanup پایان یافته‌اند؛ آن اجراها تکرار نشوند. کارهای باز شامل AES-GCM روی CPU سازگار، علت guard، udpmux C-TUNNEL، qualification واقعی Linux/Linux و MikroTik/Linux، و انتخاب engine است. ترتیب و پیش‌نیازهای پیشنهادی در بخش ۱۱ roadmap ثبت شده‌اند. هیچ engine نهایی انتخاب نشده؛ UI/runtime/install/provisioning ماژول هنوز پیاده‌سازی نشده و در این ثبت مستنداتی، commit/push/deployment یا آزمون تازه انجام نشده است.
