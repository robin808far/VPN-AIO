⁧پیشنهاد نهایی، **یک SmartDNS Core مستقل با ماژول Go، سرویس‌های اجرایی، API، دیتابیس، تنظیمات و انتشار مستقل** است. پنل VPN-AIO فقط از طریق یک adapter اختیاری آن را مدیریت کند؛ هیچ وابستگی به Tunnel، FRP یا GOST ایجاد نشود.⁩

⁧این سند پیشنهاد طراحی است و هنوز تأیید یا پیاده‌سازی نشده است. بررسی شامل کد سه مرجع، معماری فعلی VPN-AIO و موجودی خواندنی سه سرور بود.⁩

**⁧۱. مبنای بررسی و مقایسهٔ فنی مراجع⁩**

⁧خواندن منابع به revisionهای مشخص محدود شد:⁩

| ⁧پروژه⁩ | ⁧revision بررسی‌شده⁩ | ⁧تاریخ و وضعیت⁩ |
|---|---|---|
| ⁧`⁦dns-ui⁩`⁩ | ⁧`⁦2a3158daadc24a73cad305d4838ecd2f6ae2edc0⁩`⁩ | ⁧۶ دسامبر ۲۰۲۶؛ متناظر با `⁦v0.2.0⁩`⁩ |
| ⁧`⁦doctor-dns⁩`⁩ | ⁧`⁦e31bbc959a00d4907988d9d163407180851c2d23⁩`⁩ | ⁧۱۲ اکتبر ۲۰۲۶؛ متناظر با `⁦v0.10.7⁩`؛ عنوان انتشار شامل alpha⁩ |
| ⁧`⁦HyperDNS/main⁩`⁩ | ⁧`⁦4a899a90c682d14aa8fdc4506dd6efd84316956c⁩`⁩ | ⁧۲۱ سپتامبر ۲۰۲۶؛ `⁦v2.2.0-beta.1⁩`⁩ |
| ⁧`⁦HyperDNS/hyperforge⁩`⁩ | ⁧`⁦af7f1496ab8dfd12e98b484f0fb934e3ac28e997⁩`⁩ | ⁧۱۴ نوامبر ۲۰۲۶؛ کد توسعهٔ جدیدتر⁩ |

⁧در HyperDNS، انتشار `⁦v2.8.0-beta.1⁩` روی commit دیگری است؛ یافته‌های شاخهٔ `⁦hyperforge⁩` را نباید به باینری آن انتشار نسبت داد.⁩

| ⁧موضوع⁩ | ⁧dns-ui⁩ | ⁧doctor-dns⁩ | ⁧HyperDNS⁩ |
|---|---|---|---|
| ⁧استک اصلی⁩ | ⁧Go، SQLite خالص Go، TypeScript/DOM⁩ | ⁧Python، nginx، dnsmasq، SQLite و اسکریپت‌های سیستم⁩ | ⁧Go، bbolt، HTML/JavaScript⁩ |
| ⁧DNS UDP/TCP⁩ | ⁧پیاده‌سازی داخلی⁩ | ⁧توسط dnsmasq⁩ | ⁧پیاده‌سازی داخلی⁩ |
| ⁧DoT/DoH ورودی⁩ | ⁧هر دو⁩ | ⁧nginx همراه bridge پایتون⁩ | ⁧هر دو⁩ |
| ⁧upstream رمزگذاری‌شده⁩ | ⁧UDP/TCP/DoT/DoH⁩ | ⁧وابسته به پیکربندی resolverها؛ bridge محلی UDP/TCP⁩ | ⁧مسیر بررسی‌شده عمدتاً UDP/TCP⁩ |
| ⁧دامنه و گروه⁩ | ⁧exact، suffix، wildcard، regex و geosite⁩ | ⁧service/template، suffix و استثناها⁩ | ⁧suffix، wildcard ابتدایی، preset و سیاست مشترک⁩ |
| ⁧TLS passthrough⁩ | ⁧SNI روی TCP؛ بدون رمزگشایی TLS مقصد⁩ | ⁧`⁦ssl_preread⁩` در Relay و Exit⁩ | ⁧SNI/HTTP Host روی TCP؛ بدون رمزگشایی TLS مقصد⁩ |
| ⁧Relay/Exit دو‌سروری مستقل⁩ | ⁧ندارد؛ کنترل نود دارد⁩ | ⁧دارد⁩ | ⁧ندارد؛ relay عمدتاً انتقال TCP داخل daemon است⁩ |
| ⁧ارتباط بین نودها⁩ | ⁧کنترل HTTPS/JSON با mTLS⁩ | ⁧دادهٔ TCP؛ کنترل HTTPS با pin گواهی؛ BackPack اختیاری⁩ | ⁧کانال مستقل Relay/Exit مشاهده نشد⁩ |
| ⁧UDP سرویس‌ها⁩ | ⁧L4 مبتنی بر nftables، با محدودیت نگاشت⁩ | ⁧مسیر عمومی UDP بازی احراز نشد⁩ | ⁧پراکسی UDP بازی وجود ندارد⁩ |
| ⁧QUIC/ECH⁩ | ⁧پشتیبانی اختصاصی احراز نشد⁩ | ⁧پشتیبانی مشتری احراز نشد⁩ | ⁧پشتیبانی اختصاصی احراز نشد⁩ |
| ⁧Client و مصرف⁩ | ⁧IP/CIDR، quota و آمار نود⁩ | ⁧حساب، IP، template، آمار relay⁩ | ⁧IP ثبت‌شده، quota و آمار proxy⁩ |
| ⁧تست⁩ | ⁧تست‌های محدود؛ پوشش اصلی resolver/engine ناقص⁩ | ⁧تست‌های متعدد در `⁦tools⁩`؛ بعضی mock یا skip مشروط⁩ | ⁧تست‌های Go، race، frontend و scripts در CI⁩ |
| ⁧amd64/arm64⁩ | ⁧recipe ساخت هر دو⁩ | ⁧انتخاب اجزای هر دو معماری در installer⁩ | ⁧cross-build هر دو تعریف شده⁩ |
| ⁧License⁩ | ⁧PolyForm Perimeter 1.0.1⁩ | ⁧MIT، با استثناهای اجزای همراه⁩ | ⁧عنوان AGPLv3، با ابهام متن مجوز⁩ |

⁧منابع اصلیِ کد، فراتر از README:⁩

- **⁧dns-ui:** [DNS server](https://github.com/Sir-MmD/dns-ui/blob/2a3158daadc24a73cad305d4838ecd2f6ae2edc0/internal/dnssrv/server.go)، [resolver/cache](https://github.com/Sir-MmD/dns-ui/blob/2a3158daadc24a73cad305d4838ecd2f6ae2edc0/internal/resolver/resolver.go)، [L4](https://github.com/Sir-MmD/dns-ui/blob/2a3158daadc24a73cad305d4838ecd2f6ae2edc0/internal/engine/l4.go)، [کنترل نود](https://github.com/Sir-MmD/dns-ui/blob/2a3158daadc24a73cad305d4838ecd2f6ae2edc0/internal/node/node.go).⁩
- **⁧doctor-dns:** [همگام‌سازی و profileها](https://github.com/mehdi047/doctor-dns/blob/e31bbc959a00d4907988d9d163407180851c2d23/templates/smartdns-sync)، [DoH/DoT bridge](https://github.com/mehdi047/doctor-dns/blob/e31bbc959a00d4907988d9d163407180851c2d23/templates/smartdns-doh)، [Relay](https://github.com/mehdi047/doctor-dns/blob/e31bbc959a00d4907988d9d163407180851c2d23/templates/relay-nginx.conf)، [Exit](https://github.com/mehdi047/doctor-dns/blob/e31bbc959a00d4907988d9d163407180851c2d23/templates/exit-nginx.conf).⁩
- **⁧HyperDNS:** [DNS handler](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/internal/core/dns/handler.go)، [matcher](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/internal/core/matcher/matcher.go)، [SNI proxy](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/internal/core/proxy/sni.go)، [محافظ مقصد](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/internal/core/proxy/target.go)، [به‌روزرسانی preset](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/internal/presetupd/updater.go).⁩

⁧هیچ‌یک از تست‌ها یا باینری‌های این مراجع اجرا نشد. وجود recipe ساخت یا CI، پذیرش عملیاتی دو معماری و همهٔ بازی‌ها را ثابت نمی‌کند. بخش‌هایی از فایل‌های بزرگ `⁦doctor-dns⁩` به‌صورت هدفمند خوانده شد؛ ممیزی کامل تمام handlerها و منشأ تمام کد ادعا نمی‌شود.⁩

**⁧۲. الگوهای پیشنهادی از هر پروژه⁩**

| ⁧مرجع⁩ | ⁧الگوی مناسب⁩ | ⁧رفتاری که منتقل نمی‌شود⁩ |
|---|---|---|
| ⁧dns-ui⁩ | ⁧گروه‌بندی، semantics صریح wildcard، پیش‌بررسی برخورد پورت، snapshot تنظیمات و کنترل نود⁩ | ⁧نگاشت L4 با یک مقصد برای هر client/group؛ محدودیت License؛ حسابداری delta بدون تحویل تضمین‌شده⁩ |
| ⁧doctor-dns⁩ | ⁧جداسازی نقش Relay/Exit، کاتالوگ service/template، تفکیک download از login، کنترل خطای resolver⁩ | ⁧وابستگی به مجموعهٔ nginx/dnsmasq/installer، بازکردن gate پراکسی همراه Public DNS، وابستگی به BackPack⁩ |
| ⁧HyperDNS⁩ | ⁧matcher بر مبنای label، bounded workerها، کنترل rebinding، کاتالوگ نسخه‌دار و امضاشده⁩ | ⁧مدل مدیر موازی، توکن مرورگر در `⁦localStorage⁩`، افزایش TTL اصلی، نادیده‌گرفتن خطای persistence⁩ |

⁧دو نتیجهٔ کدی مستقیماً بر طراحی اثر دارند:⁩

- ⁧در `⁦doctor-dns⁩` و HyperDNS، محدودیت دامنه در DNS الزاماً در مسیر پراکسی دوباره اعمال نمی‌شود؛ مشتری دارای IP مجاز می‌تواند مستقیماً به پراکسی با SNI دیگری وصل شود. **SmartDNS جدید باید مجوز مقصد را هم در Relay و هم در Exit بررسی کند.⁩**
- ⁧مدل L4 در `⁦dns-ui⁩` می‌تواند با lookup نام دوم، مقصد اتصال تازهٔ همان client/group را تغییر دهد. **نگاشت UDP نباید به «آخرین دامنهٔ پرسیده‌شده» متکی باشد.⁩**

⁧انتخاب پیشنهادی، پیاده‌سازی مستقل بر اساس استانداردها و این رفتارهای قابل مشاهده است؛ انتقال یک پروژهٔ کامل توصیه نمی‌شود.⁩

**⁧۳. معماری مستقل SmartDNS Core و اتصال به VPN-AIO⁩**

⁧درخت فعلی VPN-AIO دارای این شواهد است:⁩

| ⁧بخش⁩ | ⁧وضعیت فعلی و اثر بر طراحی⁩ |
|---|---|
| ⁧Backend⁩ | ⁧[go.mod](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/go.mod:1>): Go `⁦1.26.2⁩`، Gin `⁦1.12.0⁩`، GORM `⁦1.31.1⁩` و SQLite driver `⁦1.6.0⁩`⁩ |
| ⁧Frontend⁩ | ⁧Vue `⁦2.7.16⁩`، Ant Design Vue CSS `⁦1.7.8⁩`، قالب Go، `⁦[[ ]]⁩`، TOML و softnav⁩ |
| ⁧Authentication⁩ | ⁧[session](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/web/session/session.go:115>) کاربر جاری و generation دیتابیس را بررسی می‌کند⁩ |
| ⁧Authorization⁩ | ⁧[permissionها](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/database/model/permission.go:11>) bitmask ذخیره‌شده‌اند؛ بیت تازه باید append شود⁩ |
| ⁧API ماشین⁩ | ⁧`⁦node-sync/node-admin⁩` قرارداد Node هستند و نباید مجوز SmartDNS محسوب شوند⁩ |
| ⁧حساب‌ها⁩ | ⁧[Account](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/database/model/model.go:646>) هویت سراسری است؛ عضویت و breakdown مصرف جداست⁩ |
| ⁧Lifecycle⁩ | ⁧[Server.Stop](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/web/web.go:732>) runtimeهای تحت مالکیت پنل را متوقف می‌کند⁩ |
| ⁧Build⁩ | ⁧پنل از bundleهای Xray/VPN و CGO استفاده می‌کند؛ SmartDNS به آن‌ها نیاز ندارد⁩ |

⁧گزینهٔ منتخب:⁩

```mermaid
flowchart TB
    UI["VPN-AIO · Vue 2"]
    BFF["SmartDNS adapter اختیاری"]
    CTL["SmartDNS Controller · API مستقل"]
    DB["SmartDNS DB"]
    R["SmartDNS Relay"]
    E["SmartDNS Exit"]
    T["Tunnel Core مستقل"]

    UI --> BFF
    BFF -->|"Management API"| CTL
    CTL --> DB
    CTL -->|"Snapshot / Lease"| R
    CTL -->|"Snapshot / Lease"| E
    R -->|"mTLS carrier"| E
```

⁧سه نقش اجرایی در processهای جدا اجرا می‌شوند:⁩

- **⁧Controller:** مالک تنظیمات مطلوب، API، enrollment، کاتالوگ، deployment و ledger.⁩
- **⁧Relay:** DNS کاربران، کنترل Client، SNI passthrough و شمارش مصرف.⁩
- **⁧Exit:** کنترل مستقل مقصد، resolve در خارج و اتصال به origin.⁩

⁧هر نقش service، user، cgroup، state و محدودیت منابع خودش را دارد. اشتراک کد داخلی SmartDNS مجاز است؛ اشتراک process و shutdown با پنل یا Tunnel انجام نمی‌شود.⁩

⁧قرارداد استقلال:⁩

- ⁧ساخت از پوشهٔ `⁦smartdns/⁩` با `⁦GOWORK=off⁩` و بدون assetهای ریشه ممکن باشد.⁩
- ⁧Core هیچ import از پنل، `⁦tunnel/⁩`، FRP یا GOST نداشته باشد.⁩
- ⁧پنل غایب یا متوقف، مانع اجرای Core نشود.⁩
- ⁧Core غایب یا خراب، فقط وضعیت مدیریت آن را unavailable کند؛ startup پنل شکست نخورد.⁩
- ⁧هیچ `⁦Requires⁩` یا `⁦PartOf⁩` میان unitهای SmartDNS و Tunnel/پنل تعریف نشود.⁩
- ⁧استفادهٔ احتمالی از مسیر شبکهٔ Tunnel، فقط adapter اختیاری با قرارداد عمومی باشد؛ نبود آن مسیر، وابستگی اجباری ایجاد نکند.⁩

⁧دیتابیس Controller مستقل است. Relay و Exit فقط state محلیِ snapshot، epoch، receipt و حسابداری لازم را نگه می‌دارند؛ فایل SQLite میان processها یا سرورها مشترک نمی‌شود.⁩

**⁧۴. معماری Relay، Exit و محدودیت پروتکل‌ها⁩**

⁧مسیر عادی:⁩

```text
Client → Relay DNS → upstream معتبر → پاسخ واقعی
Client → سرویس خارجی به‌صورت مستقیم
```

⁧مسیر دامنهٔ منتخب:⁩

```text
Client → Relay DNS → resolve-only در Exit
       ← IP عمومی Relay

Client → Relay:443
       → بررسی IP، سهمیه و ClientHello/SNI
       → mTLS + HTTP/2 CONNECT
       → Exit: بررسی مستقل سیاست، SNI و مقصد
       → origin
```

⁧Relay آغازکنندهٔ اتصال به Exit است؛ در MVP نیازی به reverse tunnel یا شماره‌گیری Exit به ایران نیست.⁩

⁧دو عملیات بین Relay و Exit جدا هستند:⁩

| ⁧عملیات⁩ | ⁧کاربرد⁩ |
|---|---|
| ⁧`⁦POST /peer/v1/resolve⁩`⁩ | ⁧بررسی نام منتخب، CNAME، وجود آدرس و TTL؛ بدون اتصال TCP به origin⁩ |
| ⁧HTTP/2 `⁦CONNECT⁩`⁩ | ⁧حمل یک جریان TCP پس از کنترل مجدد مجوز و مقصد⁩ |

⁧در CONNECT، Relay بایت‌های ClientHello را پیش از انتظار پاسخ `⁦200⁩` می‌فرستد؛ Exit ابتدا آن‌ها را بررسی و سپس origin را dial می‌کند. این ترتیب از وابستگی دوری جلوگیری می‌کند.⁩

**⁧TLS سرویس مقصد رمزگشایی نمی‌شود.** گواهی سرویس اصلی همچنان توسط Client بررسی می‌شود. TLS مربوط به DoH/DoT و کانال بیرونی Relay↔Exit، گواهی‌های جدا دارد.⁩

⁧حدود محصول:⁩

| ⁧قابلیت⁩ | ⁧تصمیم پیشنهادی⁩ |
|---|---|
| ⁧DNS UDP/TCP، DoT، DoH⁩ | ⁧داخل MVP⁩ |
| ⁧TLS روی TCP/443 با SNI آشکار⁩ | ⁧داخل MVP⁩ |
| ⁧TCP بدون SNI یا پورت اختصاصی⁩ | ⁧مرحلهٔ بعد، با profile و مقصد صریح⁩ |
| ⁧HTTP/80⁩ | ⁧مرحلهٔ بعد؛ allowlist و حفظ رفتار Range؛ بدون redirect عمومی اجباری⁩ |
| ⁧UDP بازی⁩ | ⁧مرحلهٔ مستقل پس از طراحی نگاشت مقصد⁩ |
| ⁧QUIC/HTTP3⁩ | ⁧خارج از MVP؛ fallback مشتری تضمین نمی‌شود⁩ |
| ⁧ECH⁩ | ⁧در profile سخت‌گیرانهٔ MVP پشتیبانی نمی‌شود⁩ |

⁧برای UDP، دو راه معتبر باقی می‌ماند:⁩

1. ⁧نگاشت بدون ابهامِ `⁦(Relay IP, port, protocol) → service target⁩`.⁩
2. ⁧Client agent اختیاری که مقصد و هویت را صریح حمل کند.⁩

⁧یک IP مشترک و DNS به‌تنهایی، مقصد دلخواه UDP را مشخص نمی‌کند. با منابع فعلی، وجود pool عمومی IP برای راه اول احراز نشده است. بازی‌های P2P، hardcoded IP، STUN و مسیر کامل gameplay نیز صرفاً با فهرست دامنه پشتیبانی‌شده محسوب نمی‌شوند.⁩

⁧کانال UDP آینده می‌تواند بر استاندارد [CONNECT-UDP/MASQUE](https://www.rfc-editor.org/rfc/rfc9298.html) و QUIC DATAGRAM بنا شود؛ انتخاب کتابخانه و qualification آن گیت جدا دارد.⁩

**⁧۵. ساختار پوشه‌ها، build و release⁩**

⁧ساختار پیشنهادی، همگی برای مرحلهٔ پس از تأیید:⁩

```text
smartdns/
  go.mod
  go.sum
  LICENSE
  NOTICE
  cmd/
    smartdnsd/
    smartdnsctl/
  api/
    openapi.yaml
    peer-protocol.md
  internal/
    config/
    controller/
    policy/
    resolver/
    cache/
    relay/
    exit/
    carrier/
    identity/
    accounting/
    store/
      migrations/
    telemetry/
  deploy/
    systemd/
  tests/
    integration/
    e2e/
    fixtures/
  build/

web/controller/smartdns.go        # adapter اختیاری
web/service/smartdns_client.go
web/html/smartdns.html
web/assets/js/smartdns.js
.github/workflows/smartdns-check.yml
```

⁧Go و نسخه‌های dependency در ماژول جدید مستقلاً pin می‌شوند. استفاده از `⁦miekg/dns⁩`، GORM و SQLite موجود، گزینهٔ اولیه است؛ وابستگی indirect ریشه به ماژول جدید ارث نمی‌رسد. هیچ dependency در این مرحله اضافه نشده است.⁩

⁧برای SQLite/CGO، build و اجرای native روی Linux `⁦amd64⁩` و `⁦arm64⁩` لازم است. cross-compile به‌تنهایی معیار پشتیبانی نخواهد بود.⁩

**⁧گیت مهم انتشار:** جداسازی نام تگ کافی نیست:⁩

- ⁧[build.sh](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/build.sh:313>) از `⁦git describe --tags⁩` بدون فیلتر استفاده و `⁦config/version⁩` را بازنویسی می‌کند.⁩
- ⁧workflow انتشار، تگ قبلی changelog را از همهٔ تگ‌ها انتخاب می‌کند.⁩
- ⁧[panelupdate.go](</C:/Users/mef/Documents/OpenCode Projects/VPN-AIO/web/service/panelupdate.go:54>) به `⁦releases/latest⁩` متکی است.⁩

⁧پیشنهاد فعلی: ابتدا artifactهای مستقل CI؛ **بدون ایجاد تگ یا Release محصول SmartDNS در مخزن فعلی**. برای انتشار، کانال توزیع جدا پیشنهاد می‌شود؛ انتشار در همین مخزن به اصلاح و تأیید جداگانهٔ این قراردادها نیاز دارد. Release `⁦7.4.2⁩` در این طرح تغییری نمی‌کند.⁩

**⁧۶. API و رابط مدیریت⁩**

⁧API عمومی مدیریت Core، نسخه‌دار و مستقل از cookie پنل باشد؛ مثلاً `⁦/api/v1⁩`.⁩

| ⁧حوزه⁩ | ⁧APIهای اصلی پیشنهادی⁩ |
|---|---|
| ⁧وضعیت⁩ | ⁧`⁦GET /status⁩`، `⁦/capabilities⁩`، `⁦/nodes/{id}/status⁩`⁩ |
| ⁧نودها⁩ | ⁧CRUD نود، صدور/مصرف enrollment، تمدید و ابطال گواهی⁩ |
| ⁧Client⁩ | ⁧CRUD، source binding، سهمیه، انقضا، revoke⁩ |
| ⁧دامنه⁩ | ⁧CRUD مجموعه‌ها، import موقت، preview و activate⁩ |
| ⁧سرویس⁩ | ⁧دسته‌بندی، domain set، protocol profile و Exit pool⁩ |
| ⁧سیاست⁩ | ⁧CRUD، `⁦POST /policies/preview⁩` با توضیح علت انتخاب⁩ |
| ⁧تنظیمات⁩ | ⁧`⁦GET/PUT /config⁩` همراه `⁦ETag/If-Match⁩`⁩ |
| ⁧اعمال⁩ | ⁧validate، deployment، rollback و دریافت job/receipt⁩ |
| ⁧آمار⁩ | ⁧usage، connectionها، خطاها و audit با pagination⁩ |
| ⁧عملیات⁩ | ⁧cache purge، enable/disable، drain و reload⁩ |

⁧تغییرات، `⁦operation ID⁩` و idempotency key داشته باشند. پاسخ timeout نباید موفقیت یا replay خودکار عملیات را القا کند.⁩

⁧API خصوصی نودها جداست:⁩

```text
/peer/v1/enroll
/peer/v1/snapshots
/peer/v1/receipts
/peer/v1/leases
/peer/v1/usage
/peer/v1/resolve
CONNECT
```

⁧مدیریت محلی از Unix socket محدودشده یا CLI؛ مدیریت راه دور از TLS/mTLS و scopeهای مستقل انجام شود.⁩

⁧adapter پنل:⁩

- ⁧صفحهٔ `⁦/panel/smartdns⁩` و APIهای `⁦/panel/api/smartdns/*⁩`.⁩
- ⁧حفظ envelope موجود `⁦success/msg/obj⁩`.⁩
- ⁧عدم ارسال توکن مدیریتی Core به مرورگر.⁩
- ⁧MVP پنل فقط برای super-admin؛ دسترسی تفویض‌شده پس از گیت authorization.⁩
- ⁧permissionهای تازه append شوند و `⁦PermTunnel⁩` یا `⁦node-admin⁩` مجوز ضمنی نباشند.⁩
- ⁧کنترل CSRF و Origin برای تمام روش‌های تغییردهنده، پیش از تماس با Core.⁩
- ⁧فقط mode فعلی `⁦full⁩` در مرحلهٔ اول؛ allowlist مربوط به `⁦tunnel-only⁩` تغییر نکند.⁩

⁧مسیر اصلی کاربر:⁩

```text
اتصال به Core موجود
→ ثبت Relay/Exit
→ انتخاب مجموعهٔ سرویس‌ها
→ ثبت IP مجاز
→ مشاهدهٔ preview
→ apply
→ مشاهدهٔ revision واقعی هر نود و مصرف
```

⁧صفحه باید وضعیت‌های متصل‌نشده، loading، unavailable، partial apply، degraded، empty و forbidden را جدا نمایش دهد. Vue، AntDV، RTL و ترجمه‌های موجود حفظ شوند؛ هنگام خروج از صفحه، polling، درخواست‌ها و listenerها پاک شوند.⁩

**⁧۷. تنظیمات، مدل داده و semantics دامنه⁩**

⁧تنظیمات سه لایه دارند:⁩

| ⁧لایه⁩ | ⁧محتوا⁩ |
|---|---|
| ⁧Bootstrap⁩ | ⁧شناسه و نقش نود، listenerها، مسیر state، نشانی Controller و ارجاع کلیدها⁩ |
| ⁧Desired state⁩ | ⁧Clientها، دامنه‌ها، سرویس‌ها، سیاست‌ها و سهمیه در DB Controller⁩ |
| ⁧Runtime snapshot⁩ | ⁧خروجی تغییرناپذیر، امضاشده و مخصوص هر نود، همراه revision و digest⁩ |

⁧کلید خصوصی، token و credential در blob عمومی تنظیمات، preview، log یا export معمولی قرار نمی‌گیرند.⁩

⁧مدل‌های اصلی:⁩

| ⁧مدل⁩ | ⁧فیلدهای مهم⁩ |
|---|---|
| ⁧`⁦Node⁩`⁩ | ⁧UUID، role، endpoint، capability، certificate reference، observed revision⁩ |
| ⁧`⁦Client⁩`⁩ | ⁧UUID، tenant، enable، expiry، quota و policy⁩ |
| ⁧`⁦SourceBinding⁩`⁩ | ⁧Client، IP دقیق، انقضا و روش اثبات⁩ |
| ⁧`⁦DomainSet⁩`⁩ | ⁧نام، نسخه، origin، License، digest و وضعیت فعال⁩ |
| ⁧`⁦DomainRule⁩`⁩ | ⁧الگو، نوع تطبیق، action، priority و service⁩ |
| ⁧`⁦Service⁩`⁩ | ⁧دسته، domain setها، protocol profile و Exit pool⁩ |
| ⁧`⁦Snapshot⁩`⁩ | ⁧epoch، revision، digest، node و lease⁩ |
| ⁧`⁦Deployment⁩`⁩ | ⁧desired revision، وضعیت هر نود، receipt و خطا⁩ |
| ⁧`⁦Usage⁩`⁩ | ⁧Relay UUID، epoch، sequence و شمارنده‌های تجمعی⁩ |
| ⁧`⁦AuditEvent⁩`⁩ | ⁧actor، عملیات، resource و نتیجه؛ بدون secret⁩ |

⁧ارجاع به حساب VPN-AIO اختیاری و namespaced باشد؛ FK میان دو DB ایجاد نشود. `⁦Account.UUID⁩` پروتکلی یا email نباید به‌عنوان اثبات هویت SmartDNS استفاده شود. اتصال سهمیهٔ مشترک VPN و SmartDNS مرحلهٔ جداست.⁩

⁧قواعد تطبیق:⁩

- ⁧`⁦exact:example.com⁩`: فقط همان نام.⁩
- ⁧`⁦suffix:example.com⁩`: apex و زیردامنه‌ها.⁩
- ⁧`⁦*.example.com⁩`: زیردامنه‌ها، بدون apex.⁩
- ⁧مقایسه در مرز label، پس از normalization و IDNA.⁩
- ⁧regex و wildcard میانی خارج از MVP.⁩
- ⁧منع‌های ایمنی مقدم؛ سپس exact/طولانی‌ترین suffix و priority صریح.⁩
- ⁧تعارض هم‌اولویت هنگام compile رد شود؛ ترتیب تصادفی DB تعیین‌کننده نباشد.⁩

⁧کاتالوگ سرویس، وابستگی‌های login/control، download، voice و gameplay را جدا نگه دارد. نام یک بازی در کاتالوگ به معنی پذیرش همهٔ مسیرهای آن نیست.⁩

⁧برای جلوگیری از دورزدن سیاست با CNAME و cache، view دامنهٔ منتخب در MVP صریحاً محدود است:⁩

| ⁧سؤال⁩ | ⁧پاسخ دامنهٔ منتخب⁩ |
|---|---|
| ⁧A/AAAA⁩ | ⁧resolve-only در Exit؛ سپس پاسخ مصنوعی در نام اصلی، بدون افشای زنجیرهٔ CNAME واقعی⁩ |
| ⁧CNAME⁩ | ⁧`⁦NOERROR/NODATA⁩`⁩ |
| ⁧HTTPS/SVCB⁩ | ⁧در compatibility view انتخاب‌شده، `⁦NOERROR/NODATA⁩`⁩ |
| ⁧TXT/MX/SRV و سایر نوع‌ها⁩ | ⁧`⁦REFUSED⁩` در MVP؛ توسعهٔ سازگاری در مرحلهٔ بعد⁩ |

⁧اگر زنجیرهٔ نام عادی وارد دامنهٔ منتخب/مسدود شود، پاسخ واقعیِ دورزننده برگردانده نشود؛ تا تعریف صریح سیاست نام اولیه، `⁦SERVFAIL⁩` با علت `⁦alias_policy_boundary⁩` داده شود.⁩

⁧این view جایگزین شفافِ همهٔ رفتارهای authoritative DNS نیست و باید در UI و مستندات معرفی شود.⁩

**⁧۸. امنیت و جلوگیری از سوءاستفاده⁩**

**⁧هویت Client:** در MVP یک Client نمایندهٔ یک IP عمومی یا گروه پشت همان NAT است. توکن DoH، هویت اتصال TLS بعدی را ثابت نمی‌کند.⁩

- ⁧bindingها فقط `⁦/32⁩` و `⁦/128⁩` و در هر cluster/listener یکتا باشند.⁩
- ⁧تعارض ثبت هم‌زمان اتمی رد شود.⁩
- ⁧انتقال مالکیت با revoke/drain و ثبت تازه انجام شود.⁩
- ⁧دو tenant پشت CGNAT مشترک، روی همان listener سیاست متمایز قابل اتکا ندارند.⁩
- ⁧ثبت IP پویا باید از مشاهدهٔ اتصال معتبر اثبات شود؛ payload یا header دلخواه کافی نیست.⁩
- ⁧UDP هیچ binding یا lease احراز هویتی ایجاد یا تمدید نکند.⁩

**⁧Open Resolver و reflection:⁩**

- ⁧پیش‌فرض deny؛ ACL پیش از cache و روی هر چهار transport.⁩
- ⁧محدودسازی QPS، بایت، اتصال و queryهای در حال اجرا.⁩
- ⁧محدودکردن ANY و رد AXFR/UPDATE.⁩
- ⁧پاسخ UDP با توجه به EDNS، حداکثر ۱۲۳۲ بایت؛ پاسخ بزرگ‌تر با TC/TCP.⁩
- ⁧پیش از DNS Cookie معتبر، بودجهٔ پاسخ کوچک و RRL اعمال شود.⁩
- ⁧جعل source در UDP با ACL به‌طور مطلق حذف نمی‌شود؛ DoT/DoH حفاظت leg مشتری را فراهم می‌کنند.⁩

**⁧DNS Spoofing و upstream:⁩**

- ⁧upstreamهای DoT/DoH با اعتبارسنجی گواهی و bootstrap مستقل از resolver خود سرویس.⁩
- ⁧در UDP اختیاری، تطبیق ID، سؤال و آدرس/پورت پاسخ و تصادفی‌سازی مناسب طبق [RFC 5452](https://www.rfc-editor.org/rfc/rfc5452.html).⁩
- ⁧اعتماد به resolver اعتبارسنج DNSSEC باید صریح باشد؛ رمزگذاری transport جای DNSSEC نیست.⁩
- ⁧پاسخ مصنوعی `⁦AD=0⁩` داشته باشد و امضای جعلی یا RRSIG اصلی روی دادهٔ تغییرکرده ارائه نشود.⁩
- **⁧بازنویسی پاسخ دامنهٔ امضاشده با اعتبارسنجی مستقل DNSSEC در Client سازگار نیست.** حالت DNSSEC شفاف، پاسخ واقعی می‌دهد و مسیریابی مصنوعی ندارد.⁩

**⁧جلوگیری از Open Proxy و SSRF:⁩**

- ⁧مجوز source، Client، سرویس و مقصد در Relay و Exit دوباره بررسی شود.⁩
- ⁧Exit پیش از dial، SNI را مستقلاً با CONNECT authority تطبیق دهد.⁩
- ⁧IP literal، مقصد خصوصی، loopback، link-local، metadata، آدرس‌های زیرساخت خود سامانه و شکل‌های انتقالی IPv6 بررسی و رد شوند.⁩
- ⁧CNAMEها و تمام آدرس‌های نهایی بررسی شوند؛ dial به IP بررسی‌شده انجام شود تا lookup دوم rebinding ایجاد نکند.⁩
- ⁧هیچ fallback خاموش از Exit نامعتبر به خروج مستقیم محلی وجود نداشته باشد.⁩

**⁧حدود SNI/ECH:** profile سخت‌گیرانهٔ پیشنهادی، هر ECH extension، شامل GREASE احتمالی، را رد می‌کند. حذف HTTPS/SVCB تضمین حذف GREASE نیست؛ بنابراین پشتیبانی مرورگرهای جدید باید بر اساس نسخه/profile واقعی آزموده شود.⁩

⁧بدون رمزگشایی TLS، `⁦Host/:authority⁩` رمز‌شده قابل کنترل نیست؛ domain fronting روی مقصد پذیرنده همچنان محدودیت این مدل است. تضمین، کنترل SNI و مقصد تأییدشده است.⁩

**⁧منابع و secrets:⁩**

- ⁧admission پیش از ساخت worker و buffer.⁩
- ⁧سقف اولیهٔ پیشنهادی: ۶۴ handshake معلق، ۲۵۶ TCP فعال در Relay و ۵۱۲ در Exit؛ محدودیت مستقل IP/tenant/peer.⁩
- ⁧ClientHello حداکثر ۶۴KiB و ۵ ثانیه.⁩
- ⁧سقف مشترک DNS برای همهٔ transportها؛ DoH از gate جدا عبور نکند.⁩
- ⁧کلیدها خصوصی، گواهی‌ها نقش‌دار، bootstrap یک‌بارمصرف و rotation/revoke مستقل.⁩
- ⁧feedها با HTTPS، محدودیت اندازه و decompression، محافظ SSRF، digest، provenance و activation صریح دریافت شوند.⁩
- ⁧TLS payload و credential ثبت نشوند؛ retention و حجم log محدود باشد.⁩

⁧این اعداد سقف‌های پیشنهادی آغازین‌اند، نه ظرفیت اندازه‌گیری‌شده.⁩

**⁧۹. Cache، TTL، اعمال تنظیمات و Failover⁩**

| ⁧مورد⁩ | ⁧قرارداد پیشنهادی⁩ |
|---|---|
| ⁧کلید cache⁩ | ⁧tenant/view، revision، نام، type/class، DO/CD و upstream context⁩ |
| ⁧ECS⁩ | ⁧پیش‌فرض غیرفعال؛ در صورت فعال‌سازی، context آن باید در cache لحاظ شود⁩ |
| ⁧TTL مثبت⁩ | ⁧کاهش با زمان؛ بدون افزایش TTL اصلی؛ TTL صفر ذخیره نشود⁩ |
| ⁧پاسخ مصنوعی⁩ | ⁧حداکثر ۳۰ ثانیه و کمتر از TTL باقی‌ماندهٔ origin، lease و اعتبار مسیر⁩ |
| ⁧پاسخ منفی⁩ | ⁧NXDOMAIN/NODATA طبق SOA و RFC 2308، با سقف قابل تنظیم⁩ |
| ⁧خطای resolution⁩ | ⁧cache محدود ۱ تا ۳۰۰ ثانیه طبق [RFC 9520](https://www.rfc-editor.org/rfc/rfc9520)، همراه backoff⁩ |
| ⁧درخواست هم‌زمان یکسان⁩ | ⁧single-flight⁩ |
| ⁧stale⁩ | ⁧محدود، در همان view؛ برای DNSSEC-bogus، مجوز لغوشده یا مسیر ناسالم استفاده نشود⁩ |
| ⁧حافظه⁩ | ⁧سقف بایتی؛ مقدار اولیهٔ پیشنهادی cache برابر ۶۴MiB⁩ |

⁧DoH مطابق [RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)، GET و POST و `⁦application/dns-message⁩` داشته باشد. cache HTTP نباید پاسخ شخصی‌شده را میان Clientها مشترک کند.⁩

⁧اعمال تنظیمات توزیع‌شده atomic فرض نمی‌شود:⁩

```text
ذخیرهٔ revision مطلوب
→ compile/validate
→ prepare در Exit
→ فعال‌سازی Exit با پذیرش موقت revision قبلی
→ فعال‌سازی Relay
→ receipt
→ retirement نسخهٔ قبلی
```

- ⁧در MVP فقط یک deployment هم‌زمان.⁩
- ⁧هر نود highwater پایدار داشته باشد؛ job قدیمی نتواند revision جدید را عقب ببرد.⁩
- ⁧وضعیت‌های `⁦prepared/active/retiring⁩` جدا ثبت شوند.⁩
- ⁧crash پس از فعال‌سازی Exit و پیش از Relay، وضعیت partial دارد؛ بازیابی بر اساس receipt انجام شود.⁩
- ⁧rollback یک revision تازه با محتوای قبلی است.⁩
- ⁧revoke بر همهٔ revisionهای انتقالی مقدم است.⁩

⁧lease مجوز حداکثر ۱۵ دقیقه و دارای epoch، node، role، revision و زمان انقضای امضاشده باشد. بارگذاری snapshot یا restart آن را تمدید نکند. restart یا ساعت نامطمئن، پذیرش محافظت‌شده را تا دریافت lease تازه متوقف کند.⁩

⁧در restore، Controller با حالت recovery-disabled شروع شود؛ پیش از صدور اعتبار مصرف تازه، grantهای قبلی fence/منقضی و مصرف reconcile شوند.⁩

⁧رفتار خرابی:⁩

| ⁧خرابی⁩ | ⁧نتیجه⁩ |
|---|---|
| ⁧Exit قطع⁩ | ⁧دامنهٔ منتخب `⁦SERVFAIL⁩`؛ دامنهٔ عادی از upstream مستقل ادامه می‌یابد⁩ |
| ⁧Controller قطع⁩ | ⁧ادامه در محدودهٔ lease و اعتبار مصرف موجود؛ پس از انقضا پذیرش مربوط رد می‌شود⁩ |
| ⁧یک Relay خراب⁩ | ⁧پاسخ‌های تازه می‌توانند Relay سالم بگیرند؛ اتصال موجود مهاجرت نمی‌کند⁩ |
| ⁧یک Exit خراب⁩ | ⁧انتخاب Exit بعدی فقط برای جریان تازه؛ بدون replay دادهٔ پذیرفته‌شده⁩ |
| ⁧خطای DB/ledger⁩ | ⁧سهمیهٔ نامعلوم به مصرف نامحدود تبدیل نشود⁩ |

⁧برای drain تک‌Relay: در `⁦t0⁩` تبلیغ IP در پاسخ منتخب متوقف و پاسخ تازه `⁦SERVFAIL⁩` شود؛ تا ۳۵ ثانیه اتصال‌های مجاز مبتنی بر cache پذیرفته شوند؛ سپس پذیرش تازه متوقف و حداکثر تا `⁦t0+155s⁩` جریان‌ها drain شوند. revoke، انقضا و سهمیه زودتر اعمال می‌شوند. این حالت قطعی برنامه‌ریزی‌شده دارد.⁩

**⁧۱۰. ظرفیت سه سرور و پیشنهاد استقرار⁩**

⁧موجودی خواندنی در `⁦2026-12-12T13:48Z⁩`، با SSH و host-key verification:⁩

| ⁧میزبان⁩ | ⁧CPU⁩ | ⁧RAM کل / قابل‌استفاده⁩ | ⁧فضای آزاد ریشه⁩ | ⁧ارزیابی⁩ |
|---|---:|---:|---:|---|
| ⁧`⁦ubuntutest1⁩`⁩ | ⁧۴ vCPU⁩ | ⁧حدود ۳٫۸۲ / ۳٫۲۱ GiB⁩ | **⁧۰٫۶۷ GiB⁩** | ⁧برای نگهداری artifact، state و log فعلاً محدود⁩ |
| ⁧`⁦ubuntutest2⁩`⁩ | ⁧۴ vCPU⁩ | ⁧حدود ۳٫۸۲ / ۳٫۳۱ GiB⁩ | **⁧۸۵٫۴۱ GiB⁩** | ⁧گزینهٔ مناسب‌تر Relay اولیه⁩ |
| ⁧`⁦sweden⁩`⁩ | ⁧۲ vCPU⁩ | ⁧حدود ۱٫۸۶ / ۱٫۳۴ GiB⁩ | **⁧۵۴٫۰۴ GiB⁩** | ⁧منابع اولیهٔ مناسب آزمایش MVP؛ بدون شاهد ظرفیت بار⁩ |

⁧هر سه Ubuntu `⁦24.04.5⁩` و `⁦x86_64⁩` هستند؛ سرور native `⁦arm64⁩` در این سه میزبان نداریم.⁩

⁧در snapshot، listenerهای اصلی SSH و DNS loopback بودند. این مشاهده، دسترسی عمومی UDP/TCP 53، TCP 853 یا 443، NAT، firewall بیرونی یا قابلیت استفادهٔ Production را ثابت نمی‌کند. `⁦systemd-resolved⁩` روی loopback پورت 53 فعال است؛ bind باید روی IP مشخص انجام شود.⁩

⁧توپولوژی پیشنهادی:⁩

```text
ubuntutest2 → Relay اصلی + Controller در process مستقل
sweden      → Exit اولیه
ubuntutest1 → Relay دوم پس از رفع محدودیت دیسک و preflight مستقل
```

⁧از شواهد موجود پروژه، دو ایران AS42337/Respina و upstream مشترک دارند؛ **این دو، افزونگی مستقل ISP یا سایت محسوب نمی‌شوند**. دو Relay می‌توانند خرابی process/host را پوشش دهند، اما خرابی مسیر مشترک را نه. یک Exit سوئد نیز نقطهٔ شکست مشترک باقی می‌ماند.⁩

⁧برای مرحلهٔ اول، یک Relay فعال توصیه می‌شود. فعال‌سازی هم‌زمان هر دو Relay به هماهنگی binding، policy و سهمیه نیاز دارد. Round-robin DNS به‌تنهایی failover تضمین‌شده نیست.⁩

⁧پهنای‌باند قابل تضمین، CPU credit سوئد، هزینهٔ egress، دسترسی سرویس‌ها از IP خروجی و تعداد کاربران **NOT VERIFIED** هستند. هیچ benchmark شبکه، نصب یا تغییر سرویسی انجام نشد.⁩

**⁧۱۱. حسابداری، برنامهٔ تست و معیارهای پذیرش⁩**

⁧نقطهٔ اصلی شمارش مصرف، **مرز Client↔Relay** باشد. شمارندهٔ Exit برای عملیات است و با Relay جمع نمی‌شود.⁩

- ⁧شمار query DNS از بایت حمل‌شده جداست.⁩
- ⁧ترافیک مستقیم وب یا بازی از DNS قابل اندازه‌گیری نیست.⁩
- ⁧بایت‌های TLS حمل‌شده قابل شمارش‌اند؛ محتوای رمز‌شده خوانده نمی‌شود.⁩
- ⁧گزارش‌ها تجمعی و دارای Relay UUID، epoch و sequence باشند؛ تکرار گزارش مصرف را دو برابر نکند.⁩
- ⁧hard quota پیش از forwarding اعتبار رزرو کند.⁩
- ⁧چند Relay فعال، فقط پس از credit leasing مشترک؛ مجموع grantها از اعتبار باقی‌مانده بیشتر نشود.⁩
- ⁧crash ممکن است اعتبار مصرف‌نشده را موقتاً رزرو نگه دارد؛ دقت بی‌نقص تحویل خارجی در قطع برق وعده داده نشود.⁩
- ⁧شمارنده‌های فعلی VPN، RADIUS/RBridge و `⁦client_traffics⁩` در MVP تغییر نکنند.⁩

| ⁧حوزهٔ تست آینده⁩ | ⁧معیار پذیرش⁩ |
|---|---|
| ⁧استقلال build⁩ | ⁧ساخت و تست فقط از source ماژول SmartDNS، بدون پنل/Tunnel/Xray⁩ |
| ⁧استقلال اجرا⁩ | ⁧توقف پنل، Tunnel یا SmartDNS، سرویس نامرتبط را متوقف نکند⁩ |
| ⁧DNS⁩ | ⁧UDP/TCP/DoT و DoH GET/POST، framing، TC fallback و خطاهای معتبر⁩ |
| ⁧سیاست⁩ | ⁧exact/suffix/wildcard، IDNA، تعارض، CNAME و ترتیب متفاوت query/cache⁩ |
| ⁧مسیر واقعی⁩ | ⁧دامنهٔ منتخب از Exit خارج شود؛ دامنهٔ عادی مسیر Relay نگیرد⁩ |
| ⁧TLS⁩ | ⁧گواهی origin حفظ و بایت‌های اولیه بدون تغییر منتقل شوند⁩ |
| ⁧Exit admission⁩ | ⁧mismatch SNI، ECH، نام نامجاز و مقصد خصوصی: **صفر dial به origin⁩** |
| ⁧امنیت Client⁩ | ⁧اتصال مستقیم به IP، header جعلی، binding متعارض و Client لغوشده رد شوند⁩ |
| ⁧Cache⁩ | ⁧عدم افزایش TTL، تفکیک view و نبود پاسخ مجاز پس از revoke⁩ |
| ⁧lifecycle⁩ | ⁧crash در هر مرحلهٔ apply، عدم فعال‌سازی revision قدیمی و rollback صحیح⁩ |
| ⁧سهمیه⁩ | ⁧جریان باز، replay گزارش، restart، قطع Controller و رزرو هم‌زمان⁩ |
| ⁧جریان TCP⁩ | ⁧half-close، backpressure، لغو و EOF پیش از پاسخ کامل⁩ |
| ⁧معماری‌ها⁩ | ⁧اجرای native هر نقش و round-trip واقعی DNS/TCP روی amd64 و arm64⁩ |
| ⁧UI⁩ | ⁧RTL، keyboard، error/loading و رفت‌وبرگشت softnav بدون منابع تکراری⁩ |

⁧تست‌های fuzz برای DNS، ClientHello، config و import لازم‌اند. بررسی dependency/security و race روی Linux به ورودی نهایی وابسته خواهد بود.⁩

⁧هدف اولیهٔ آزمایشگاه می‌تواند ۱۰۰۰ query/s در cache گرم، `⁦p95<10ms⁩` محلی و RSS حداکثر ۲۵۶MiB با cache ۶۴MiB باشد؛ این‌ها **هدف پذیرش پیشنهادی** هستند، نه نتیجهٔ فعلی یا ظرفیت کاربران.⁩

⁧در این مرحله: **test/build/benchmark/scanner همگی NOT RUN**. بازبینی مستقل، شکاف‌های مطرح‌شده را **در سطح طراحی** بسته دانست؛ امنیت runtime و سازگاری کلاینت‌ها هنوز آزموده نشده‌اند.⁩

**⁧۱۲. مراحل توسعه و License⁩**

| ⁧مرحله⁩ | ⁧خروجی قابل تحویل⁩ |
|---|---|
| ⁧P0 — پایهٔ مستقل⁩ | ⁧module، CLI، config/schema/API، migration، PKI و CI مستقل؛ بدون adapter پنل⁩ |
| ⁧P1 — مسیر MVP⁩ | ⁧یک Relay و Exit، چهار transport DNS، قواعد دامنه و TCP/443 با SNI آشکار⁩ |
| ⁧P2 — مدیریت و مصرف⁩ | ⁧Client، revoke جریان باز، سهمیهٔ پایدار، deployment/recovery، آمار و adapter پنل⁩ |
| ⁧P3 — افزونگی⁩ | ⁧Relay دوم، هماهنگی سهمیه و policy، failover جریان‌های تازه و Exit pool⁩ |
| ⁧P4 — پروفایل‌های بیشتر⁩ | ⁧HTTP/80، TCP اختصاصی، بهبود سازگاری RR و کاتالوگ سرویس⁩ |
| ⁧P5 — UDP و بازی⁩ | ⁧نگاشت بدون ابهام یا agent اختیاری، carrier دیتاگرام و پذیرش جداگانهٔ هر بازی⁩ |

**⁧MVP قابل ارائه به کاربر، P0 تا P2 است.** فهرست بازی‌ها، HA کامل و پشتیبانی مرورگرهای دارای ECH در آن ادعا نمی‌شود.⁩

⁧وضعیت License:⁩

| ⁧پروژه/جزء⁩ | ⁧نتیجهٔ استفاده⁩ |
|---|---|
| ⁧[dns-ui LICENSE](https://github.com/Sir-MmD/dns-ui/blob/2a3158daadc24a73cad305d4838ecd2f6ae2edc0/LICENSE)⁩ | ⁧PolyForm Perimeter 1.0.1، دارای Noncompete؛ انتقال کد به محصول SmartDNS پیشنهادی تأیید نمی‌شود⁩ |
| ⁧[doctor-dns LICENSE](https://github.com/mehdi047/doctor-dns/blob/e31bbc959a00d4907988d9d163407180851c2d23/LICENSE)⁩ | ⁧MIT؛ استفاده از بخش دارای منشأ روشن با حفظ notice قابل بررسی است⁩ |
| ⁧config خروجی doctor-dns⁩ | ⁧header به مرجع دیگری بدون grant روشن اشاره دارد؛ کپی مستقیم پیشنهاد نمی‌شود⁩ |
| ⁧BackPack⁩ | ⁧جزء خارجی با AGPL؛ وارد معماری پیشنهادی نمی‌شود⁩ |
| ⁧[HyperDNS LICENSE](https://github.com/IzumiRain/HyperDNS/blob/af7f1496ab8dfd12e98b484f0fb934e3ac28e997/LICENSE)⁩ | ⁧عنوان AGPLv3 ولی متن کوتاه/تغییریافته و تشخیص `⁦NOASSERTION⁩`؛ انتقال مستقیم تا رفع ابهام متوقف بماند⁩ |
| ⁧domain list، Geo، فونت و آیکون⁩ | ⁧مجوز مستقل دارند؛ License ریشه مجوز یکنواخت همهٔ assetها نیست⁩ |
| ⁧VPN-AIO⁩ | ⁧متن GPLv3 دارد؛ مجوز Core و توزیع source/notices باید با آن هماهنگ انتخاب شود⁩ |

⁧پیشنهاد این مرحله، **عدم انتقال source، UI، asset یا dataset سه مرجع** است. کاتالوگ اولیه با منشأ و مجوز روشن تهیه شود؛ عمومی‌بودن مخزن یا جداسازی process به‌تنهایی ابهام حقوقی را رفع نمی‌کند.⁩

⁧بررسی روی working tree فعلی `⁦main⁩` با HEAD برابر `⁦25de975e063b863f33630cfc13dec20d307d0106⁩` انجام شد؛ مقدار فعلی `⁦config/version⁩` این درخت `⁦7.3.5⁩` است و بیانگر نسخهٔ Release یا باینری در حال اجرای `⁦7.4.2⁩` نیست. وضعیت Git ابتدا و انتها همان ۱۵۵۱ مدخل و صفر staged بود؛ hash فایل‌های منتخب نسخه، manifest، workflow و اسناد وضعیت نیز ثابت ماند.⁩

⁧هیچ فایل پروژه، کد، branch، Worktree، Release، سرویس یا تنظیم شبکه تغییر نکرد؛ Commit/Push انجام نشد. `⁦PROGRESS.md⁩` و `⁦HANDOFF.md⁩` به‌دلیل دامنهٔ کاملاً خواندنی به‌روزرسانی نشدند. سند معماری همین پاسخ است؛ کار در گیت تأیید طراحی شما متوقف می‌شود.⁩