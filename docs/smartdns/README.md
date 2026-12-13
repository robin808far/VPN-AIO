# طراحی و پذیرش مستقل SmartDNS P0-A

تاریخ مبنای طراحی: 2026-12-12؛ اصلاح مصوب Server/Client: 2026-12-13، تصمیم محصول `SD-ADR-001` **بازنگری ۲**. وضعیت **DESIGN ONLY** مربوط به تحویل تاریخی این پوشه است؛ مجوزهای بعدی کاربر اجرای مستقل P0-A را در `smartdns/` آغاز کردند. مرجع وضعیت اجرایی، [گزارش پذیرش ماژول](../../smartdns/README.md) است. P0-B، ادغام پنل، فایل‌های مشترک و نصب Production همچنان خارج از محدوده‌اند.

پذیرش اجرایی SQLite/Artifact/ProcessManager و Host Lifecycle و systemd موقت با دو Receipt/cleanup در fixture خصوصی **Linux/amd64: PASS محدودِ قبلی** محفوظ است؛ **P0-A: PARTIAL و بدون پیشنهاد PASS_SCOPED** می‌ماند. تعیین تکلیف جاری فقط **CI مستقل و شواهد Scanner مقرر در قرارداد CI** را مسدودکننده می‌داند. pre-Wait PID آزمون تکمیلی **NOT RUN** است؛ Fixture قطعی ندارد و PASS هم نیست. Windows Native **OUT OF SCOPE**؛ ARM64 Native **NOT TESTED / DEFERRED** و خارج تحویل جاری، بدون تهیهٔ Runner/سخت‌افزار است. [گزارش جاری](../../smartdns/README.md#p0-a-finalization--2026-12-13) و [شواهد نهایی](../../smartdns/tests/evidence/p0a-finalization-20261213/acceptance.json) تطبیق تازهٔ ۵۸۰ فایل، ۴۱ ورودی Go، ۳۲ رکورد فرمان و پنج آرشیو را ثبت می‌کنند؛ هیچ test/build/Scanner محصول تکرار نشده و [شواهد قبلی](../../smartdns/tests/evidence/p0a-gaps-20261213/acceptance-final.json) تغییر نکرده‌اند.

Server Core فقط **Linux/amd64 و Linux/arm64** است. Client Platform شامل Windows، Linux، macOS، Android، iOS، Smart TV و هر دستگاه دارای تنظیم DNS است؛ نصب VPN-AIO یا SmartDNS Core روی کلاینت لازم نیست و کلاینت فقط آدرس DNS سرویس را تنظیم می‌کند. مدیریت محصول همان پنل واحد VPN-AIO است، Core مستقل می‌ماند و VPN/Tunnel/FRP/GOST پیش‌نیاز نیستند.

[بند ۲ معماری](architecture.md#۲-معماری-محصول-و-پنل-واحد) تفاوت تنظیم DNS و محدودیت‌های OS/نسخه/firmware، NAT، router/DHCP، مرورگر و encrypted DNS را ثبت می‌کند. پذیرش resolver واقعی، DNS UDP/TCP و DoT/DoH در صورت عرضه/پشتیبانی، auth/source binding و بدون نصب Core متعلق به **P1** است؛ اکنون **NOT RUN / NOT IMPLEMENTED**. قابلیت‌های مصرف مراحل بعد طبق برنامهٔ خود باقی‌اند. این تعیین تکلیف مجوز شروع P0-B یا P1/P2 نیست.

## اسناد و تقدم آن‌ها

| سند | کاربرد |
| --- | --- |
| [architecture.md](architecture.md) | معماری جاری محصول/Core/پنل، UI، API، lifecycle، سازگاری و مرز فایل مشترک |
| [p0-plan.md](p0-plan.md) | برنامهٔ مصوب اولیه، همراه تقدم مجوز جاری P0-A بر وضعیت تاریخی طراحی |
| [archive/2026-12-12-prior-design.md](archive/2026-12-12-prior-design.md) | متن بایتی طرح قبلی از نشست SmartDNS1، با وضعیت و زمان تاریخی خودش؛ دستور اجرا نیست |
| [SHA256SUMS](SHA256SUMS) | manifest تاریخی تحویل طراحی؛ بایت‌های آن حفظ‌اند؛ manifest جاریِ تغییرات در سطر بعد است |
| [Manifest بازنگری Server/Client](../../smartdns/SHA256SUMS.server-client-20261213) | فقط اسناد/شواهد افزوده یا اصلاح‌شدهٔ همین بازنگری؛ hash تمام ورودی‌ها پس از نوشتن احراز می‌شود |
| [Manifest نهایی تعیین تکلیف](../../smartdns/SHA256SUMS.finalization-20261213) | دلتای همین finalization؛ Manifestهای قبلی بدون تغییر سابقه می‌مانند؛ شامل Hash شواهد و اسناد جاری |
| [گزارش اجرایی Core](../../smartdns/README.md) | ماتریس پذیرش، محیط‌ها، آزمون‌های اجراشده و محدودیت‌های واقعی P0-A |

طرح قبلی در فایل پروژه وجود نداشت؛ از پیام `msg_26a98dc8b001ZdoM4cDsGdsu7M` در نشست `ses_d957eeeb4ffeyFuUc0FBkuIRpe` بازیابی شد. archive دقیقاً 45160 بایت و SHA256 آن `98c30873418a92b6a296e5ba4c59bed1d674e7d629ea9652dda0f58d1a1cfe32` است. جدول اصلاح تصمیم در بند ۱ معماری، full-only و تعویق adapter به P2 را با دلیل تصمیم جدید جایگزین می‌کند؛ بازنگری ۲ نیز دامنهٔ Server/Client و تعویق ARM را روشن می‌کند. archive و acceptanceهای قبلی سابقه‌اند و بدون تغییر حفظ می‌شوند؛ معیار جاری معماری بر الزام Windows/ARM تاریخی مقدم است.

## معماری و مسیر اجرای منتخب

**همان Panel Shell فعلی VPN-AIO → SmartDNS Adapter اختیاری → API1 مستقل Controller → Relay/Exit مستقل.** این مسیر، معماری محصول نهایی است. Core مستقل در `smartdns/` با DB/migration/config/process/build و `GOWORK=off` پیاده شده؛ Adapter و ادغام پنل P0-B هنوز آغاز نشده‌اند. وابستگی اجباری VPN/Tunnel/FRP/GOST یا UI/login دوم ایجاد نشده است.

یک بخش SmartDNS با ده زیرمنوی Overview، Relays، Exits، Clients، Domains & Rules، Routing، DNS Settings، Statistics، Logs و Settings در همان Sidebar طراحی شد. جزئیات هر Relay/Exit در همان فضای اصلی با فرم/جدول/رنگ/فونت و theme فعلی مدیریت می‌شود. نصب/پیکربندی و lifecycle نود، operation ID و receipt مستقل دارد.

Core Settings مقصد Install/Start/Stop/Restart/Update/Uninstall/Status/Version/Logs/Health SmartDNS است؛ حتی با Core نصب‌نشده قابل دسترسی می‌ماند. منوی عملیاتی فقط با نصب شناخته‌شده، enabled و مجوز ظاهر می‌شود؛ stopped/unavailable با برچسب مشکل از healthy جداست. lifecycle از broker مستقل می‌گذرد تا Start به API خاموش وابسته نباشد.

حالت فقط SmartDNS، **همان پنل + Adapter + SmartDNS** و capabilityهای VPN/Tunnel خاموش است. هفت ترکیب غیرخالی قابلیت‌ها با policy صریح مدل می‌شوند؛ شش انتخاب کاربر زیرمجموعهٔ آن‌اند. legacy حفظ می‌شود، مقدار ناشناخته fail-closed است و parser تازه به شاخهٔ full سقوط نمی‌کند. شروط startup/shutdown، route، CLI، installer، Dashboard و recovery باید هم‌زمان همین policy را مصرف کنند.

P0-A شامل پایهٔ مستقل module/API/config/DB/PKI/CLI/lifecycle/CI و قرارداد UI است. P0-B شامل ادغام واقعی BFF، policy، Core Settings و Overview/Relay/Exit پایه در همان پنل است و تا رفع گیت فایل مشترک مسدود می‌ماند. P1 مسیر DNS/TCP واقعی و P2 مصرف/recovery/wizard نصب remote را تکمیل می‌کنند. P0 management-only است و data health سبز یا سرویس DNS عملیاتی ادعا نمی‌کند.

## محل کار و مرز Tunnel

| موضوع | مشاهده |
| --- | --- |
| Worktree طراحی SmartDNS | `C:/Users/mef/.local/share/opencode/worktree/e0bdca/smartdns-unified-design-20261212` |
| branch طراحی | `design/smartdns-unified-panel-20261212`؛ HEAD=`25de975e063b863f33630cfc13dec20d307d0106`؛ بدون commit تازه |
| مبنای سورس بررسی‌شده | working tree فعال اصلی با همان HEAD؛ تغییرهای uncommitted Tunnel به Worktree طراحی وارد نشدند |
| وضعیت آغاز source اصلی، `16:48:50Z` | `main`؛ 1551 entry = 95 modified +1456 untracked، صفر staged؛ Worktree مستقل Tunnel در فهرست نبود |
| تغییر هم‌زمان مشاهده‌شده | دو سند اصلی PROGRESS/HANDOFF در حدود `16:49Z` ثبت توقف Tunnel دریافت کردند؛ این تسک هیچ نوشتنی در آن‌ها انجام نداد |
| Worktree تازهٔ Tunnel در ادامه | `C:/Users/mef/.local/share/opencode/worktree/e0bdca/tunnel-independent-20261212`، branch=`tunnel/independent-20261212`، همان HEAD؛ نخستین snapshot این تسک `17:01:32Z`: 194 entry = 2 modified +192 untracked، صفر staged |
| source اصلی در پایان احراز، `17:04:04Z` | main و HEAD/index ثابت؛ همان 95 modified +1456 untracked/صفر staged؛ hash 2452 فایل از 2454 baseline برابر، فقط دو سند ریشه تغییر هم‌زمان ثبت‌شده دارند؛ هیچ فایل اضافه/حذف نشده |
| Tunnel مستقل در پایان احراز، `17:04:05Z` | همان branch/HEAD؛ 195 entry = 2 modified +193 untracked/صفر staged؛ نسبت به نخستین مشاهده، `tunnel/failover/forward.go` تغییر کرد و `build/frp/testdata/frp/client/proxy/early_exit_test.go` اضافه شد؛ این‌ها تغییرهای مسیر کاری مستقل‌اند |

ساخت Worktree و branch SmartDNS تنها تغییر مدیریتی Git این تسک است؛ main/HEAD/index و refs قبلی جابه‌جا نشده‌اند. branch/worktree مستقل Tunnel نیز هم‌زمان از مسیر کاری دیگری ظاهر شد؛ به این تسک منتسب نیست. عملیات این تسک روی تمام sourceهای Tunnel فقط خواندن برای شناخت و ثبت وضعیت بود؛ هیچ test/build/probe/SSH/نصب/تغییر سرویس یا Git commit/push/merge/tag/release روی آن انجام نشد. ادعای «کل محیط Tunnel در این بازه ثابت بود» مطرح نمی‌شود؛ توسعهٔ مستقل آن در جریان است.

هم root `PROGRESS.md/HANDOFF.md` اصلی و هم نسخهٔ تاریخی آن‌ها در Worktree طراحی، اسناد Tunnel هستند؛ طبق منع صریح تغییر اسناد Tunnel و فایل مشترک ویرایش نشدند. فایل progress/handoff جایگزین هم ساخته نشده است. این README نمایه و شواهد تحویل بستهٔ طراحی SmartDNS است، نه صف توسعه یا وضعیت جایگزین Tunnel.

## وابستگی‌های مسدودِ ادغام آینده

بند ۱۲ معماری محل‌های لازم را مشخص می‌کند: `panel_mode`/capability، `main.go` و `web/web.go`، route/middleware/permission/landing، Sidebar/Shell/Core/Dashboard، installer و backup/recovery. فایل‌ها فعلاً تغییر نکرده‌اند. سیاست دوحالتی فعلی و شرط‌های `!IsTunnelOnly()` و سقف ۱۱بایتی recovery در برابر `smartdns-only` سیزده‌بایتی، مانع واقعی‌اند.

هماهنگ‌سازی اسناد مشترک product/Tunnel نیز به‌سبب محدودیت دامنه انجام نشده است. برای ادامه، owner یکتا و handoff snapshot/diff فایل مشترک لازم است؛ شروع مجاز P0-A به‌تنهایی مجوز تغییر آن‌ها یا ورود به Worktree فعال Tunnel نیست.

## حفاظت نسخه‌ها و احراز تاریخی تحویل طراحی

فایل موجودی از اسناد SmartDNS پیدا نشد که بازنویسی شود. archive قبل از اصلاح تصمیم حفظ شد. پیش از اصلاح دوم دو سند تازه، backup بایتی و SHA256 هر دو ثبت شد:

| نسخهٔ پیش از اصلاح | SHA256 |
| --- | --- |
| `architecture.md` | `d3861a18121b75e1e00d7ca07be34bbe21332d43d6bb70735ccefa702ba980ba` |
| `p0-plan.md` | `0790d1eda2fb30ea73fccf3a809dcab84c73222d86d83e843ffb41b22448f168` |

شواهد محلی این تحویل در `C:/Users/mef/AppData/Local/Temp/opencode/smartdns-unified-design-20261212/` قرار دارند: `tunnel-before.json`، snapshot بایتی طرح قبلی، `smartdns-before.json`، `backups/pre-review/manifest.json` و مقایسه‌های hash/Git. backup ریشهٔ PROGRESS طراحی پیش از تشخیص منع نوشته‌شدن تهیه شد، ولی خود فایل هیچ‌گاه ویرایش نشد.

پیش از همین اصلاح نهایی README نیز backup/SHA ثبت شد: `064ae714f09478216ebb1a26d00dd5ff8ea91428ae43a32f262e8b223f315694` در `backups/final-readme/manifest.json`. نسخه‌های قبل از ویرایش حفظ‌اند و SHA نهایی فایل‌ها در `SHA256SUMS` قرار می‌گیرد. هیچ سند موجود خارج از این پوشه ویرایش نشد.

| بررسی انجام‌شده | نتیجه و حد ادعا |
| --- | --- |
| بازیابی طرح و archive | برابری بایتی با متن بازیابی‌شده، 45160B و SHA فوق احراز شد |
| معماری مستقل | معمار `ses_d94d67dcfffe4xl0snWQzz4N3I` مرز policy/lifecycle/management و data plane را بررسی کرد؛ فقط‌خواندنی، بدون اجرای محصول |
| نیازمندی/مرحله‌بندی | reviewer `ses_d94ccf131ffeXhIXT12Pgffe2v`: **PASS ایستا**، بدون یافتهٔ قابل اقدام در architecture/plan/archive؛ Git/hash را مستقلاً احراز نکرد |
| مرز اعتماد | security-auditor `ses_d94ccf11fffesCKS7iqWhBMqkL`: صفر یافتهٔ امنیتی قابل‌اتکا/بدون مانع Important یا Critical برای طراحی؛ هیچ scanner/runtime اجرا نکرد |
| نگارش/لینک | بررسی UTF-8، fenceها، whitespace و هفت لینک محلی پیش از نهایی‌سازی README بدون خطا؛ پس از تثبیت متن و manifest، احراز محدود نهایی تکرار می‌شود |
| حفظ محدوده | tracked diff در Worktree طراحی خالی؛ فایل‌های تازه فقط `docs/smartdns/**`؛ PROGRESS طراحی با hash اولیه `4c7940435129bbae39411fe3307cf74ec35b34d77793a39dc9d3f20899412cd4` برابر، HANDOFF طراحی با HEAD برابر |

یک بررسی کمکی متنی به‌سبب quoting backtick در PowerShell پیش از خواندن همهٔ اسناد متوقف شد؛ با here-string ثابت و بدون تغییر اسناد، همان بررسی محدود اجرا و بدون خطا تمام شد. این خطای ابزار، test محصول نیست. snapshotهای نهایی source در `tunnel-final.json` و `tunnel-independent-final.json` هستند؛ snapshot هم‌زمان، تضمین توقف و ثبات توسعهٔ دیگران نیست.

test/build/browser/scanner محصول **NOT RUN — DESIGN ONLY؛ source/dependency اجرایی تغییر نکرده؛ no practical value**. بازاجرای Tunnel **NOT RUN — صریحاً ممنوع**. احراز اسناد و بازبینی ایستا، صحت runtime یا آمادگی SmartDNS/Tunnel را اثبات نمی‌کنند. مهارت‌های router، writing-plans، using-git-worktrees، UI/UX، design-system، reviewing-security و verification برای محدودهٔ طراحی استفاده شدند؛ مهارت‌های اختصاصی پروژه پس از جابه‌جایی Location موجود نبودند و دوباره فراخوانی نشدند.

**پایان تاریخی طراحی:** پس از آن، شروع و تکمیل مستقل P0-A صریحاً مجاز شد. این مجوز به P0-B تعمیم داده نمی‌شود. گزارش زندهٔ پذیرش در README ماژول است؛ شواهد و نسخه‌های پیشین طراحی حفظ شده‌اند. هیچ فایل `PROGRESS.md` یا `HANDOFF.md` متعلق به Tunnel تغییر نمی‌کند.
