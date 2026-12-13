# SmartDNS Unified Panel P0 Implementation Plan

> **تقدم وضعیت جاری:** این برنامه تحویل طراحی 2026-12-12 را حفظ می‌کند. مجوز صریح بعدی کاربر، تکمیل مستقل P0-A را در همان Worktree/branch فعال کرده است. مرجع نتایج واقعی، [README ماژول](../../smartdns/README.md) است؛ checkboxهای تاریخی زیر شاهد اجرا نیستند. P0-B، فایل‌های مشترک، نصب Production و انتشار همچنان مجاز نیستند. فایل‌های وضعیت Tunnel نیز ممنوع‌اند.
>
> **اصلاح مصوب 2026-12-13:** `SD-ADR-001` بازنگری ۲، بندهای ۲.۱ تا ۲.۴، Server Core را فقط Linux/amd64 و Linux/arm64 و Client را مصرف‌کنندهٔ DNS بدون نصب Core/پنل تعریف می‌کند. Windows Native SQLite/Host Lifecycle از معیار Server حذف‌اند؛ ARM64 Native فعلاً NOT TESTED / DEFERRED است و Runner/سخت‌افزار برای آن تهیه نمی‌شود. این اصلاح هیچ test انجام‌نشده یا کل P0-A را PASS نمی‌کند.
>
> **For agentic workers:** اجرای کارهای مشترک/وابسته از `executing-plans` استفاده می‌کند. هر فایل یک owner دارد؛ والد تنها مالک گزارش پذیرش است و زیرعامل‌ها اسناد وضعیت مشترک را نمی‌نویسند.

**Goal:** پایهٔ مستقل SmartDNS و ادغام management آن در همان پنل VPN-AIO، با قابلیت اجرای SmartDNS-only بدون VPN/Tunnel.

**Architecture:** Core در `smartdns/` با API، DB، migration، CLI و process مستقل است. پنل فقط از BFF و broker چرخهٔ عمر SmartDNS استفاده می‌کند. policy قابلیت‌ها، نصب و runtime از هم جدا هستند؛ منطق DNS/Relay در پنل تکرار نمی‌شود.

**Tech Stack:** شواهد طراحی پنل موجود: Go `1.26.2` در manifest، Gin `1.12.0`، GORM `1.31.1`، SQLite driver `1.6.0`، Vue `2.7.16`، AntDV CSS `1.7.8`، Go templates و TOML. Core طبق `smartdns/go.mod`: ماژول Go مستقل با directive `1.26.2`، HTTP/SQL استاندارد و pin موجود `github.com/mattn/go-sqlite3 v1.14.42` و migration مستقل؛ از root ارث نمی‌برد. این اصلاح dependency یا toolchain را تغییر نمی‌دهد.

**Spec:** [معماری مصوب SD-ADR-001](architecture.md). [طرح پیشین](archive/2026-12-12-prior-design.md) سابقه است، نه دستور اجرا.

**Execution status:** P0-A طبق مجوز بعدی کاربر در حال پذیرش مستقل است؛ نتایج و موانع در README ماژول ثبت می‌شوند. عبارت‌های «آینده/NOT RUN» پایین این سند متعلق به طرح اولیه‌اند. هیچ نتیجهٔ اجرایی از خود برنامه استنباط نمی‌شود؛ P0-B همچنان BLOCKED و آغازنشده است.

## اصلاح معیارهای Server/Client؛ ثبت مرحلهٔ پیشین

این برش فقط اسناد معماری، معیار پذیرش و قرارداد CI را هماهنگ می‌کند. مالک همهٔ ویرایش‌ها و شواهد والد است؛ معمار/بازبین فقط‌خواندنی‌اند. فایل‌های موجود: `docs/smartdns/{architecture,p0-plan,README}.md`، `smartdns/README.md` و `smartdns/build/ci-contract.md`. شواهد قبلی و manifestها دست‌نخورده می‌مانند؛ manifest جدید فقط دلتای همین برش را دارد. `PROGRESS.md/HANDOFF.md` طبق منع قبلی نوشته نمی‌شوند و سند وضعیت جایگزین ساخته نمی‌شود.

- [x] بند Server/Client بازنگری ۲ را با پنل واحد و Core مستقل ثبت و تقدم آن بر گیت‌های تاریخی مشخص کن.
- [x] Windows Server را OUT OF SCOPE و ARM64 را NOT TESTED / DEFERRED ثبت کن؛ وضعیت واقعی Linux/amd64، Lifecycle، PID race، CI و امنیت را با شواهد قبلی حفظ کن.
- [x] ماتریس تنظیم DNS دستگاه‌ها و قرارداد آزمون UDP/TCP، DoT/DoH مشروط، مجوز و resolver واقعی را در مرحلهٔ data plane ثبت کن؛ نصب Core/پنل روی کلاینت شرط آزمون نباشد.
- [x] فقط UTF-8/لینک/ساختار و سازگاری متن، حفظ hash تاریخچه و Git، بازبینی محدود تصمیم و manifest تغییرات را احراز کن؛ test/build/scanner/runtime با ورودی ثابت NOT RUN است. احراز نهایی در شواهد همین بازنگری ثبت می‌شود؛ این علامت، PASS محصول نیست.

| معیار جاری | الزام پذیرش و وضعیت |
| --- | --- |
| Server Linux/amd64 | Native CGO/SQLite و management/lifecycle در fixture مجاز؛ PASSهای محدود قبلی محفوظ و هر شکاف واقعی باز، بدون تعمیم به نصب Production |
| Server Linux/arm64 | هدف محصول؛ **NOT TESTED / DEFERRED** و خارج تحویل جاری؛ هیچ تهیهٔ Runner/سخت‌افزار یا cross-build جایگزین |
| Windows Native SQLite و Host Lifecycle | **OUT OF SCOPE / NOT TARGETED**؛ شرط خروج P0-A نیستند؛ نتایج NOT RUN تاریخی تغییر نمی‌کنند |
| Linux Lifecycle و PID | host/process/systemd دو Receipt/cleanup PASS محدود قبلی؛ pre-Wait race **NOT RUN** باقی می‌ماند و با این اصلاح حل‌شده معرفی نمی‌شود |
| CI و امنیت | CI مستقل اجرا نشده، Scannerها موجود نیستند و NOT RUN؛ مجوز repo/workflow بررسی‌شده، نه اجرای CI؛ static review جای Scanner نیست |
| Client DNS | Windows/Linux/macOS/Android/iOS/Smart TV و دستگاه سازگار، فقط تنظیم DNS؛ آزمون resolver واقعی/UDP/TCP و DoT/DoH طبق قابلیت، auth و تفاوت دستگاه در P1/P2؛ اکنون **NOT RUN / NOT IMPLEMENTED** |

در checkpoint آن اصلاح اسنادی، P0-A هنوز PARTIAL بود؛ گیت CI دقیق منبع و Scannerها بعداً با درخواست صریح کاربر تکمیل شد. وضعیت جاری در بخش پذیرش P0-A پایین‌تر ثبت است. مدیریت نهایی از همان VPN-AIO است و هیچ وابستگی اجباری VPN/Tunnel/FRP/GOST اضافه نمی‌شود. آغاز P0-B یا کارکرد Client/data plane با این چک‌لیست مجاز نمی‌شود.

## پذیرش جاری P0-A پس از CI دقیق منبع — 2026-12-13

**P0-A: PASS_SCOPED.** هر دو Job یعنی `native` و `scanners` روی SHA دقیق شاخه
موفق شدند و checksum آرشیوها، فایل‌های گزارش و manifest کامل Source احراز شد.
حدود پذیرش فقط A1–A4 و مسئولیت‌های پایهٔ مستقل SmartDNS است؛ این نتیجه به معنی
تکمیل کل P0، ادغام پنل یا آماده‌بودن DNS/data plane نیست. مرجع اجرای نهایی، آخرین
Run شاخهٔ `ci/smartdns-p0a-final` و گزارش جاری `PROGRESS.md` است.

| Gate ضروری P0-A | نتیجه |
| --- | --- |
| ماژول مستقل، GOWORK=off، API/config/schema/PKI و build | PASS روی منبع دقیقِ CI |
| SQLite بومی Linux/amd64، migration، journal/recovery و process/artifact lifecycle | PASS؛ ۶۸۰ نتیجهٔ مثبت، پنج SKIP مستند و هیچ شکست، مطابق گزارش Run دقیق |
| `go vet` و ساخت هر دو CLI | PASS روی Linux/amd64 با CGO=1 |
| CI مستقل، Source/نسخه/خروجی/Artifactهای exact-SHA | PASS؛ دو Job کامل و checksumها احراز شده‌اند |
| govulncheck، Semgrep و Gitleaks روی محدودهٔ کامل | PASS طبق policy؛ raw hitها صریح و هر false positive disposition شده است، مورد حل‌نشده باقی نمانده |
| بازبینی مستقل کد و امنیت | PASS محدود؛ یافتهٔ Important/Critical باز گزارش نشده |
| مرز PID post-reap/pre-Wait | تکمیلی **NOT RUN**؛ blocker نیست و ایمنی آن ادعا نمی‌شود |
| Linux/arm64 Native | **NOT TESTED / DEFERRED** |

گزارش‌های تاریخیِ قبل از انتشار در بخش بعد حفظ شده‌اند و وضعیت‌های BLOCKED آن‌ها
برای وضعیت فعلی معتبر نیستند.

## Snapshot تاریخی پیش از انتشار — P0-A PARTIAL — 2026-12-13

**P0-A: PARTIAL؛ پیشنهاد PASS_SCOPED صادر نمی‌شود.** مرجع جزئیات، [گزارش پذیرش ماژول](../../smartdns/README.md#p0-a-finalization--2026-12-13) و [شواهد نهایی](../../smartdns/tests/evidence/p0a-finalization-20261213/acceptance.json) است. معیارها از A1–A4، ماتریس همین برنامه و ADR استخراج شدند؛ وضعیت تاریخی هیچ آزمون به PASS تازه تبدیل نشده است.

| دسته | معیار و تصمیم |
| --- | --- |
| ضروری P0-A | module/build مستقل با GOWORK=off؛ API/config/schema و قرارداد UI/capability؛ SQLite بومی Linux/amd64، migration/commit failure و recovery fence؛ PKI/enrollment نقش‌دار؛ journal/idempotency/receipt، target/child مالکیت‌دار، cancellation/shutdown/cleanup و artifact معتبر؛ CI مستقل؛ بازبینی مستقل کد/امنیت و بسته‌شدن یافته‌های مهم |
| ضروری و هنوز مسدود | CI مستقلِ اجراشده روی source دقیق؛ شواهد govulncheck/Semgrep/Gitleaks طبق قرارداد CI. static review معتبر است ولی الزام صریح missing-tools/data/config=BLOCKED را حذف نمی‌کند؛ استثنای مصوبی یافت نشد |
| تکمیلی و غیرمسدودکننده | آزمون دقیق post-reap/pre-Wait؛ NOT RUN و فاقد Fixture قطعی موجود. post-Wait واقعی، systemd موقت/دو Receipt و cleanup، PASS محدودِ قبلی‌اند؛ تعمیم به همهٔ backendها، نصب/boot یا power loss نمی‌شوند |
| متعلق به P0-B | wiring واقعی پنل، BFF/session/CSRF، capability policy اجرایی، Core Settings، UI/browser و coexistence؛ در این تسک آغاز یا تغییر نمی‌کنند |
| متعلق به P1 | DNS UDP/TCP، DoT/DoH در صورت عرضه و پشتیبانی، resolver واقعی و سازگاری دستگاه بدون نصب Core؛ NOT RUN / NOT IMPLEMENTED |
| مراحل بعد یا خارج تحویل | quota/ledger/recovery و remote wizard طبق P2؛ boot/install عمومی و Production/Release نیازمند دامنهٔ خود؛ ARM64 Native برابر NOT TESTED / DEFERRED؛ Windows Core خارج دامنه |

اصل الزامی P0-LIFE حفاظت از process/target نامرتبط است. کد همان `exec.Cmd/os.Process` ساخته‌شده را نگه می‌دارد؛ Wait سپس انتشار done انجام می‌شود و fixture موجود پس از done، PID را جایگزین می‌کند. روش ویژهٔ گرفتن مرز kernel-reap/pre-Wait در A3 یا خروج A الزام نشده است. بررسی معماری این تفکیک را تأیید کرد؛ NOT RUN همین مرز محفوظ است و نه ضعف اثبات‌شده، نه سلامت همهٔ backendها نتیجه گرفته نمی‌شود. چون Fixture قابل‌اتکایی موجود نیست و آزمون تکمیلی است، tracer، seam، stress یا RED/GREEN تازه طراحی/اجرا نمی‌شود.

CI تازه فقط با GET بررسی شد: admin/push و Actions فعال‌اند، ولی Workflow مستقل محلی/remote، Branch منتشرشدهٔ همین SmartDNS و run متناظر وجود ندارند. نبود CODEOWNERS به‌تنهایی منع مجوز نیست؛ assignment روشن مسیر/trigger و تحویل sandbox/compiler/cache نیز احراز نشده است. انتشار برای اجرای GitHub با منع Commit/Push جاری ناسازگار است؛ CI در همین نقطه BLOCKED/NOT RUN متوقف می‌شود و Workflowهای VPN-AIO دست‌نخورده‌اند. Scannerهای مقرر در PATH و binهای مشخص محلی موجود نیستند؛ inventory بومی قبلی شاهد تاریخی است و ابزار/قواعد/advisory تازه تهیه نمی‌شود.

برنامهٔ همین finalization، مالک والد:

- [x] تطبیق بایت/Hash تمام ۵۸۰ فایل ورودی، Manifestهای تاریخی، branch/HEAD/index و شواهد واقعی؛ حفظ تمام نتایج موفق بدون تکرار محصول.
- [x] استخراج سه دستهٔ معیار؛ بررسی معماری فقط‌خواندنی برای ضرورت PID/CI/Scanner؛ احراز ۳۲ رکورد فرمان، پنج آرشیو و ورودی اجرایی ۴۱ فایل Go.
- [x] بررسی حداقلی موجودی Workflow/مجوزهای CI و ابزارهای امنیت؛ توقف اجرای CI/Scanner در مانع واقعی، بدون نصب یا تغییر زیرساخت.
- [x] گزارش/اسناد ضروری ثبت و مستقل بازبینی شدند؛ احراز اولیهٔ UTF-8، لینک و محدوده PASS است. Hash دلتا و احراز پس از آخرین نوشتن در `scope-final.json` و Manifest نهایی ثبت می‌شود؛ خروج همین تسک PARTIAL است و این checkbox PASS محصول نیست.

## Global Constraints

- یک پنل VPN-AIO با همان برند، Shell، Sidebar، template، theme، فونت، Vue2/AntDV، RTL/LTR و softnav؛ UI مستقل SmartDNS ممنوع.
- Core، API، DB، migration، config و serviceها مستقل؛ build از `smartdns/` با `GOWORK=off` بدون root/Tunnel/Xray.
- Server Core فقط Linux/amd64 و Linux/arm64؛ Windows Server هدف نیست. Native جاری بر Linux/amd64 متمرکز است؛ ARM64 Native DEFERRED و بدون تهیهٔ Runner/سخت‌افزار.
- DNS Client فقط تنظیم DNS می‌کند؛ نصب VPN-AIO، SmartDNS Core، VPN client یا agent روی دستگاه شرط نیست. تفاوت OS/نسخه/firmware و transport طبق بند ۲ معماری ثبت می‌شود.
- هیچ وابستگی اجباری به VPN، Tunnel، FRP یا GOST؛ بدون تغییر منطق FRP/GOST/Failover/Transport/Network یا pin آن‌ها.
- Worktree فعال Tunnel در `C:/Users/mef/Documents/OpenCode Projects/VPN-AIO` فقط خواندنی است؛ code/docs/index/HEAD آن تغییر نمی‌کند و test/build/SSH آن تکرار نمی‌شود.
- هیچ shared-file change تا handoff دقیق owner، base/hash و مجوز Integration؛ ممنوعیت کاربر با تأیید صرف P0-A خودکار برداشته نمی‌شود.
- انتخاب‌های شش‌گانهٔ صریح کاربر و ترکیب Tunnel+SmartDNS در مدل قابلیت‌ها؛ حالت فقط SmartDNS با همان پنل و بدون اثر VPN/Tunnel.
- lifecycle SmartDNS هرگز از `CoreService.StartProvisionChecked`، selection خالی، `vpnProvisioned` یا `RestartAll/StopAll` VPN عبور نمی‌کند.
- auth فعلی پنل حفظ؛ P0 فقط super-admin، scope Core مستقل، CSRF/Origin، secrets فقط سمت سرور؛ permissionهای موجود جابه‌جا نمی‌شوند.
- dependency جدید بدون هماهنگی اضافه نمی‌شود؛ commit/push/merge/tag/release/deploy و هر تغییر host/سرویس/Firewall در این برنامه مجوز ندارند.
- برای هر فایل موجود پیش از ویرایش، کل محتوا خوانده، backup بایتی و SHA256 ثبت شود؛ تغییرهای قبلی محفوظ‌اند.

## Review Focus

1. نصب/خاموشی Core در کنار API unavailable نباید پنل را به VPN bootstrap یا عملیات localhost جایگزین ببرد — آزمون `P0-CAP` و `P0-BFF`.
2. timeout پس از اثر نصب/Stop یا crash، مجوز replay با کلید تازه نیست — آزمون `P0-LIFE` روی journal و همان operation ID.
3. policy/backup تازه روی binary قدیمی یا طول ۱۳بایتی `smartdns-only` نباید به full یا restore ناقص تبدیل شود — آزمون `P0-DATA`.
4. navigation/cache و permission کهنه نباید منوی فعال یا پاسخ API قبلی را برای actor جدید نگه دارد — آزمون `P0-UI` و `P0-AUTH`.
5. uninstall target با role/path/unit نامعتبر یا مالکیت نامعلوم نباید Core دیگر یا دادهٔ کاربر را حذف کند — آزمون `P0-LIFE` و review امنیت.

## ۱. تغییر دامنهٔ P0 نسبت به طرح قبلی

| قبلاً | اکنون |
| --- | --- |
| فقط module/CLI/config/schema/API/migration/PKI/CI و بدون adapter | P0-A همان پایه به‌علاوهٔ قرارداد UI، capability و lifecycle؛ سپس P0-B ادغام management واقعی در همان پنل |
| adapter و تمام UI در P2 | BFF، Core Settings و Overview/Relay/Exit پایه در P0-B؛ data plane، مصرف و wizard SSH طبق P1/P2 |
| ادغام اولیه full-only | احراز SmartDNS-only از شروط خروج P0-B؛ پایهٔ ترکیب‌های انتخابی در policy مشترک |
| نصب در صفحهٔ ماژول می‌توانست با نبود منو بن‌بست بسازد | Core Settings همیشه برای SmartDNS مجاز در دسترس؛ منوی عملیاتی فقط نصب‌شده و enabled |

**گیت ۰:** اجازهٔ صریح کاربر برای شروع P0 لازم است. **گیت مشترک:** اجرای P0-B تا تعیین مالک و مجوز فایل‌های مشترک BLOCKED است. می‌توان P0-A را پس از مجوز خودش مستقل انجام داد؛ تا تکمیل P0-B نباید کل P0 یا SmartDNS-only را PASS اعلام کرد.

## ۲. مالکیت و نقشهٔ فایل‌ها در اجرای آینده

| برش | فایل‌های جدید پیشنهادی | فایل موجود/مشترک لازم |
| --- | --- | --- |
| A1 — قرارداد و module | `smartdns/go.mod`، `go.sum`، `README.md`، `api/openapi.yaml`، `api/peer-protocol.md`، `internal/contract/*` | هیچ فایل root لازم نیست |
| A2 — config/store/identity | `smartdns/internal/{config,store,identity}/*`، `store/migrations/*`، `tests/fixtures/*` | هیچ DB یا migration پنل |
| A3 — daemon/lifecycle | `smartdns/cmd/{smartdnsd,smartdnsctl}/*`، `internal/{controller,lifecycle,telemetry}/*`، `deploy/systemd/*` | بدون installer پنل یا manager Tunnel |
| A4 — build/CI | `smartdns/build/*`، `smartdns/tests/integration/*`، `.github/workflows/smartdns-check.yml` | workflow مستقل پس از assignment؛ release workflow مشترک تغییر نمی‌کند |
| B1 — capability و recovery | helperهای `config/panel_capabilities.go` و `database/panel_capabilities.go` و تست‌های همان بسته‌ها | `config/panel_mode.go`، `database/panel_mode.go`، `web/service/panel_mode.go`، `database/db.go`، `util/backup/payload.go` و recovery validator |
| B2 — BFF/lifecycle/auth | `web/controller/{smartdns,smartdns_module}.go`، `web/service/{smartdns_client,smartdns_lifecycle}.go` و تست‌هایشان | route registration، middleware، session/permission/landing در صورت نیاز اثبات‌شده |
| B3 — پنل | `web/html/smartdns.html`، `web/assets/js/smartdns.js` و runner محدود | Sidebar، common/page، core/index و TOMLها؛ softnav/axios فقط اگر شکاف واقعی دارند |
| B4 — bootstrap/install | helper با مسئولیت مشخص در همان packageهای فعلی | `main.go`، `web/web.go`، CLI/control، `install.sh`، `deploy.sh` و uninstall مالکیت‌محور |

نام‌ها قرارداد برنامه‌اند و فایل کد محسوب نمی‌شوند. اجرای B1–B4 چون روی فایل‌های مشترک به هم وابسته است با یک Integrator انجام می‌شود؛ هیچ زیرعامل هم‌زمان همان فایل را نمی‌نویسد. ممنوعیت تغییر active Tunnel حتی با وجود نسخهٔ قدیمی فایل در Worktree طراحی پابرجاست؛ ادغام از روی baseline کهنه بدون handoff ممنوع است.

## ۳. P0-A — پایهٔ مستقل

### A1: قرارداد API و واحد مستقل build

**Owner:** مهندس Core. **Consumes:** `SD-ADR-001` و طرح پایهٔ حفظ‌شده. **Produces:** module مستقل، schema API1 و قرارداد typed برای node، status و job.

- [ ] ابتدا در `smartdns/tests/integration/independence_test.go` سناریوی `TestBuildWithoutPanelOrTunnel` تعریف شود: source فقط از ماژول، `GOWORK=off`، هیچ import به root/Tunnel و هیچ فایل bundle لازم نباشد.
- [ ] OpenAPI1 قرارداد `GET /api/v1/status`، `/capabilities`، `/nodes`، `/jobs/{id}` و عملیات مدیریت را با status/error، limits و idempotency بند ۹ معماری ثبت کند. APIهای data plane هنوز capability=false هستند.
- [ ] `ModuleStatus` با installation/enabled/runtime/control/data/observedAt/stale/versions مستقل؛ `Node` با UUID/role/endpoint/trustRef و `Operation` با actor/target/action/bodyDigest/state طراحی شوند. مجوز با role یا ID مرورگر استنباط نشود.
- [ ] module و CLI skeleton management-only پس از توافق dependencyهای لازم ساخته شود. هیچ go.work یا replace به root module برای سبزکردن build افزوده نشود.
- [ ] روی Linux مجاز آینده، از `smartdns/`: `GOWORK=off go test -mod=readonly ./internal/contract ./tests/integration -run 'TestBuildWithoutPanelOrTunnel|TestStatusContract' -count=1`؛ انتظار قرارداد صریح و بدون import root. فرمان تا ایجاد فایل‌ها **NOT RUN** است.

### A2: config، دیتابیس مستقل، migration و PKI

**Owner:** مهندس Core. **Consumes:** schema A1. **Produces:** API داخلی `OpenStore(ctx, stateDir)`، `Migrate(ctx, targetVersion)`، `ValidateBootstrap(config)` و identity نقش‌دار در module؛ هیچ مدل پنل import نمی‌شود.

- [ ] regressionهای `TestFreshAndUpgradeSchema`، `TestCommitFailureDoesNotPublish`، `TestUnknownConfigRejected`، `TestRoleIdentityCannotCrossScope` و `TestRestoreStartsFenced` ابتدا روی DB موقت تعریف شوند.
- [ ] config سه‌لایهٔ bootstrap/desired/snapshot، مسیر state اختصاصی و schemaVersion صریح؛ کلید خصوصی فقط secret reference، نه JSON عمومی config. server-level raw exec یا template قابل اجرای root در config نباشد.
- [ ] migrationهای ترتیبی/نسخه‌دار با transaction و بررسی commit؛ version آینده/ناسازگار صریح رد شود. DB Controller و state Relay/Exit مستقل‌اند؛ panel account reference اختیاری namespaced و بدون FK میان DBهاست.
- [ ] enrollment یک‌بارمصرف، identity با UUID و role، trust، revoke و highwater؛ restore به recovery-disabled/epoch تازه نیاز داشته باشد. P0 آمادهٔ identity است و lease/data forwarding صادرشدهٔ واقعی را شبیه‌سازی موفق معرفی نمی‌کند.
- [ ] `GOWORK=off go test -mod=readonly ./internal/config ./internal/store ./internal/identity -count=1` با SQLite بومی معتبر اجرا شود؛ CGO=0 stub شاهد persistence نیست. هیچ DB کاربر یا سرور Tunnel به کار نرود.

### A3: Controller و lifecycle مستقل بدون listener عمومی

**Owner:** مهندس Core/lifecycle. **Consumes:** store/identity و DTOهای A1/A2. **Produces:** management service و `smartdnsctl` با عملیات typed `status/install/start/stop/restart/update/uninstall/logs/health` روی target دقیق.

- [ ] `TestLifecycleOwnedTargetsOnly`، `TestStopWhenControllerIsDown`، `TestOperationResumeWithoutReplay`، `TestRetainDataOnUninstall`، `TestUpdateSchemaFence` و `TestUnknownTargetNeverFallsBackLocal` پیش از اجراکننده تعریف شوند.
- [ ] CLI/UDS محلی برای lifecycle، allowlist unit/role/action و journal مستقل پیاده شود؛ start/stop Controller از API خودش عبور نکند. role/unit/path دلخواه، symlink خارج root، artifact نامعتبر و target remote بدون کانال مستقل رد شوند.
- [ ] تمام install/update/remove با target lock و operation ID پایدار؛ preflight مالکیت و compatibility، stage/verify، اثر، observation و receipt. نتیجهٔ timeout `unknown` و cancel صرفاً request است تا توقف اثر احراز شود.
- [ ] unit templateها مستقل، با user/cgroup/limits مشخص و بدون Requires/PartOf/BindsTo به VPN-AIO/Tunnel؛ P0 روی fixture/disposable manager آزمایش می‌شود، نه unitهای واقعی میزبان توسعه.
- [ ] daemon P0 فقط management روی UDS یا endpoint loopback محافظت‌شدهٔ fixture دارد؛ DNS/53، DoT/853 و Relay/443 عمومی باز نمی‌شود. `health.data=not_available` و capability forwarding=false است؛ اجرای management نقش Relay معادل آماده‌بودن relay ترافیک نیست.
- [ ] `GOWORK=off go test -mod=readonly ./internal/lifecycle ./internal/controller -count=1` و تست‌های interruption با manager جعلی اجرا شوند. احراز systemd واقعی فقط در محیط disposable تازه و مجاز آینده، بدون استفاده از lab Tunnel است.

### A4: build، توزیع artifact آزمایشی و تحویل قرارداد

**Owner:** مهندس Core؛ parent مالک پذیرش تحویل است. **Consumes:** A1–A3. **Produces:** artifact management معتبر و evidence package برای پذیرش BFF.

- [ ] CI مستقل فقط مسیرهای SmartDNS/قرارداد خودش را بخواند و با working-directory=`smartdns` و `GOWORK=off` اجرا شود. گیت Native جاری Linux/amd64 با CGO/SQLite و digest/provenance است؛ Linux/arm64 هدف بعدی ولی فعلاً NOT TESTED / DEFERRED، بدون تهیهٔ Runner/سخت‌افزار؛ Windows Native گیت Server نیست.
- [ ] از `smartdns/`: `GOWORK=off go build -mod=readonly ./cmd/smartdnsd ./cmd/smartdnsctl` و `GOWORK=off go vet -mod=readonly ./...` پس از وجود source اجرا شود؛ build/test root یا Tunnel لازم نیست و نباید جای independence check را بگیرد.
- [ ] چرخهٔ نصب/توقف/حذف management-only در fixture، ذخیره/restore DB و عدم وابستگی به bundleهای پنل احراز شود. نبود محیط لازم برای گیت جاری Linux/amd64 ⇒ همان check BLOCKED؛ ARM64 مطابق تعویق مصوب از خروج جاری کنار است و cross-build جای Native آن نیست.
- [ ] برای تحویل BFF: OpenAPI/digest، روش trust، API/schema range، fixture پاسخ/error، argv/exit checks و manifest فایل‌ها ارائه شود. dependency تازه بدون هماهنگی نصب نمی‌شود.
- [ ] هیچ tag/Release/تغییر `releases/latest` یا اجرای updater عمومی انجام نشود. فایل workflow نیز فقط پس از assignment/مجوز کدنویسی آینده نوشته شود.

**خروج A:** فقط پس از بستن گیت‌های واقعی دامنهٔ جاری Linux/amd64/Lifecycle/CI/امنیت، پذیرش P0-A اعلام شود؛ وضعیت فعلی PARTIAL است. حذف Windows یا تعویق ARM قبولی ایجاد نمی‌کند. DNS/Relay واقعی و سازگاری Client، پنل و SmartDNS-only هنوز **NOT IMPLEMENTED/NOT VERIFIED** هستند؛ پذیرش P0-A با تکمیل P0 یا سرویس DNS یکسان نیست.

## ۴. P0-B — ادغام پایه در همان پنل، مشروط به گیت مشترک

### B1: capability policy، legacy mode و backup/recovery

**Owner:** Integrator پنل. **Consumes:** snapshot جدید source فعال و handoff owner Tunnel؛ A4. **Produces:** policy یکتا برای `vpn/tunnel/smartdns` که همهٔ مصرف‌کننده‌ها از آن استفاده کنند.

- [ ] پیش از هر shared edit، owner و hash کامل فایل‌های بند ۱۲ معماری ثبت و اختلاف commit/working tree بازبینی شود؛ source uncommitted به‌صورت کور کپی نشود. اگر ممنوعیت Tunnel/shared برقرار است، همین‌جا BLOCKED بماند.
- [ ] regressionهای `TestCapabilityCombinations`، `TestLegacyModesPreserved`، `TestUnknownPolicyFailsClosed`، `TestSmartDNSOnlyNeverFallsBackFull` و `TestPolicyImmutablePerProcess` تعریف شوند؛ هر هفت مجموعهٔ غیرخالی و shell موقت بدون Core در نصب اولیه پوشش داده شود.
- [ ] `PanelCapabilities v1` و نگاشت legacy `full/tunnel-only` با ثبت نسخه‌دار ایجاد شود؛ profile ناشناخته یا دادهٔ VPN ناسازگار به حذف داده/فعال‌سازی خودکار تبدیل نشود. انتخاب fresh با upgrade موجود تفاوت دارد.
- [ ] آزمون `TestSmartDNSOnlyBackupRoundTrip` با مقدار ۱۳بایتی، policy schema1، backup نسخه‌دار و خطای binary قدیمی اجرا شود؛ هم enum `payload.go` و هم validator length/schema بررسی شوند. افزایش طول بدون معنا کافی نیست؛ restore هیچ Core/trust لغوشده‌ای را زنده نکند.
- [ ] قرارداد enabled طبق معماری: تغییر فقط در نسل policy بعد و restart خود پنل؛ `TestEnableChangeRequiresNewPanelGeneration` نشان دهد pending به فعال کاذب تبدیل نمی‌شود. همهٔ مسیرهای online import، CLI/offline restore، backup و recovery مصرف‌کنندهٔ policy شناسایی و در `TestCapabilityRecoveryEntryPoints` پوشش داده شوند؛ backup پنل backup Core معرفی نشود.
- [ ] در Linux disposable با DB واقعی fixture، از ریشهٔ پنل: `go test -mod=readonly ./config ./database ./util/backup -run 'TestCapability|TestLegacyModes|TestUnknownPolicy|TestSmartDNSOnly' -count=1` و suite محدود recovery با نام‌های افزوده‌شده اجرا شود؛ تست‌های ناموجود اکنون اجرا نمی‌شوند.

### B2: BFF، auth و مسیر lifecycle

**Owner:** Integrator backend. **Consumes:** A4 و B1. **Produces:** `SmartDNSClient` برای API1، controllerهای BFF و `SmartDNSLifecycle` برای broker؛ منطق دامنه در Core باقی می‌ماند.

- [ ] `httptest` برای `TestSmartDNSAPIRequiresFreshSuperAdmin`، `TestSmartDNSCSRFFailsBeforeCoreCall`، `TestSmartDNSTargetOwnership`، `TestSmartDNSUpstreamTimeoutUnknown`، `TestSmartDNSIncompatibleAPIDeniesMutation`، `TestSmartDNSBodyAndLogLimits` و `TestSmartDNSNoRedirectOrLocalFallback` تعریف شود؛ تعداد تماس Core در رد auth صفر باشد.
- [ ] تمام routeهای جدول API، نسبت به base_path و method مشخص ثبت شوند؛ `/panel/api/modules/smartdns` وقتی Controller خاموش است broker را می‌خواند. هیچ generic URL/proxy/exec endpoint ساخته نشود.
- [ ] JSON صریح و envelope success/msg/obj؛ HTTP status، CSRF/Origin، ETag و idempotency حفظ شوند. cookie و token Core به مرورگر یا log وارد نشوند؛ خطای upstream پالایش شود.
- [ ] state نصب/فعال/runtime/health و نسخه‌ها جدا به UI برسند؛ نبود Core error محلی پنل نیست. credential/trust از تنظیم ثبت‌شدهٔ سمت سرور؛ TLS validation یا UDS owner بررسی شود.
- [ ] از ریشهٔ پنل: `go test -mod=readonly ./web/service ./web/controller -run '^TestSmartDNS' -count=1` روی snapshot نهایی و فقط fixture مجاز اجرا شود؛ source/importهای مشترک پس از اجرای B1 تثبیت شوند.

### B3: Core Settings و SmartDNS workspace پایه

**Owner:** Integrator UI. **Consumes:** B1/B2 و اجزای فعلی پنل. **Produces:** همان Shell با منوی SmartDNS، Core Settings و list/detail پایهٔ Relay/Exit؛ بدون پنل دوم.

- [ ] runner پیشنهادی `test_unit/smartdns_ui_test.cjs` برای `installed/enabled/permission`، malformed API response، base_path، deep link و عدم درخواست VPN/Tunnel از صفحه SmartDNS-only نوشته شود؛ نام runner جدید پس از بازرسی harness واقعی قطعی شود.
- [ ] کارت SmartDNS در Core Settings با Install/Start/Stop/Restart/Update/Uninstall/Status/Version/Logs/Health و disable reason مبتنی بر capability واقعی؛ نصب‌نبودن منوی عملیاتی نمی‌سازد و Core Settings قابل دسترسی می‌ماند.
- [ ] ده زیرمنو طبق معماری تعریف شوند؛ Overview و Relays/Exits management inventory و جزئیات واقعی A3 را نمایش دهند. ثبت server با نصب remote جداست؛ wizard SSH تا P2 disabled و علت صریح دارد. صفحه‌های دادهٔ P1/P2 موفقیت یا chart ساختگی ندارند.
- [ ] پس از نصب/uninstall/enable وضعیت navigation و softnav refresh شود؛ shared Shell و `bo-content`، theme، typography و AntDV حفظ شوند. cleanup در beforeDestroy و پاسخ دیررس حفاظت‌شده باشد.
- [ ] `TestSmartDNSNavigationCacheGeneration` و `TestSmartDNSPrivateResponsesNotCached`، تغییر actor/policy generation و پاک‌شدن cache قدیم را بررسی کنند؛ log/config/status no-store باشند و بازکردن صفحه موجب fan-out نامحدود نشود.
- [ ] runner آینده: `node --test test_unit/smartdns_ui_test.cjs test_unit/export_test/softnav.test.js` بعد از تطبیق نام‌های موجود. browser پنل واقعی روی fixture local: login → Core Settings نصب‌نشده → نصب management → Start → SmartDNS → Relay/Exit → خروج/بازگشت → Stop/Uninstall؛ هر عملیات با receipt واقعی همان لایه تطبیق شود.
- [ ] browser در fa/en، سه theme، RTL/LTR، عرض 360/768/1440، keyboard و Back/Forward/direct refresh احراز شود. نبود browser runner ⇒ browser BLOCKED، نه PASS Node.

### B4: bootstrap/install/shutdown و ماتریس استقلال

**Owner:** Integrator پنل/نصب. **Consumes:** B1–B3؛ فایل‌های shared با مالکیت تثبیت‌شده. **Produces:** اجرای واقعی همان پنل بدون نصب VPN/Tunnel و نصب اختیاری SmartDNS.

- [ ] `TestSmartDNSOnlyBootstrapHasNoVPNOrTunnelEffects` و `TestSmartDNSOnlyShutdownOwnsNoCoreProcess` پیش از اصلاح wiring تعریف شوند؛ invocation counter برای extract، migrateVPN، RADIUS، Xray، subscription، Tunnel manager و broad stop همگی صفر.
- [ ] policy پیش از init/extract/runtime ساختن اعمال شود؛ auth/Admin/TLS پنل مستقل، Sysbar/Dashboard/polling VPN غایب، CLI/control هم از همان policy استفاده کنند. تغییر `!IsTunnelOnly()` بدون بررسی تمام مصرف‌کننده‌ها مجاز نیست.
- [ ] installer پنل shell-only و انتخاب قابلیت داشته باشد؛ نصب SmartDNS فقط broker مستقل را فراخوانی کند. uninstall VPN/Tunnel فایل SmartDNS را در scope خود نداشته باشد؛ uninstall SmartDNS داده/Coreهای دیگر را نگه دارد.
- [ ] روی fixture disposable تازه، سه حالت only و سه ترکیب صریح و Tunnel+SmartDNS، absent/stopped/unreachable/enabled-disabled/installed را احراز کنند. اجرای واقعی manager Tunnel یا بازاجرای labهای آن تا اجازهٔ جدا ممنوع است؛ جایی که فقط adapter fixture داریم، نتیجه «قراردادی» ثبت شود و استقلال runtime آن Core NOT VERIFIED بماند.
- [ ] حذف/توقف پنل، VPN یا Tunnel نباید processهای SmartDNS fixture را تغییر دهد و عکس آن؛ native runtime acceptance تنها در sandbox مجاز آینده. بدون این شاهد، استقلال کامل سه Core VERIFIED نیست.
- [ ] `bash -n install.sh deploy.sh` و تست‌های افزوده‌شدهٔ startup/panel-mode روی snapshot مجاز نهایی؛ هیچ نصب/test host واقعی یا root full suite صرفاً برای گزارش تکرار نشود.

## ۵. ماتریس پذیرش P0

جدول زیر ماتریس طراحی اولیه است؛ وضعیت اجرای فعلی در README ماژول و معیار جاری Server/Client در ابتدای این سند است. checkbox یا این جدول شاهد اجرا نیست. PASS یک سطر، PASS تمام P0 یا محصول نیست.

| شناسه | مالک | حداقل شاهد لازم |
| --- | --- | --- |
| P0-INDEP | A1/A4 | module-only source، GOWORK=off، نبود import/bundle root و build/test مستقل |
| P0-DATA | A2/B1 | DB جدا، migration/commit failure، restore fenced؛ round-trip policy و ۱۳بایت در پنل |
| P0-LIFE | A3 | target allowlist، stop Controller خاموش، journal crash، عدم replay و uninstall retain-data |
| P0-CAP | B1/B4 | هفت ترکیب، legacy محفوظ، invalid fail-closed و صفر اثر غیرمجاز startup/shutdown |
| P0-AUTH | B2 | super-admin زنده، CSRF/Origin، target authorization و صفر تماس Core هنگام رد |
| P0-BFF | B2 | API major/schema ناسازگار، timeout/unknown، body/log limits، no redirect/fallback |
| P0-UI | B3 | منو نصب/فعال/مجوز، Core Settings بدون بن‌بست، deep link/softnav/RTL/themes و browser واقعی |
| P0-COEXIST | B4 | snapshot قبل/بعد منابع و processهای هر Core؛ فقط محیط مجاز، لایهٔ fixture صریح |
| P0-VERSION | A4/B2 | artifact digest و native DB/platform، API/schema ranges؛ no public release/tag |
| P0-REVIEW | parent | بازبینی مستقل طرح/کد همان snapshot و security برای trust/lifecycle؛ finding مهم بسته |

### پذیرش Client در مرحلهٔ data plane؛ اجرا نشده

قرارداد و تفاوت دستگاه‌ها در بندهای ۲.۲ و ۲.۳ معماری مرجع‌اند. برای هر خانوادهٔ دستگاه، OS/نسخه/firmware، شبکه و روش تنظیم resolver، endpoint و capability سرویس، source binding/مجوز و خروجی خام ثبت شود. همهٔ موارد زیر اکنون **NOT RUN / NOT IMPLEMENTED** هستند و گیت DNS عملیاتی‌اند، نه الزام نصب Core روی کلاینت یا گیت runtime P0-A:

- [ ] با DNS تنظیم‌شده در امکانات موجود همان دستگاه، query/response واقعی UDP و TCP، A/AAAA، CNAME، TTL/cache، NXDOMAIN/SERVFAIL و TC→TCP را احراز کن؛ ابزار query دستی جای resolver سیستم نیست.
- [ ] DoT/DoH فقط در صورت عرضه/پشتیبانی دو طرف؛ TLS hostname/trust/bootstrap، DoH GET/POST در سطح پروتکل و مسیر انتخاب‌شدهٔ OS، timeout و fallback صریح؛ transport غایب UNSUPPORTED و اجرا‌نشده NOT RUN.
- [ ] auth/source binding، expiry/revoke پس از پیاده‌سازی و تغییر IP/NAT مشترک در هر transport عرضه‌شده؛ هیچ نصب Core/پنل/agent یا credential مدیریتی پنل روی دستگاه لازم نباشد.
- [ ] تنظیم DNS سیستم، مرورگر، DHCP/router، Wi-Fi/همراه، چند resolver و IPv6 را جدا مشاهده کن؛ bypass توسط resolver/IP ثابت برنامه و محدودیت DNSSEC/QUIC/ECH مستند شود؛ فقط profile و دستگاه اجراشده نتیجه می‌گیرد.

## ۶. پایان P0، شکست و توقف

- [ ] parent فقط نتایج واقعاً اجراشده روی snapshot نهایی را ثبت کند؛ گیت لازمِ همان دامنه غایب ⇒ BLOCKED/NOT VERIFIED. Windows Server خارج دامنه و ARM64 Native DEFERRED هستند؛ browser/coexistence/shared Integration و Client DNS متعلق به برش خودشان باقی می‌مانند.
- [ ] findings با evidence/root cause/owner/correction/check/stop condition ثبت شوند؛ حداکثر دو دور اصلاح برای یک finding، سپس تحلیل مانع به‌جای تکرار حدسی.
- [ ] review/security بعد از integration انجام شود؛ یافتهٔ کوچک فقط check مربوط را تکرار می‌کند. تست/build/audit ثابت بدون input تازه تکرار نمی‌شود.
- [ ] برای تحویل P0 کامل، A و B با هم و SmartDNS-only management کار کنند؛ data plane هنوز آماده نیست و در UI capability=false باقی می‌ماند. ممنوعیت shared/Tunnel به‌معنای امکان بستن P0-B با mock نیست.
- [ ] پس از گیت‌ها بدون اجازهٔ انتشار هیچ commit/push/merge/tag/Release ساخته نشود. قدم بعدی P1 فقط با دامنهٔ مجاز خودش و acceptance DNS/TCP است.

**مرز توقف جاری:** پس از تحویل پذیرش مستقل P0-A توقف شود. P0-B، ادغام پنل و هر عملیات Production/انتشار، مجوز جدا می‌خواهند. برنامهٔ تاریخی، مجوز اقدام خارج از دستور جاری کاربر نیست.
