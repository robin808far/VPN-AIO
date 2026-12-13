# معماری نهایی SmartDNS در پنل واحد VPN-AIO

تاریخ مبنای تصمیم: 2026-12-12؛ اصلاح مصوب Server/Client و تعیین تکلیف Finalization: 2026-12-13. شناسه: `SD-ADR-001`، **بازنگری ۲؛ قطعی طبق دستور کاربر**. پایهٔ مستقل P0-A پیاده‌سازی شده و پذیرش آن همچنان **PARTIAL** است؛ گیت‌های واقعاً مسدود CI/Scanner و شاهد تکمیلی PID در بند ۲.۵ و [گزارش ماژول](../../smartdns/README.md) تفکیک شده‌اند. P0-B آغاز نشده و data plane DNS هنوز پیاده‌سازی نشده است؛ این تعیین تکلیف مجوز مرحلهٔ بعد نیست.

این سند مرجع جاری طراحی SmartDNS است. [طرح پیشین](archive/2026-12-12-prior-design.md) بدون تغییر حفظ شده و [برنامهٔ P0](p0-plan.md) از این تصمیم پیروی می‌کند. طرح تازه، برنامه یا وضعیت اجرایی Tunnel را تغییر نمی‌دهد. بخش‌های مشترکی که به هماهنگی بعدی نیاز دارند در بند ۱۲ آمده‌اند و اکنون دست‌نخورده‌اند.

## ۱. سابقه و دلیل اصلاح تصمیم

طرح قبلی، پاسخ نهایی نشست `ses_d957eeeb4ffeyFuUc0FBkuIRpe` با پیام `msg_26a98dc8b001ZdoM4cDsGdsu7M` بود؛ فایل معماری یا برنامهٔ P0 مستقلی از آن در مخزن پیدا نشد. نسخهٔ بایتی همان پاسخ در archive موجود است؛ SHA256 برابر `98c30873418a92b6a296e5ba4c59bed1d674e7d629ea9652dda0f58d1a1cfe32` است. تعبیر «هنوز تأیید نشده» داخل archive مربوط به زمان آن پاسخ است؛ کاربر اکنون معماری مستقل Core را تأیید و تصمیم UI زیر را قطعی کرده است.

| تصمیم پیشین | تصمیم جاری و علت |
| --- | --- |
| Core مستقل با Controller، Relay و Exit و adapter اختیاری | حفظ شد؛ استقلال فنی مبنای محصول است |
| اتصال اولیه فقط در mode فعلی `full` | جایگزین شد؛ همان پنل باید در حالت فقط SmartDNS و ترکیب‌های انتخابی کار کند |
| P0 بدون adapter؛ adapter در P2 | اصلاح شد؛ قرارداد adapter، policy ماژول‌ها و طراحی UI در P0 پایه لازم‌اند؛ برش اجرایی ادغام پنل نیز گیت مستقل P0 دارد |
| منوی کلی و یک صفحهٔ SmartDNS | دقیق شد؛ بخش SmartDNS با ده زیرمنو و صفحات انتخاب Relay/Exit در همان فضای اصلی |
| استقلال Core ممکن است با پنل مستقل اشتباه شود | صریح شد؛ Core بدون پنل قابل اجراست، اما تجربهٔ مدیریتی محصول همیشه UI فعلی VPN-AIO است |
| profileهای قدیمی و مدیریت نصب در صفحهٔ ماژول | Core Settings مقصد ثابت lifecycle SmartDNS است؛ نصب‌نبودن نباید بن‌بست منو بسازد |
| یکسان‌گرفتن پلتفرم Server Core با دستگاه مصرف‌کنندهٔ DNS | اصلاح شد؛ Core فقط Linux/amd64 و Linux/arm64 است؛ کلاینت DNS به نصب Core/پنل نیاز ندارد؛ Windows Native از گیت Server حذف شد |
| الزام ضمنی احراز Native هر دو معماری در تحویل فعلی | ARM64 هدف سرور باقی می‌ماند، ولی Native آن فعلاً NOT TESTED / DEFERRED و خارج معیار تحویل جاری است؛ Runner یا سخت‌افزار تهیه نمی‌شود |

قراردادهای DNS، SNI/TLS passthrough، ACL، جلوگیری از SSRF، lease، حسابداری و محدودیت‌های پروتکل در طرح پیشین حفظ می‌شوند؛ این تصمیم آن‌ها را با بازطراحی transport جایگزین نمی‌کند. هیچ کد، UI، installer یا dataset مخازن مرجع منتقل نمی‌شود. ارزیابی License آن‌ها سابقهٔ تحقیق است و در این مرحله دوباره ممیزی نشده است.

## ۲. معماری محصول و پنل واحد

VPN-AIO یک محصول با یک پنل مدیریتی است: login/session، هویت بصری، قالب صفحات، Sidebar، topbar، theme، زبان و تجربهٔ فعلی حفظ می‌شوند. Panel Shell جزء مدیریت مشترک است و نصب آن معادل نصب VPN Core نیست. VPN Core در این مدل گروه قابلیت‌های VPN فعلی است؛ جداکردن تمام daemonهای موجود از process پنل، واقعیت پیاده‌شده محسوب نمی‌شود.

```mermaid
flowchart TB
    U["مدیر"] --> P["همان پنل VPN-AIO؛ Shell و Sidebar فعلی"]
    P --> V["مدیریت VPN Core موجود"]
    P --> T["مدیریت Tunnel Core موجود"]
    P --> B["SmartDNS Adapter / BFF اختیاری"]
    B -->|"API نسخه‌دار؛ UDS یا mTLS"| C["SmartDNS Controller؛ Linux"]
    C --> D[("DB و Migration مستقل SmartDNS")]
    C -->|"Snapshot / Lease / Jobs"| R["Relay service مستقل؛ Linux"]
    C -->|"Snapshot / Lease / Jobs"| E["Exit service مستقل؛ Linux"]
    K["دستگاه DNS Client؛ فقط تنظیم DNS"] -->|"DNS UDP/TCP؛ DoT/DoH طبق قابلیت آینده"| R
    R -->|"حامل داخلی SmartDNS؛ mTLS و HTTP/2 CONNECT"| E
    E --> O["Origin مجاز"]
```

خطی از SmartDNS به Tunnel، FRP یا GOST وجود ندارد. شبکهٔ عادی میزبان، نه Tunnel محصول، مسیر پیش‌فرض ارتباط Relay و Exit است. اتصال اختیاری به مسیر شبکهٔ دیگری در آینده، نیازمند قرارداد جدا و انتخاب صریح است و پیش‌نیاز نصب/اجرا نمی‌شود.

### ۲.۱. Server Platform — دامنهٔ نصب و اجرای Core

تمام نقش‌های SmartDNS Core، یعنی Controller، Relay و Exit و مالک چرخهٔ عمر آن‌ها، فقط روی **Linux/amd64** و **Linux/arm64** نصب و اجرا می‌شوند. مدیریت محصول از همان پنل یکپارچه VPN-AIO انجام می‌شود؛ CLI/API مستقل برای automation، پنل دوم یا نصب پنل روی دستگاه مصرف‌کننده ایجاد نمی‌کند.

| پلتفرم سرور | تصمیم محصول | وضعیت پذیرش جاری |
| --- | --- | --- |
| Linux/amd64 | هدف نصب و اجرای Server Core | تمرکز Native؛ شواهد محدود SQLite/lifecycle/process/systemd موجود طبق گزارش ماژول حفظ می‌شوند؛ ادعای نصب Production یا سازگاری همهٔ توزیع‌ها نیست |
| Linux/arm64 | هدف نصب و اجرای Server Core | **NOT TESTED / DEFERRED**؛ خارج معیار تحویل جاری؛ تهیه/نصب Runner یا سخت‌افزار، رزرو ماشین و اجرای emulation/cross-build برای بستن آن انجام نمی‌شود |
| Windows Server و Windows Native Core | **OUT OF SCOPE / NOT TARGETED** | Native SQLite و Host Lifecycle ویندوز از معیار پذیرش Server Core حذف‌اند؛ نبود C compiler/ACL/backend ویندوز مانع پذیرش محصول نیست و PASS هم اعلام نمی‌شود |
| macOS/Android/iOS/TV به‌عنوان میزبان Core | خارج اهداف Server Core | حضور آن‌ها در Client Platform مجوز نصب Server Core روی آن‌ها نیست |

استقلال Core شامل module/API/config/DB/migration/process/service/build می‌ماند. Windows محل توسعه یا اجرای تست قابل‌حمل می‌تواند باشد؛ چنین شاهدی نه گیت Windows Server می‌سازد و نه سازگاری DNS کلاینت Windows را ثابت می‌کند. هدف Linux/arm64 نیز به‌معنای احراز Native آن نیست. محدودیت libc/distribution، install/boot و مجوز محیط آزمایش طبق شواهد واقعی جدا ثبت می‌شوند.

### ۲.۲. Client Platform — استفاده از سرویس با تنظیم DNS

هدف سرویس، دستگاهی است که بتوان resolver آن را به DNS سرویس تنظیم کرد: Windows، Linux، macOS، Android، iOS، Smart TV و سایر دستگاه‌های سازگار. **نصب VPN-AIO، SmartDNS Core، VPN client یا agent روی دستگاه مصرف‌کننده لازم نیست.** کلاینت آدرس DNS سرویس را در تنظیمات موجود سیستم/شبکه قرار می‌دهد؛ در صورت پشتیبانی دو طرف از DoT/DoH، hostname/URL و trust لازم نیز بخشی از همان تنظیم DNS است.

ورودی `Client` در مدل Controller، هویت/مجوز مصرف سرویس است؛ process یا binary نصب‌شده روی دستگاه نیست. مدیریت گواهی mTLS بین پنل، Controller، Relay و Exit با احراز هویت مصرف‌کنندهٔ DNS متفاوت است. DNS معمولی UDP/TCP فیلد استانداردی برای username/password یا token اختصاصی محصول ندارد؛ مجوز آن از policy و source binding معتبر سرویس می‌آید. NAT/CGNAT می‌تواند چند دستگاه را به یک IP عمومی تبدیل کند؛ IP به‌تنهایی هویت مستقل هر دستگاه نیست و تغییر IP به‌خودی‌خود مجوز تازه نمی‌دهد. توکن/header یا client certificate فقط برای transport و تنظیم‌گر واقعاً پشتیبان آن قابل استفاده است و نباید شرط پنهان مسیر «فقط تنظیم DNS» شود. توکن DoH نیز هویت اتصال TCP بعدی به origin را ثابت نمی‌کند.

جدول زیر **محدودیت طراحی و روش ثبت آزمون** است؛ هیچ ردیف آن سازگاری اجراشده یا تضمین نسخه‌های همهٔ دستگاه‌ها نیست:

| خانوادهٔ کلاینت | مسیر تنظیم معمول | تفاوت و محدودیتی که در آزمون باید ثبت شود |
| --- | --- | --- |
| Windows | DNS روی adapter یا تنظیم شبکهٔ مدیریت‌شده | نسخه و policy، IPv4/IPv6 و تقدم adapterها؛ DoH سفارشی تابع نسخه/تنظیم provider؛ مرورگر می‌تواند Secure DNS جدا داشته باشد |
| Linux | تنظیم سرویس شبکه/resolver همان توزیع | NetworkManager، systemd-resolved و ابزارهای دیگر رفتار یکسان ندارند؛ DHCP، split DNS، cache و رمزگذاری تابع backend/نسخه‌اند |
| macOS | DNS سرویس شبکه؛ profile مدیریت‌شده در صورت پشتیبانی | تقدم شبکه/VPN موجود، profile و نسخه؛ پشتیبانی DoH/DoT از صرف امکان واردکردن IP نتیجه نمی‌شود |
| Android | DNS شبکهٔ Wi-Fi یا Private DNS در نسخهٔ پشتیبان | رفتار OEM و نسخه، Wi-Fi/دادهٔ همراه؛ Private DNS معمولاً hostname سرویس DoT می‌خواهد، نه IP ساده یا URL دلخواه DoH؛ تنظیم خود برنامه ممکن است جدا باشد |
| iOS/iPadOS | تنظیم DNS شبکهٔ Wi-Fi؛ profile DNS در صورت پشتیبانی | تنظیم Wi-Fi تضمین اعمال روی شبکهٔ همراه نیست؛ profile/MDM، نسخه، encrypted DNS و سرویس‌های privacy باید جدا ثبت شوند |
| Smart TV و دستگاه‌های دیگر | تنظیم DNS دستگاه یا router/DHCP شبکه در صورت امکان | بعضی firmwareها تنظیم دستی یا DNS رمزگذاری‌شده ندارند؛ برنامه ممکن است resolver/IP ثابت داشته باشد؛ scope تنظیم و firmware دقیق لازم است |

تنظیم router/DHCP یک راه اختیاری در شبکهٔ تحت کنترل کاربر است و پذیرش آن باید با همان دستگاه و مسیر انجام شود؛ جای قابلیت ناموجود دستگاه یا مجوز تغییر router واقعی را نمی‌گیرد. چند DNS در تنظیم سیستم لزوماً primary/backup ترتیبی نیستند؛ resolver جایگزین یا Secure DNS مرورگر ممکن است سرویس را دور بزند. cache، split DNS، DNSSEC و پاسخ بازنویسی‌شده، IPv6 و queryهای A/AAAA باید در profile مشخص شوند. صرف تغییر DNS سازگاری همهٔ برنامه‌ها، QUIC/ECH، hardcoded IP یا تمام بازی‌ها را تضمین نمی‌کند. ایدهٔ تاریخی agent برای UDP/بازی در archive الزام محصول نیست و به مسیر بدون نصب این تصمیم افزوده نمی‌شود.

### ۲.۳. معیار آزمون Server و Client

پذیرش **P0-A Server Foundation** فقط دامنهٔ management/lifecycle مستقل Linux را می‌سنجد. Linux/amd64 Native، SQLite/Journal/Recovery، مالکیت process، cancellation/shutdown/cleanup و بررسی‌های امنیت/CI لازم طبق شواهد و موارد باز باقی می‌مانند. Windows Native SQLite/Host Lifecycle با وضعیت **OUT OF SCOPE** کنار می‌روند؛ ARM64 Native **NOT TESTED / DEFERRED** است. حذف گیت Windows یا تعویق ARM، CI اجرا‌نشده، Scanner ناموجود یا PID race پیش از پایان Wait را PASS نمی‌کند. آزمون post-Wait و systemd/دو Receipt فقط همان PASS محدود قبلی‌اند و بدون تغییر مؤثر تکرار نمی‌شوند.

پذیرش **DNS Client Compatibility** در برش data plane مربوط P1/P2، با resolver واقعی و بدون نصب Core روی دستگاه انجام می‌شود؛ وضعیت فعلی تمام آزمون‌های سرویس DNS **NOT RUN / NOT IMPLEMENTED** است. آزمون واحد wire protocol یا ابزار query دستی، به‌تنهایی PASS خانوادهٔ سیستم‌عامل/برنامه نیست. برای هر case نام دستگاه/OS/نسخه/firmware، شبکهٔ Wi-Fi/همراه/router، تنظیم resolver/transport/endpoint، قابلیت اعلام‌شدهٔ server، policy/auth و نتیجهٔ خام ثبت می‌شود.

| آزمون کلاینت آینده | شاهد لازم و حد ادعا |
| --- | --- |
| DNS UDP/TCP | query/response واقعی با resolver سیستم؛ A/AAAA، CNAME/TTL/cache و NXDOMAIN/SERVFAIL؛ framing/TC و fallback از UDP به TCP؛ هر transport و مسیر IPv4/IPv6 موجود جدا |
| DoT/DoH | فقط اگر server و دستگاه/روش تنظیم آن را پشتیبانی و عرضه می‌کنند؛ hostname/URL/bootstrap و اعتبارسنجی TLS، timeout و رفتار fallback؛ DoH wire GET/POST طبق قرارداد، جدا از انتخاب روش توسط OS؛ قابلیت غایب UNSUPPORTED، آزمون غایب NOT RUN |
| مجوز مصرف DNS | source binding معتبر/نامعتبر، expiry/revoke در مرحلهٔ پیاده‌سازی‌شده، تغییر IP و NAT مشترک؛ احراز مجوز برای هر transport عرضه‌شده؛ نبود نصب Core شرط ثابت case است |
| رفتار Resolver و برنامه | اثبات رسیدن query به endpoint سرویس، resolver انتخاب‌شدهٔ سیستم/مرورگر، cache و چند DNS، پاسخ policy و رفتار واقعی برنامه؛ DNS موفق معادل موفقیت همهٔ مقصدها/پروتکل‌ها نیست |

mTLS مدیریت و status سالم P0-A جای این آزمون‌ها را نمی‌گیرند. DoT/DoH یا احراز هویتِ هنوز پیاده‌سازی‌نشده باید unavailable بمانند و با mock یا نصب server binary روی کلاینت قبول نمی‌شوند. این تعریف آزمون، اجرای P1/P2 یا بازکردن listener عمومی را در درخواست حاضر مجاز نمی‌کند.

### ۲.۴. تقدم و اثر بازنگری

این بازنگری برای **دامنهٔ پلتفرم و معیار پذیرش جاری** بر ماتریس‌های تاریخی README، acceptance JSONها و متن archive مقدم است. شواهد Windows و نتایج/عدم اجرای گذشته حذف یا به PASS بازنویسی نمی‌شوند؛ تنها الزام جاری آن‌ها OUT OF SCOPE می‌شود. CI مستقل و امنیت و هر شکاف واقعی Linux/amd64/Lifecycle همچنان باید با شاهد و مالک مشخص تعیین تکلیف شوند؛ P0-A فعلاً PARTIAL باقی می‌ماند. پنل واحد، Core مستقل و نبود وابستگی اجباری VPN/Tunnel/FRP/GOST ثابت‌اند. P0-B و فایل‌های مشترک فقط در حدود مجوز و handoff قبلی پیش می‌روند؛ این اصلاح، آغاز ادغام یا تغییر Tunnel، Release یا Production نیست.

### ۲.۵. تعیین تکلیف گیت‌های Finalization جاری

پذیرش از A1–A4 و ماتریس برنامه، در مسئولیت مستقل A، استخراج می‌شود: استقلال module/API/config/DB/PKI/CLI/build، lifecycle مالکیت‌محور و journal/receipt/unknown fence، artifact و اجرای بومی Linux/amd64، CI مستقل و review/security لازم‌اند. قرارداد UI/capability در P0-A طراحی است؛ wiring پنل و BFF/browser/coexistence در P0-B باقی می‌ماند.

آزمون خاصِ post-kernel-reap/pre-Wait در A3 یا P0-LIFE به‌عنوان شرط خروج جدا تعریف نشده است؛ اصل ضروری، جلوگیری از عمل روی child/target نامرتبط است. fixture موجود PID را پس از done/Wait جایگزین می‌کند و همان PASS محدود معتبر است. آزمون مرزی بدون Fixture قطعی **NOT RUN، تکمیلی و غیرمسدودکننده** می‌ماند؛ نه سلامت آن مرز، نه backend واقعی pidfd/PID یا آسیب‌پذیری آن احراز شده است. هیچ stress/tracer/seam یا آزمون تصادفی برای بستن آن اضافه نمی‌شود.

**دو مانع ضروریِ باقی‌مانده:** CI مستقل Linux/amd64 اجرا نشده و Workflow/source دقیق remote ندارد؛ شواهد Scannerهای مقرر در قرارداد CI موجود نیست. admin/Actions مشاهده‌شده مجوز انتشار یا نتیجهٔ CI نیست و نبود CODEOWNERS به‌تنهایی منع مجوز نیست؛ تحویل روشن مسیر/trigger/runner-isolation نیز احراز نشده است. با منع Commit/Push، انتشار برای اجرای CI انجام نمی‌شود. static CLEAR قبلی محدود و محفوظ است؛ قرارداد CI صریحاً نبود executable/data/config را BLOCKED نگه می‌دارد و استثنای مصوبی یافت نشد. نبود Scanner شاهد آسیب‌پذیری نیست، اما شکاف مدرک الزامی است؛ نصب/دانلود انجام نمی‌شود. بنابراین P0-A **PARTIAL** و پیشنهاد **PASS_SCOPED صادر نمی‌شود**.

DNS UDP/TCP، DoT/DoHِ عرضه‌شده و resolver واقعی دستگاه‌ها طبق بند ۱۳ در P1 پذیرش می‌شوند؛ quota/ledger و مراحل بعد طبق برنامهٔ خود باقی‌اند. [گزارش نهایی](../../smartdns/README.md#p0-a-finalization--2026-12-13) و [شواهد/Hashها](../../smartdns/tests/evidence/p0a-finalization-20261213/acceptance.json) حدود نتایج را نگه می‌دارند. هیچ نتیجهٔ تاریخی، کد محصول یا مرحلهٔ P0-B/P1 در این تعیین تکلیف تغییر/اجرا نشده است.

### ترکیب قابلیت‌های پنل

| انتخاب قابلیت‌ها | بخش‌های عملیاتی قابل نمایش | رفتار لازم |
| --- | --- | --- |
| VPN + Tunnel + SmartDNS | بخش‌های VPN موجود، Tunnel و SmartDNS | هر Core lifecycle مستقل دارد |
| VPN + SmartDNS | VPN و SmartDNS | هیچ نصب، راه‌اندازی یا API عملیاتی Tunnel |
| VPN + Tunnel | VPN و Tunnel | نبود SmartDNS مانع پنل یا دو Core نیست |
| فقط SmartDNS | SmartDNS | همان پنل؛ بدون منو، API عملیاتی، provisioning یا daemon مربوط به VPN/Tunnel |
| فقط VPN | بخش‌های VPN | نبود Tunnel/SmartDNS مانع کار نیست |
| فقط Tunnel | Tunnel | تجربهٔ فعلی Tunnel حفظ می‌شود؛ اجرای تغییر policy آن نیازمند مالک Integration است |
| Tunnel + SmartDNS | Tunnel و SmartDNS | نتیجهٔ استقلال سه ماژول؛ این ترکیب نیز بدون VPN قابل مدل‌سازی است |

Dashboard، Panel Settings، Admin و Core Settings سطوح مشترک مدیریت‌اند؛ نمایش آن‌ها تابع مجوز است. Logout یک action مشترک است. Dashboard در فقط SmartDNS، سلامت میزبان و SmartDNS را نشان می‌دهد؛ کارت Xray/RADIUS، دکمهٔ VPN setup، polling نود VPN و subscription server در آن فعال نمی‌شوند. Core Settings صرفاً کارت قابلیت‌های مجاز/انتخاب‌شده را نشان می‌دهد؛ افزودن Core دیگر انتخاب صریح محصول است، نه اثر جانبی نصب SmartDNS.

## ۳. شواهد معماری فعلی و فاصله تا هدف

مبنای تشخیص، **working tree فعال Tunnel** در `C:/Users/mef/Documents/OpenCode Projects/VPN-AIO` با HEAD=`25de975e063b863f33630cfc13dec20d307d0106` است. Worktree اختصاصی این سند از همان commit ساخته شده ولی تغییرات uncommitted Tunnel را کپی نکرده است؛ پس خط‌های زیر به منبع فعال خوانده‌شده تعلق دارند، نه الزاماً نسخهٔ committed داخل Worktree طراحی. هدف Integration بعدی باید دوباره با source روز تطبیق داده شود.

| شاهد خوانده‌شده | واقعیت مشاهده‌شده | اثر طراحی |
| --- | --- | --- |
| `go.mod:1` | Go `1.26.2`، Gin `1.12.0`، GORM `1.31.1`، SQLite driver `1.6.0` | حفظ لایهٔ Controller → Service؛ نسخه‌ها اعلام‌شده‌اند، نه اثبات runtime نصب‌شده |
| `web/assets/vue/vue.min.js:2` و `web/assets/ant-design-vue/antd.min.css:3` | Vue `2.7.16` و header CSS آنت `1.7.8` | Go templates، Options API، `[[ ]]`؛ نسخهٔ bundle JS آنت مستقلاً احراز نشده |
| `web/html/common/page.html:269` | Shell مشترک، `a-sidebar`، topbar و `bo-content` | SmartDNS همین قالب را مصرف می‌کند؛ iframe، SPA یا login دوم ندارد |
| `web/assets/css/tokens.css:28` و `page.html:64` | tokenهای مشترک، سه theme، Nunito و Vazirmatn | هیچ palette، فونت یا design system موازی |
| `web/html/component/aSidebar.html:101` و `:115` | Core Settings با `not tunnel_only`؛ Tunnel با permission نمایش داده می‌شود | الگوی route/permission مفید است؛ شرط نمایش Tunnel مستقیماً برای SmartDNS کپی نمی‌شود |
| `web/html/core.html:116` | کارت Tunnel جدا از VPN provisioning و کارت artifact | metadata ماژول مستقل؛ کد artifact/FRP/GOST آن تغییر یا بازاستفادهٔ وابسته نمی‌شود |
| `web/controller/core.go:30` و `web/service/core_selection.go:9` | endpointهای VPN Core؛ انتخاب legacy واقعاً خالی یعنی همهٔ VPN Coreهای قابل نصب | SmartDNS وارد `provision` عمومی یا empty-selection fallback نمی‌شود |
| `web/controller/tunnel_module.go:13` | route مستقل مدیریت ماژول؛ guard صفحهٔ Tunnel مستقل از artifact است | نمونهٔ تفکیک مدیریت نصب از آماده‌بودن runtime، با policy اختصاصی SmartDNS |
| `config/panel_mode.go:12` | فقط `full` و `tunnel-only`؛ مقدار ناشناخته رد می‌شود | `smartdns-only` اکنون پشتیبانی نشده است |
| `main.go:198`، `:292`، `:358` | `!IsTunnelOnly()` استخراج/مهاجرت VPN و subscription را فعال می‌کند | افزودن صرف enum سوم ممنوع؛ policy صریح قابلیت لازم است |
| `web/web.go:351` و `:742` | شاخهٔ غیر Tunnel-only، initهای VPN و stop عمومی processها را دارد | پنل SmartDNS-only باید هر دو startup و shutdown نامرتبط را مهار کند |
| `web/controller/api.go:40` و `web/web.go:626` | ثبت و ساخت runtime/routeهای Tunnel در مسیر عمومی | فقط مخفی‌کردن Sidebar برای استقلال کافی نیست؛ gating باید پیش از ساخت manager باشد |
| `web/middleware/panel_mode.go:109` | allowlist روش + route برای Tunnel-only؛ سایر modeها از آن عبور می‌کنند | allowlist مستقل SmartDNS و کنترل base path لازم است؛ allow-all برای mode تازه ممنوع |
| `database/panel_mode.go:28` | mode ذخیره‌شده/درخواست با preflight و دادهٔ VPN تطبیق داده می‌شود | حذف/تغییر profile نباید دادهٔ قبلی را پاک یا بازتفسیر کند |
| `util/backup/payload.go:164` و `web/service/recovery_backup.go:513` | enum دوحالتی و سقف ۱۱ بایت؛ `smartdns-only` سیزده بایت است | backup/restore باید هم‌زمان نسخه‌دار شوند؛ صرف افزایش طول کافی نیست |
| `web/assets/js/axios-init.js:1` | فرم پیش‌فرض؛ JSON با Content-Type صریح پشتیبانی می‌شود | API SmartDNS قرارداد JSON صریح دارد و envelope پنل را حفظ می‌کند |

نتیجهٔ ایستا: پنل فعلی مسیر جداشدهٔ `tunnel-only` دارد؛ مسیر فقط SmartDNS با استقلال درخواستی هنوز وجود ندارد. این بررسی هیچ build، test یا اجرای پنل را شامل نشده است.

## ۴. Modular Core Architecture و Dependency Boundaries

پایهٔ SmartDNS اکنون یک Go module مستقل در `smartdns/` دارد: `go.mod/go.sum`، CLI، daemon، API، migration، تست، build و تنظیمات خودش؛ نقش‌های Server فقط Linux بند ۲.۱ هستند و data plane هنوز پیاده‌سازی نشده است. `GOWORK=off` از پوشهٔ ماژول کار می‌کند؛ ساخت نباید به root module، `go.work`، bundleهای Xray یا assetهای پنل نیاز داشته باشد. پنل نیز برای کامپایل به import از `smartdns/internal` یا مدل DB آن متکی نمی‌شود؛ قرارداد HTTP/JSON مرز مشترک است.

| مالک | مسئولیت و محل state | ممنوعیت |
| --- | --- | --- |
| Panel Shell | session، actor، capability policy و تنظیم اتصال Adapter در DB پنل | نگه‌داشتن نسخهٔ دوم ruleها، ledger یا migration SmartDNS |
| SmartDNS Adapter | auth پنل، transport امن، ترجمهٔ DTO/error و نگاشت operation ID | matcher/DNS/Relay/accounting یا تغییر DB Core |
| Controller | desired config، Client/Node، PKI، job، deployment، audit و DB مستقل | import پنل/Tunnel؛ FK یا query میان DBها |
| Relay | DNS، source ACL، ورودی TCP، مصرف در مرز Client و snapshot محلی | استفاده از حسابداری RADIUS/RBridge یا fallback مخفی به خروج محلی |
| Exit | resolve-only، بررسی مستقل policy/SNI/IP و اتصال origin | پذیرش دستور از cookie پنل یا استفاده از FRP/GOST |
| Lifecycle broker محلی | نصب artifact و کنترل unitهای دقیق SmartDNS | shell command دلخواه، کنترل unit/path ماژول دیگر |

مکان‌های **پیشنهادی آینده**: artifact در `/opt/vpn-aio-smartdns/releases/<version>/`، تنظیم در `/etc/vpn-aio-smartdns/`، state نقش‌ها در `/var/lib/vpn-aio-smartdns/<role>/<id>/` و socket در `/run/vpn-aio-smartdns/`. Controller DB فقط در state خودش است؛ Relay و Exit، journal/snapshot محلی مستقل دارند و SQLite مشترک باز نمی‌کنند. مسیرها باید پیش از نصب با مالکیت واقعی و symlinkها بررسی شوند؛ این‌ها مسیر نصب‌شدهٔ فعلی نیستند.

unitها با نام‌های `vpn-aio-smartdns-controller.service`، `vpn-aio-smartdns-relay@<id>.service` و `vpn-aio-smartdns-exit@<id>.service` طراحی می‌شوند. هر نقش process/user/cgroup و budget مستقل دارد. `Requires/PartOf/BindsTo` یا ExecStop مشترک با پنل، VPN یا Tunnel ایجاد نمی‌شود؛ توقف پنل فقط client connectionهای Adapter را می‌بندد. تداوم data plane در قطع Controller همچنان به lease معتبر طرح پایه محدود است و نامحدود وعده داده نمی‌شود.

نصب یا حذف VPN/Tunnel نباید SmartDNS را restart، unlink، migrate یا uninstall کند و عکس آن نیز برقرار است. استقلال کامل همهٔ Coreها **هدف پذیرش آینده** است؛ مدیرهای VPN فعلی بخشی از پنل‌اند و این سند جداشدن اجرایی آن‌ها را محقق معرفی نمی‌کند.

## ۵. اجرای همان پنل در حالت فقط SmartDNS

راهکار منتخب یک policy صریح و نسخه‌دار برای قابلیت‌های پنل است؛ گزینهٔ شرط‌های پراکندهٔ `not tunnel_only` برای سه Core رد می‌شود، چون mode تازه را به رفتار VPN می‌فرستد.

چهار مفهوم جدا نگه داشته می‌شوند: قابلیت مجاز در نصب (`allowed`)، نصب واقعی artifact/اتصال مدیریت‌شده (`installation`)، فعال‌بودن ادغام (`enabled`) و وضعیت مشاهده‌شدهٔ سرویس (`runtime/health`). مجوز actor بعد پنجم است. **مجوز نصب از عضویت در VPN provisioning حاصل نمی‌شود.**

قرارداد آیندهٔ `PanelCapabilities v1` برای هر یک از `vpn/tunnel/smartdns` فیلدهای `allowed/enabled` دارد؛ inventory نصب و health از owner مربوط خوانده می‌شوند. از یک snapshot معتبر policy برای ساخت managerها، startup، shutdown، routeها، navigation، jobها، CLI/control، installer و backup استفاده می‌شود. state نامعتبر fail-closed است؛ cache یا خطای API، قابلیت جدید فعال نمی‌کند. policy در عمر process ثابت است؛ تغییر انتخاب‌ها پس از validation و restart کنترل‌شده اعمال می‌شود.

معنای دقیق: `allowed` اجازهٔ مدیریت/نصب آن قابلیت است، `enabled` اجازهٔ ثبت workspace/API عملیاتی آن در process پنل؛ هیچ‌کدام لزوماً Running بودن Core نیستند. Start/Stop مقدار enabled را عوض نمی‌کند. تغییر enabled با نوشتن policy نسخهٔ بعد و restart خود پنل اعمال می‌شود؛ UI تا readback نسل جدید آن را pending نشان می‌دهد. restart پنل برای این منظور Core مستقل را restart نمی‌کند. نصب shell بدون هیچ Core (`000`) فقط مرحلهٔ bootstrap مجاز برای انتخاب/نصب است، نه profile عملیاتی هفتمِ درخواستی کاربر.

سازگاری: نصب legacy بدون policy جدید همان معنای فعلی `full` را حفظ می‌کند و SmartDNS خودکار نصب/فعال نمی‌شود؛ `tunnel-only` همان رفتار جاری خود را حفظ می‌کند. `smartdns-only` در قرارداد تازه به `vpn=false/tunnel=false/smartdns=true` نگاشت می‌شود. شش انتخاب صریح کاربر و ترکیب Tunnel+SmartDNS از مجموعهٔ قابلیت‌ها تولید می‌شوند؛ برای هر ترکیب enum یا branch جدید پراکنده ساخته نمی‌شود. ثبت نسخه‌دار policy و envelope بازیابی باید با حفظ `panelMode`های قبلی طراحی و تست شود؛ binary قدیمی که policy تازه را نمی‌فهمد مقصد rollback خودکار نیست.

ترتیب bootstrap آینده در SmartDNS-only:

1. خواندن policy معتبر، preflight DB پنل و مسیرها؛ هیچ انتخاب ناشناخته به `full` تبدیل نشود.
2. شروع auth/session، Admin، تنظیمات/TLS خود پنل، قالب‌ها و Dashboard مشترک.
3. ساخت Adapter فقط برای SmartDNS مجاز؛ نبود/توقف Controller باعث خطای startup پنل نشود.
4. ثبت routeهای مشترک و SmartDNS؛ ساخت runtime، enrollment/control، cron و API عملیاتی VPN/Tunnel انجام نشود.
5. Core Settings با کارت SmartDNS در حالت نصب‌نشده نیز باز باشد؛ نصب از مسیر lifecycle مستقل ممکن باشد.
6. shutdown فقط منابعی را آزاد کند که همین پنل ساخته است؛ هیچ `StopAll` یا توقف unit روی Core مستقل اجرا نشود.

در این حالت نباید bundle Xray/VPN استخراج، RADIUS/SSH gateway راه‌اندازی، migration حساب VPN اجرا، `vpnProvisioned` نوشته، resolver سیستم تغییر، Firewall اعمال یا subscription server شروع شود. DB مشترک پنل برای هویت مدیر باقی می‌ماند؛ استفاده از قالب‌های موجود DB، نصب VPN محسوب نمی‌شود و نباید به اثر runtime تبدیل شود. حساب مدیر پنل، وابسته به وجود inbound یا حساب VPN نیست.

## ۶. Sidebar Integration و SmartDNS UI Module

یک ورودی `SmartDNS` در همان Sidebar فعلی، زیرمنوهای زیر را در همان الگوی rail/منوی بازشونده عرضه می‌کند. انتخاب هر مورد فقط `bo-content` را عوض می‌کند؛ topbar، برند و theme همان‌اند. محل فیزیکی rail تابع RTL/LTR موجود است؛ عبارت «فضای سمت راست» به معنای محتوای اصلی است و نباید ترتیب RTL را بشکند. در rail جمع‌شده، انتخاب SmartDNS فهرست ثانویهٔ قابل استفاده با کلیک/کیبورد باز می‌کند؛ hover تنها راه دسترسی نیست.

| زیرمنو | مسیر پیشنهادی نسبت به `base_path` | محتوای اصلی |
| --- | --- | --- |
| Overview | `panel/smartdns` | وضعیت Controller، Relay/Exit، revisionها، خطا و مسیر شروع |
| Relays | `panel/smartdns/relays` | فهرست Relay و ورود به جزئیات سرور انتخابی |
| Exits | `panel/smartdns/exits` | فهرست Exit و ورود به جزئیات سرور انتخابی |
| Clients | `panel/smartdns/clients` | هویت مستقل، source binding، policy، expiry و quota |
| Domains & Rules | `panel/smartdns/domains-rules` | DomainSet، matcher، preview و revision |
| Routing | `panel/smartdns/routing` | Relay→Exit pool، policy و نتیجهٔ انتخاب مسیر |
| DNS Settings | `panel/smartdns/dns-settings` | listener، upstream، cache و view سازگاری |
| Statistics | `panel/smartdns/statistics` | query، مصرف Relay و خطا؛ بدون جمع‌زدن دوبارهٔ Exit |
| Logs | `panel/smartdns/logs` | log/audit صفحه‌بندی‌شده با فیلتر role/node/job |
| Settings | `panel/smartdns/settings` | تنظیمات عمومی SmartDNS، trust و retention؛ لینک Core Settings |

مسیر فرزند Relay/Exit مثل `panel/smartdns/relays/<UUID>` deep link مستقل دارد. parent SmartDNS برای تمام مسیرهای فرزند active می‌ماند؛ Back/Forward و refresh مستقیم باید انتخاب سرور را بازیابی کنند. رشتهٔ URL یا `nodeId` هرگز مجوز نیست.

### نمایش منو و دسترسی

| وضعیت | Sidebar و صفحهٔ عملیاتی | مسیر بازیابی |
| --- | --- | --- |
| ماژول مجاز ولی نصب‌نشده | منوی عملیاتی SmartDNS مخفی؛ GET مستقیم صفحهٔ setup محدود در همان Shell با لینک نصب، API عملیاتی مسدود | Core Settings → SmartDNS → Install |
| نصب‌شده ولی `enabled=false` | منوی عملیاتی مخفی؛ route عملیاتی رد می‌شود | Core Settings برای Enable/Status/Logs/Uninstall |
| نصب‌شده، فعال، سرویس stopped | ورودی با وضعیت Stopped؛ بازدید مدیریت ممکن، هیچ ادعای active/healthy | Start و عیب‌یابی در Core Settings؛ نوشتن config نیازمند Controller قابل دسترسی |
| نصب‌شده، فعال، healthy | نمایش منو و عملیات دارای permission | مسیر عادی |
| unreachable / stale / incompatible / partial update | نمایش وضعیت مشکل برای نصبِ شناخته‌شده؛ آمار آخرین مشاهده با timestamp، نوشتن ناسازگار بسته | Core Settings، job readback و Logs؛ خطای probe معادل uninstall نیست |
| خارج قابلیت نصب یا بدون مجوز actor | هیچ منو و هیچ دسترسی مستقیم نامجاز | خطای طبق قرارداد auth پنل؛ نمایش‌ندادن منو جای backend check نیست |

Enable/Disable ادغام با Start/Stop سرویس متفاوت‌اند. Disable یک عمل صریح lifecycle/policy است؛ صرف بستن صفحه یا پنهان‌شدن منو سرویس را متوقف نمی‌کند. نصب موفق هم اجرای خودکار listener عمومی ایجاد نمی‌کند. پس از نصب/حذف/فعال‌سازی، navigation و cache خصوصی softnav بر اساس snapshot تازه به‌روز می‌شوند؛ صفحهٔ cacheشده مجوز کهنه ایجاد نمی‌کند.

### قواعد اجزای UI

- همان `page/shell_start` و `page/shell_end`، Vue Options API و `[[ ]]`؛ assetهای vendored و ترجمه‌های TOML موجود. هیچ پنل دوم، React/Vue3، iframe، npm build جدید یا login Core در مرورگر ساخته نمی‌شود.
- رنگ و اندازه با tokenهای `--bg/--surface/--text/--accent/--ok/--warn/--error`، `--sp-*` و `--radius-*`؛ فرم، جدول، modal، alert و message از AntDV و اجزای فعلی. فونت فارسی Vazirmatn و لاتین Nunito حفظ می‌شوند. نیازی به تغییر tokenهای مشترک در این مرحله نیست.
- جدول Relay/Exit فیلتر و pagination دارد؛ در عرض موبایل جزئیات به یک ستون تبدیل می‌شود و عمل اصلی قابل دسترس می‌ماند. UI در عرض‌های 360، 768 و 1440 و هر سه theme/fa/en در مرحلهٔ اجرا احراز می‌شود؛ اکنون هیچ screenshot یا browser PASS ادعا نمی‌شود.
- stateهای loading، empty، unavailable، forbidden، stopped، stale، partial، conflict و pending روشن‌اند؛ status فقط با رنگ منتقل نمی‌شود. draft غیرمحرمانه پس از خطا حفظ می‌شود، خطا کنار field و summary قابل focus دارد؛ secret در storage مرورگر یا URL نمی‌رود.
- keyboard/focus، label، `aria-current/expanded/busy` و بازگشت focus modal مشخص باشند. هدف قابل کلیک حداقل 24×24 CSS px، عمل اصلی موبایل ترجیحاً 44px؛ zoom مسدود نشود.
- `beforeDestroy` polling/timer/listener/requestها را جمع می‌کند؛ پاسخ دیرهنگام نباید instance تازه را تغییر دهد. خروج صفحه job سمت سرور را موفق/لغوشده فرض نمی‌کند؛ operation ID در بازگشت readback می‌شود.
- BFF و پاسخ‌های دارای status/config/log خصوصی `Cache-Control: no-store` دارند. HTML قابل prefetch فقط دادهٔ غیرمحرمانهٔ Shell است؛ داده و permission در XHR تازه خوانده می‌شود. cache ناوبری به actor/session generation و policy generation مقید است و در تغییر آن‌ها پاک می‌شود. status از snapshot محدود با `observedAt` خوانده می‌شود؛ بازکردن صفحه fan-out نامحدود به همهٔ nodeها یا اجرای command نسخه نمی‌سازد.

## ۷. Core Settings Integration و چرخهٔ عمر مستقل

کارت SmartDNS در **همان Core Settings** در تمام انتخاب‌های دارای SmartDNS قابل دسترسی است، حتی اگر Core نصب نباشد یا Controller خاموش باشد. metadata مشترک برای نمایش است؛ executor نصب SmartDNS با Core Catalog مربوط به VPN یکی نمی‌شود. کنترل‌های فعلی Tunnel/FRP/GOST و مقدار نسخهٔ آن‌ها در این کار تغییر نمی‌کنند.

| عمل لازم | قرارداد و نتیجهٔ قابل مشاهده |
| --- | --- |
| Install | انتخاب artifact معتبر و scope نقش/host، preflight، stage، verify و ثبت نصب؛ پیش‌فرض listener عمومی و VPN/Tunnel نصب نمی‌شود |
| Start | فقط unitهای نقش انتخابی با config/trust معتبر؛ Running از observation واقعی، نه وجود فایل |
| Stop | drain نقش مشخص و توقف همان unit؛ پنل و دو Core دیگر روشن می‌مانند |
| Restart | Stop/Start همان نقش با timeout و receipt؛ عمل «همهٔ Coreها» نیست |
| Update | نسخه/digest هدف و طرح سازگاری نمایش داده شود؛ تغییر فقط artifact/config/schema مالک SmartDNS |
| Uninstall | preflight وابستگی داخلی SmartDNS و منابع، drain، توقف و حذف artifact/unitهای مالک؛ حفظ داده پیش‌فرض |
| Status | installation، enabled، runtime، control و data health جدا همراه observedAt |
| Version | نسخهٔ پنل، Adapter، Controller API، binary هر نقش و schema مستقل؛ read failure برابر Unknown |
| Logs | log متعلق به نقش/instance؛ سقف بایت/retention، بدون secret؛ آرگومان path دلخواه ممنوع |
| Health Check | liveness/readiness/control جدا؛ data probe فقط نوع صریح دارای timeout/بودجه و مجوز؛ probe کنترل صحت عبور DNS نیست |

عمل روی Controller محلی یا نصب service وقتی آن Controller خاموش است باید از **Lifecycle broker محلی** انجام شود؛ ارسال Stop/Start به API همان process خاموش یک قرارداد قابل اجرا نیست. broker یک CLI/UDS با عملیات typed و allowlist unitهای SmartDNS است، نه shell عمومی یا daemon مدیریتی موازی. برای Controller راه‌دور، کارت اطلاعات و اتصال را نشان می‌دهد؛ نصب/Start/Stop راه‌دور تنها با کانال management از پیش ثبت‌شده و میزبان احرازشده ممکن است. نبود آن کانال خطای `lifecycle_unavailable` است و به اجرای محلی fallback نمی‌شود.

broker می‌تواند binary مدیریتی مستقل `smartdnsctl` با journal محلی باشد؛ process دائمی دوم لازم نیست. broker کنترل‌کنندهٔ unit فقط در scope میزبان احرازشده است؛ UI هیچ argv، environment، path یا unitName آزاد نمی‌فرستد. اجرا با executable ثابت و آرایهٔ argv، بدون shell؛ timeout، سقف خروجی و environment حداقلی و بدون credentialهای نامرتبط لازم است. فایل archive ورودی نیز پیش از extract از نظر path traversal، symlink و سقف بایت/تعداد بررسی می‌شود.

stateهای نصب (`not_installed/staged/installed/updating/removing/error/unknown`)، وضعیت اجرا (`stopped/starting/running/stopping/unknown`)، سازگاری API و health جدا هستند. Update/Uninstall برای یک target هم‌زمان با Install/Start متعارض serialize می‌شوند. response گم‌شده `unknown` است؛ با job/status رفع ابهام می‌شود، نه تکرار خودکار نصب.

**مالکیت منابع:** manifest نصب دقیقاً version/digest، unit، مسیر، UID، instance و فایل‌های ایجادشده را دارد. پورت/آدرس/پروتکل با رزرو و bind واقعی کنترل می‌شود؛ برخورد با 53/853/443، پنل، VPN یا Tunnel رد می‌شود. installer نباید systemd-resolved را خاموش کند، `/etc/resolv.conf` را عوض کند، firewall flush، route/sysctl عمومی، kernel module، package upgrade گسترده یا restart نامرتبط انجام دهد. MVP userspace و bind روی IP مشخص است؛ نیاز شبکهٔ تازه در طرح عملیاتی جدا مطرح می‌شود.

**Uninstall و Delete:** حذف رکورد سرور، حذف نرم‌افزار و purge داده سه عمل متفاوت‌اند. Uninstall عادی داده/کلیدهای لازم بازیابی را با دسترسی محدود حفظ می‌کند؛ purge پیش‌فرض نیست و تصمیم مخرب مستقل می‌خواهد. اگر مالکیت فایل/process نامعلوم، instance فعال یا reference از policy باقی است، حذف متوقف می‌شود. delete رکورد node نیازمند revoke، حذف assignment و receipt توقف است؛ صرف پاک‌شدن DB، توقف remote را ثابت نمی‌کند. نصب external/adopted بدون مالکیت نصب، فقط Disconnect دارد و uninstall کور ندارد.

## ۸. Relay Management UI و Exit Management UI

هر دو بخش list/detail در همان محتوای پنل هستند. انتخاب سرور به صفحهٔ جزئیات همان UUID می‌رود؛ header نام، role، endpoint، version، desired/applied revision، آخرین مشاهده و health را نشان می‌دهد. tabهای جزئیات: Overview، Configuration، Lifecycle، Deployments، Logs و Health. فرم و تأییدهای عملیاتی همان اجزای پنل‌اند.

| مسیر کار | Relay | Exit |
| --- | --- | --- |
| مشاهده/افزودن | نام، endpoint، IP تبلیغ DNS، قابلیت‌ها، trust و روش اتصال | نام، endpoint کنترل/carrier، resolver و قابلیت‌ها |
| نصب | ثبت host/trust، preflight، artifact نقش Relay و receipt مستقل | همان جریان برای نقش Exit؛ هیچ نصب FRP/GOST |
| پیکربندی | DNS listener/upstream/cache، source ACL، limits، Exit assignment | upstream/bootstrap، مقصدهای مجاز، carrier listener، limits |
| اعمال | validation/preview → revision مطلوب → job → receipt هر node | prepare/activate پیش از Relay؛ نتیجهٔ partial صریح |
| توقف/Restart | توقف پاسخ‌های منتخب، drain TTL/flow، سپس همان service | کنارگذاری از انتخاب جریان تازه، drain، سپس همان service |
| Update/Rollback | version/schema سازگار و drain؛ تک Relay قطعی برنامه‌ریزی‌شده دارد | سازگاری peer و revisionها؛ تک Exit قطعی دارد |
| حذف | منع حذف با assignment/flow فعال؛ revoke و receipt توقف | منع حذف با Relay/pool وابسته؛ revoke و receipt توقف |

«Add» ثبت inventory و «Install» اثر روی میزبان است؛ این دو در wizard با preview جدا می‌شوند. روش P0، ثبت role و enrollment از پیش‌نصب‌شده است؛ wizard نصب SSH واقعی در مرحلهٔ بعد عرضه می‌شود و تا آن زمان دکمهٔ اجرا با دلیل unavailable است. تأخیر این wizard الزام نهایی مدیریت کامل Relay/Exit را حذف نمی‌کند.

credential SSH فقط در گیت نصب راه‌دور آینده، با host-key تأییدشده، scope و secret reference سمت سرور مصرف می‌شود؛ در payload وضعیت/HTML/log ذخیره نمی‌شود. آدرس private مدیریت برای target تأییدشده ممکن است لازم باشد؛ با مجوز مقصد data plane یا URL fetch آزاد یکسان نیست.

فرم مشخصات سرور در DB Controller، پیکربندی مطلوب نسخه‌دار و observation از runtime است. برای ویرایش هم‌زمان `If-Match` لازم است؛ conflict draft را حفظ می‌کند. timeout، سرور Offline یا receipt غایب به «نصب/اعمال موفق» تبدیل نمی‌شود. تنها actor مجاز و resource مورد مجوز قابل مدیریت است؛ دسترسی VPN Node یا permission Tunnel مجوز Relay/Exit نیست.

## ۹. API Integration Contract

### مرزها، نسخه و احراز هویت

سه API مجزا هستند: مرورگر → BFF همان origin پنل؛ BFF → Core با `/api/v1`؛ کنترل/دادهٔ داخلی با `/peer/v1`. cookie پنل به Core فرستاده نمی‌شود. token/کلید مدیریتی Core فقط سمت سرور، با scope و trust مستقل نگه‌داری می‌شود. Core هیچ query به DB هویت پنل ندارد. actor برای audit با هویت credential احرازشدهٔ Adapter و namespace منبع ثبت می‌شود؛ header ادعایی مرورگر authority نیست.

این APIها و mTLS مدیریتی/peer، مسیر مصرف DNS دستگاه نیستند. کلاینت DNS بند ۲.۲ فقط resolver را تنظیم می‌کند؛ اعتبار مدیریت پنل/Core روی دستگاه لازم نیست. policy/source binding سرویس باید مجوز DNS و اتصال داده را در مرز مربوط کنترل کند؛ NAT هویت مستقل هر دستگاه و token DoH مجوز خودکار TCP بعدی ایجاد نمی‌کنند. احراز این رفتار به پذیرش data plane بند ۲.۳ وابسته است.

P0 پنل فقط super-admin است؛ delegated access قبل از گیت authorization عرضه نمی‌شود. permissionهای احتمالی جدید فقط append می‌شوند؛ `PermTunnel/node-admin` و داشتن `accessCoreSettings` به‌تنهایی اجازهٔ عملیات root SmartDNS نمی‌دهند. تغییرهای مرورگر به کنترل session زنده، actor/resource، CSRF token و Origin معتبر پیش از تماس با Core نیاز دارند؛ GET هیچ اثر lifecycle ندارد.

| سطح | endpointهای پیشنهادی | پاسخ/قید |
| --- | --- | --- |
| پنل | `GET panel/api/smartdns/status`، `capabilities` | envelope فعلی `success/msg/obj`؛ اتصال غایب state صریح دارد |
| پنل | `GET panel/api/smartdns/relays`، `exits`، `nodes/<id>`، `jobs/<id>` | allowlist route/verb؛ API مرورگر forward-proxy عمومی نیست |
| پنل | `POST panel/api/smartdns/nodes`، `POST nodes/<id>/operations` | JSON صریح؛ نام role/action و target typed، idempotency |
| پنل | `PUT panel/api/smartdns/nodes/<id>`، `PUT nodes/<id>/config`، `POST nodes/<id>/decommission` | ETag/If-Match؛ حذف inventory پس از revoke/receipt، با uninstall یکی نیست |
| پنل | `GET/PUT panel/api/smartdns/config` | ETag و `If-Match`؛ عملیات دارای schema مشخص |
| پنل/ماژول | `GET panel/api/modules/smartdns/status`، `GET jobs/<id>`، `POST operations` | inventory/lifecycle حتی وقتی Controller خاموش است؛ اجرا از broker متعلق |
| Core | `GET /api/v1/status`، `/capabilities` | API major/minor، schema range، node roles و عملیات واقعاً موجود |
| Core | `GET/POST /api/v1/nodes`، `GET /nodes/<id>`، `PUT /nodes/<id>/config` | شناسهٔ UUID با role relay/exit؛ هیچ ID محلی VPN بازاستفاده نمی‌شود |
| Core | `PUT /api/v1/nodes/<id>`، `POST /nodes/<id>/decommission`، `GET /nodes/<id>/status` و `/logs` | actor/resource scope؛ decommission طولانی job با receipt است |
| Core | `POST /api/v1/nodes/<id>/operations`، `GET /jobs/<id>` | start/stop/restart/update/uninstall تنها با executor در دسترس |
| Core | `GET/PUT /api/v1/config`، `POST /deployments`، `GET /deployments/<id>` | desired/applied و receipt جدا؛ rollback revision جدید |
| Core، بعدی | `/clients`، `/domain-sets`، `/rules`، `/policies/preview`، `/usage`، `/audit` | قرارداد پایه حفظ؛ دادهٔ واقعی همگام با P1/P2 عرضه می‌شود |
| Peer | `/peer/v1/enroll`، `/snapshots`، `/leases`، `/receipts`، `/usage`، `/resolve` و CONNECT | identity نقش‌دار، replay/fencing؛ از browser قابل فراخوانی نیست |

همهٔ مسیرهای پنل نسبت به `base_path` نصب‌اند؛ hardcode ریشه و route با slash/method جایگزین نباید policy را دور بزند. مسیرهای فوق قرارداد **طراحی** هستند، نه endpoint حاضر. OpenAPI executable و DTO دقیق در P0 ساخته می‌شوند.

### قرارداد پاسخ و عملیات

- Core از HTTP status واقعی، DTO مستقل و خطای `{code,message,requestId,details}` با details پالایش‌شده استفاده می‌کند؛ BFF آن را به envelope پنل تبدیل می‌کند. پیام upstream یا HTML آن خام به DOM تزریق نمی‌شود. خطای عملیات با HTTP200 موفق‌نما پوشانده نمی‌شود.
- status شامل `installation`, `enabled`, `runtime`, `apiCompatibility`, `health.control`, `health.data`, `observedAt`, `stale`, `versions` و `capabilities` است. نسخهٔ artifact/API/schema و نسخهٔ پنل جدا هستند؛ نبود داده `unknown` است.
- تغییر کند با `202` و `{operationId,targetId,action,state}` پذیرفته می‌شود؛ stateهای `queued/running/succeeded/failed/partial/unknown/cancel_requested/cancelled` معنی صریح دارند. `succeeded` فقط پس از اثر و receipt مورد انتظار، نه ذخیرهٔ فرم است.
- `Idempotency-Key` حداقل ۲۴ ساعت پس از terminal state همراه actor/target/action/body digest نگه‌داری می‌شود؛ کلید یکسان با body دیگر `409`، کلید و body برابر همان operation. pending/unknown تا reconcile حذف نمی‌شود؛ retry ناشناخته با کلید تازه خودکار نیست. retention طولانی‌تر در UI اعلام می‌شود.
- config revision با `ETag/If-Match`؛ پیش‌شرط غایب `428` و revision کهنه `412`. شناسهٔ operation/deployment پایدار است و دریافت آن فقط با scope target ممکن است.
- auth غایب/منقضی مطابق قرارداد پنل رد می‌شود؛ source Core، `401/403`، ورودی `400/422`، target غایب `404`، conflict `409`، قابلیت موجودنشده `501` و unavailable `503/504` را متمایز می‌کند. `501` برای دکمهٔ واقعاً پشتیبانی‌نشده است، نه موفقیت mock.
- درخواست status حداکثر ۵s، config ۱۵s؛ عمل طولانی async است و بودجهٔ هر job جدا ثبت می‌شود. اندازهٔ JSON حداکثر ۱MiB، صفحهٔ فهرست حداکثر ۱۰۰ رکورد و صفحهٔ log حداکثر ۶۴KiB است؛ import بزرگ قرارداد جدا دارد. مقادیر آغازین طراحی‌اند، نه ظرفیت اندازه‌گیری‌شده.
- TLS با اعتبارسنجی نام و CA/pin، یا UDS با owner/mode معتبر؛ HTTP مدیریتی plaintext و `InsecureSkipVerify` مجاز نیست. endpoint از تنظیم ثبت‌شده خوانده می‌شود، نه URL دلخواه هر درخواست؛ redirect دنبال نمی‌شود. اتصال راه‌دور host-bound است و هیچ fallback به localhost ندارد.
- GETها credential یا private key برنمی‌گردانند؛ mTLS/credential سمت سرور و permission فایل/UDS بررسی می‌شود. scope credential مستقل Core حداقل نقش و target لازم را دارد؛ audit از actor namespace می‌آید ولی execution scope از credential و policy معتبر است. خطای caller-side یا revoke پیش از آغاز اثر دوباره ارزیابی می‌شود.

در health پایه، uptime/API/readiness با dataplane DNS/TCP جداست. P0 API `data=not_available` گزارش می‌کند؛ خالی‌بودن counters یا بازبودن socket اثبات سلامت SmartDNS نیست.

## ۱۰. Standalone SmartDNS Deployment

«فقط SmartDNS» در محصول یعنی **Panel Shell فعلی VPN-AIO + Adapter + SmartDNS Core**؛ VPN و Tunnel نصب/فعال نیستند. binary پنل می‌تواند همان خانوادهٔ موجود باشد، ولی policy مانع استخراج و اجرای Coreهای انتخاب‌نشده است. صرف وجود کد یا asset VPN داخل binary، نصب/اجرای آن نیست؛ بستهٔ سبک‌تر احتمالی تصمیم جداست و لازم نیست UI دوم بسازد.

Core همچنین از طریق CLI/API مستقل برای automation قابل مدیریت است؛ این توانایی فنی یک وب‌پنل دوم ایجاد نمی‌کند. در نبود پنل، Controller و نقش‌های اجرایی مستقل طبق lease ادامه می‌دهند. در نبود Core، login، تنظیمات پنل و Core Settings در دسترس می‌مانند.

پیشنهاد استقرار قبلی یک Controller + Relay و یک Exit بود؛ نقش‌ها فقط روی Linux/amd64 یا Linux/arm64 هستند. موجودی تاریخی سرورها و کمبود دیسک ثبت‌شده در archive فقط سابقه است؛ سرورهای Tunnel برای این طرح رزرو یا دستکاری نشده‌اند. شواهد fixture بومی Linux/amd64 طبق گزارش ماژول محفوظ‌اند؛ انتخاب host، نصب واقعی و listener عمومی مجوز جدا می‌خواهند. ARM64 Native طبق بند ۲.۱ DEFERRED است و برای آن Runner/سخت‌افزار تهیه نمی‌شود. این اصلاح هیچ SSH یا inventory تازهٔ سرور انجام نمی‌دهد.

## ۱۱. Upgrade، Rollback و سازگاری

نسخه‌های Panel/Adapter، API، schema Controller، artifact هر نقش و peer protocol مستقل‌اند. capabilities پیش از نمایش عمل خوانده می‌شود؛ major ناسازگار mutation را می‌بندد و status حداقلی/راهنمای upgrade باقی می‌ماند. در P0 فقط API/peer major1 عرضه می‌شود؛ نسخهٔ Core انتخابی باید دقیقاً همان schema range اعلام‌شده را پشتیبانی کند، بدون ادعای سازگاری نامحدود.

Update پیشنهادی: preflight API/schema و مالکیت → تهیهٔ snapshot سازگار SmartDNS → stage artifact معتبر → drain target → migration فقط DB همان نقش → تعویض atomically مسیر نسخه → Start همان unit → readiness و readback version/revision → commit نتیجهٔ job. شکست هر مرحله نتیجهٔ دقیق دارد؛ DB و service transaction واحد نیستند. crash با journal و reconcile همان operation مدیریت می‌شود؛ updater پنل جای Core را خودکار تعویض نمی‌کند.

rollback config یک revision تازه با محتوای نسخهٔ قبلی و highwater بالاتر است. rollback binary فقط اگر schema سازگار باشد انجام می‌شود؛ restore DB به‌صورت کور، epoch، revoke و ledger را عقب نمی‌برد. schema ناسازگار نیازمند بازیابی صریح snapshot در maintenance، fencing grantهای قدیم، epoch جدید و reconcile است؛ تا آن زمان data admission بسته می‌ماند. downgrade پنل نیز باید policy/backup جدید را بفهمد؛ binary قدیمی بدون این قرارداد، rollback امن معرفی نمی‌شود.

backup پنل فقط policy/اتصال/هویت مدیریت پنل را پوشش می‌دهد؛ backup کامل SmartDNS نیست. export/import آنلاین، CLI، offline restore و مسیرهای recovery باید همگی نسخهٔ policy و جداسازی DB/PKI/ledger را رعایت کنند؛ اصلاح دو validator مشاهده‌شده شاهد پوشش تمام آن‌ها نیست. bundle بازیابی SmartDNS با version/schema/digest و secret handling مستقل تهیه می‌شود؛ restore پنل به‌تنهایی Core یا trust آن را برنمی‌گرداند.

فقط artifactهای SmartDNS با digest/signature معتبر و منشأ معلوم قابل نصب‌اند. CI مستقل لازم است، اما tag/Release اکنون ایجاد نمی‌شود. قراردادهای `build.sh` با `git describe --tags`، changelog همهٔ tagها و updater مبتنی بر `releases/latest` ممکن است با انتشار SmartDNS در مخزن واحد تداخل کنند؛ اصلاحشان تغییر مشترک جدا می‌خواهد. نسخه/Release VPN/Tunnel و pinهای FRP/GOST در این مرحله و با Update SmartDNS تغییر نمی‌کنند.

## ۱۲. نقاط Integration آینده و گیت فایل‌های مشترک

این جدول **پیشنهاد وابستگی** است؛ مجوز ویرایش هیچ‌کدام از فایل‌ها نیست. شروع پیاده‌سازی مستقل P0 نیز مجوز ادغام روی source فعال Tunnel نمی‌شود. برای هر فایل مشترک باید owner یکتا، base HEAD و hash source جاری، diff محدود و checkهای همان تغییر تحویل شود. اگر هنوز منع تغییر مشترک برقرار است، برش مربوط **BLOCKED** می‌ماند.

| سطح و فایل‌های مرتبط فعلی | تغییر لازم در آینده | مالک پیشنهادی |
| --- | --- | --- |
| `config/panel_mode.go`، `database/panel_mode.go`، `web/service/panel_mode.go` | policy قابلیت نسخه‌دار و نگاشت legacy؛ immutable/fail-closed | Integrator پنل |
| `main.go`، `web/web.go`، CLI/control | gating پیش از extract/init/start/stop/cron/runtime؛ فقط منابع خود | Integrator پنل با ownerهای Core |
| `web/controller/xui.go`، `api.go`، `web/middleware/panel_mode.go` و `compression.go` | routeهای مشترک/SmartDNS و allowlist دقیق؛ بدون بازکردن API VPN/Tunnel | Integrator پنل |
| `database/model/permission.go`، `web/controller/permission.go`، `index.go`، session و Admin | نمایش و auth مستقل، landing سالم، append permission در صورت نیاز؛ session فعلی حفظ | Integrator auth |
| `web/html/component/aSidebar.html`، `common/page.html`، `core.html`، `index.html` | ورودی SmartDNS، Core Settings در فقط SmartDNS، حذف کارت/polling نامرتبط؛ حفظ templateهای Tunnel | Integrator UI |
| `web/assets/js/softnav.js`، `axios-init.js`، TOMLها | deep link/cache/navigation و JSON موجود بررسی؛ تغییر فقط اگر check شکاف واقعی نشان داد | Integrator UI |
| `install.sh`، `deploy.sh`، menu و uninstall پنل | انتخاب Coreها، shell بدون VPN، targetهای مستقل، عدم حذف SmartDNS با حذف VPN | Integrator نصب |
| `database/db.go`، backup/recovery، `util/backup/payload.go` | policy/schema migration افزایشی، رفع enum/۱۱بایت، backup مستقل Core و منع احیای trust | Integrator داده |
| build/CI/release/updater مشترک | استقلال module/artifact و جداسازی کانال نسخه | Integrator انتشار، بعد از مجوز جدا |

فایل‌های جدید پیشنهادی Adapter: `web/controller/smartdns.go`، `web/controller/smartdns_module.go`، `web/service/smartdns_client.go`، `web/service/smartdns_lifecycle.go`، `web/html/smartdns.html` و `web/assets/js/smartdns.js`. این نام‌ها نقشهٔ آینده‌اند و اکنون ایجاد نشده‌اند. منطق دامنه فقط در `smartdns/internal/*` می‌ماند.

اسناد مشترک `docs/plans/product-requirements-acceptance-20261208.md` و طرح‌های Tunnel هنوز profile/menu تاریخی خود را دارند: در آن‌ها Core Settings برای full و نصب در صفحهٔ ماژول برای حالت‌های only تعریف شده است. هماهنگ‌سازی این متن‌ها با مدل قابلیت‌ها و Core Settings جدید، **خارج دامنه و انجام‌نشده** است؛ سابقهٔ Tunnel حذف یا اصلاح نشده. این سند تصمیم تازهٔ SmartDNS را ثبت می‌کند و به‌تنهایی معیارهای جاری Tunnel را تغییر نمی‌دهد.

## ۱۳. دامنهٔ P0 و مراحل بعدی UI

P0 اکنون دو برش وابسته دارد: **P0-A پایهٔ مستقل SmartDNS** شامل module/config/DB/migration/CLI/API/PKI/lifecycle/قرارداد UI؛ **P0-B ادغام واقعی پایه در همان پنل** شامل capability policy، BFF، Core Settings و Overview/Relay/Exit پایه. P0-B به گیت تغییر فایل مشترک وابسته است؛ تکمیل P0-A به معنی تکمیل P0 یا پشتیبانی اجرایی SmartDNS-only نیست.

P0 listener عمومی DNS/Relay یا ترافیک واقعی origin ندارد؛ capabilities این محدودیت را بیان می‌کند. تمام ده زیرمنو طراحی نهایی دارند؛ در P0-B فقط سطوح واقعاً متصل نمایش عملیاتی می‌گیرند و بخش‌های بعدی وضعیت «در این نسخه آماده نیست» دارند، نه آمار یا موفقیت ساختگی.

| مرحله | خروجی |
| --- | --- |
| P0-A | پایهٔ مستقل، قرارداد و اجرای management/lifecycle محلی؛ بدون کد پنل مشترک |
| P0-B | همان Shell، انتخاب قابلیت‌ها، Adapter، Core Settings، Overview و ثبت/جزئیات Relay/Exit؛ احراز فقط SmartDNS |
| P1 | DNS UDP/TCP/DoT/DoH و TCP/443 SNI، preview/apply واقعی؛ Domains & Rules، Routing و DNS Settings متصل |
| P2 | Clients، revoke/quota/ledger، recovery، Statistics/Logs واقعی و wizard نصب راه‌دور امن Relay/Exit |
| P3 | Relay دوم و Exit pool، هماهنگی policy/credit و failover جریان تازه |
| P4 | HTTP/80 و profileهای TCP/سازگاری بیشتر |
| P5 | UDP/بازی با نگاشت مقصد بدون ابهام و پذیرش مستقل |

MVP قابل ارائه همچنان P0 تا P2 با شواهد واقعی است. قابلیت QUIC/ECH یا اجرای همهٔ بازی‌ها از نام UI نتیجه نمی‌شود. P0-A طبق مجوز بعدی پیاده‌سازی شده ولی PARTIAL است؛ P0-B آغاز نشده و پذیرش کلاینت DNS متعلق به data plane پیاده‌سازی‌نشده است. این درخواست فقط بازنگری مصوب Server/Client و معیارهای آزمون را ثبت می‌کند؛ مرحلهٔ اجرایی تازه، نصب یا ادغام پنل آغاز نمی‌شود.
