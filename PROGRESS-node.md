# Node Module Progress (این نشست — جدا از Tunnel)

> مرجع مستقل وضعیت Node همین فایل است. `PROGRESS.md` و `HANDOFF.md` متعلق به نشست Tunnel هستند و در این کار ویرایش نمی‌شوند. `HANDOFF.md` قبلاً بررسی شده و برای وضعیت Node به این فایل ارجاع می‌دهد.

## آخرین به‌روزرسانی: 2026-12-04T05:06:36+03:30 (Asia/Tehran)
پروژه/مسیر ریشه: `C:\Users\mef\Documents\OpenCode Projects\VPN-AIO`
حالت فعلی: کاربر صریحاً commit، push و release نسخهٔ `7.3.5` را برای آزمایش تأیید کرد؛ آماده‌سازی انتشار در جریان است. نتیجهٔ انتشار پس از تأیید GitHub ثبت می‌شود.

---

## ۱) هدف و درخواست‌های باز کاربر

**هدف اصلی:** اصلاح همگام‌سازی کاربران master/Node پس از تأیید نصب `7.3.4` و باقی‌ماندن مشکل، و انتشار رسمی `7.3.5` برای آزمایش کاربر. بررسی self-update پنل در `web/controller/server.go` درخواست باز جداگانه‌ای است.

**درخواست‌های باز/فعال (این نشست):**
1. commit/tag/push/release نسخهٔ `7.3.5` اکنون با دستور صریح کاربر مجاز است؛ نصب و آزمایش production به کاربر واگذار می‌شود.
2. بررسی self-update پنل در `web/controller/server.go`: `checkUpdate`، `updatePanel`، `cancelUpdate`، `updateProgress` و `updateResult`؛ بررسی هنوز از سر گرفته نشده است. شماره‌خط‌های قبلی فقط نشانی تاریخی‌اند.
3. نصب `7.3.4` روی هر دو سرور قبلاً تأیید شده است؛ پس از انتشار، اصلاح جدید باید روی هر دو master و Node نصب شود.
4. پاک‌سازی کلاینت‌های تکراری قبلاً importشده (مثل `MEF-PC`) و تعمیر یک کلاینت غایب روی remote inbound=2 — مالکیت کاربر، مجوز جداگانه و تفکیک داده؛ ردیف‌های مستقل Node نباید حذف شوند.
5. ماژول Tunnel جداست؛ فایل‌های `PROGRESS.md`، `HANDOFF.md`، `docs/plans/tunnel-*` و `test_unit/tunnel_*` وارد این کامیت نمی‌شوند.

---

## ۲) وضعیت فعلی

- در مشاهدهٔ فقط‌خواندنی تاریخی ۲۰۲۶-۱۲-۰۴، باینری‌های `us1` (master) و `us2` (Node) هر دو `7.3.4` گزارش می‌کردند. در مرحلهٔ انتشار، production دوباره بررسی یا تغییر داده نشده است.
- ثبت Node روی master اکنون id=11 است (نشان `US1`); idهای قبلی تاریخی‌اند. mirrorهای master id 22/23/24 به remote id 1/2/3 اشاره می‌کنند.
- مقایسهٔ فقط‌خواندنی تاریخی DB دو سرور (2026-12-04): mirror شمارهٔ 23 روی master ۱۲ کلاینت و remote inbound=2 روی Node ۱۱ کلاینت داشت؛ دقیقاً یک ایمیل master روی آن Node غایب بود. mirrorهای 22/24 با remote 1/3 هرکدام ۱۱ ایمیل مطابق داشتند. دادهٔ production تغییر نکرد.
- دامنهٔ انتشار: هشت فایل کد/تست Node، `config/version` با مقدار `7.3.5` و همین فایل وضعیت؛ جمعاً ده فایل. در بررسی تازه، index پیش از آماده‌سازی خالی و `main` محلی با `origin/main` روی `cb799bc2` برابر بود؛ تگ و release نسخهٔ `v7.3.5` وجود نداشتند.
- آخرین اعتبارسنجی اجرایی (ubuntu-test، مسیر مستقلی `/root/node-sync-20261204-043148`): `gofmt -l` خالی؛ `git diff --check` PASS؛ تست‌های `TestNode` در service (۷٫۵۲۸ ثانیه) و controller (۷٫۲۵۶ ثانیه) PASS؛ suite کامل `web/service` (۲۱۷٫۲۲۰ ثانیه) و `web/controller` (۶۱٫۳۴۴ ثانیه) PASS؛ `web/runtime` کامپایل شد (تست مستقلی ندارد)؛ `go build ./web/...` PASS؛ `go build -o node-sync-verified .` PASS؛ خروجی نهایی `FINAL_NODE_TESTS_AND_LINUX_BUILD_PASS` بود. SHA-256 هشت فایل محلی با سورس build/test در مسیر ubuntu-test مطابق بود. باینری آزمایشی روی هیچ production نصب/اجرا نشد.
- بررسی تازه در 05:06:36: SHA-256 هر هشت فایل کد/تست با سورس Linux قبلاً تست‌شده در `/root/node-sync-20261204-043148` برابر بود؛ `gofmt -l` خالی و `git diff --check` فایل‌های Node موفق بود. تست‌ها و buildهای زیر نتایج مرحلهٔ قبلی‌اند و در این checkpoint تکرار نشده‌اند.

---

## ۳) کارهای انجام‌شده (تاریخچه تاییدشده/منتشرشده + تغییرات فعلی)

### الف) تاریخچهٔ انتشارهای قبلی
- `v7.3.4` (کامیت `cb799bc2`، تگ `v7.3.4`) push به `origin/main` و `origin/v7.3.4`؛ GitHub Release رسمی با ۳ asset؛ CI سبز. فیکس تصادم تگ در `adoptRemoteInbounds` (پیشوند `node{nodeID}-`).
- `v7.3.3`: رفع رشتهٔ نسخه؛ `config/version` به‌روز شد و `build.sh` استخراج نسخه از `git describe` را پیش از build اضافه کرد.
- `v7.3.2`: `GetXrayConfig` شامل inboundهای mirror می‌شد → خطای cert path; شرط `if inbound.NodeID != nil { continue }` اضافه شد.
- `v7.3.1`: تلاش نخست برای جلوگیری از جایگزینی کامل mirror با پاسخ Node، با نوشتن کلاینت ارسالی و `syncClientIdentityToNodes`؛ این اصلاح کافی نبود. کاربر پس از نصب `7.3.4` تداوم مشکل را تأیید کرد و اصلاح فعلی مسیرهای باقی‌مانده را پوشش می‌دهد.
- `v7.3.0` (کامیت `fd5a3a3c`، ۱۰ فایل، بدون فایل Tunnel): adoption، cascade delete، گواهی per-Node و رفع duplicate-email کاذب؛ build موفق بود، ولی آزمایش رفتاری end-to-end چهار اصلاح در آن مرحله انجام نشد. کاربر انتشار با این محدودیت را صریحاً تأیید کرده بود.
- فیکس UI انتخاب Node در فرم inbound (2026-12-03) — تاییدشده از سمت کاربر.
- طراحی لایه Runtime (`Local`/`Remote`)، رمزنگاری توکن Node (`util/crypto/nodetoken.go`، AES-256-GCM، prefix `ntk1:`، self-heal lazy)، GUID پایدار node، subscription با آدرس nodeFallbackAddress، محدودیت `isVpnProtocol` برای NodeID (L2TP, PPTP, OPENVPN, OPENCONNECT, SSTP, IKEV2, WGC, AWG, GRE خارج هستند).

### ب) تغییرات اصلاحی نسخهٔ 7.3.5
- `web/service/node_clients.go` (جدید): نوشتن/حذف صرفاً DB برای mirror؛ `UpsertNodeClients`، `WriteNodeClientMirror`، `DeleteNodeClientMirror`، `SyncNodeClientIdentity`، `MergeNodeInboundUpdate`، `FilterNodeInboundClients`، `NodeClientSettingsForSync`؛ حمل policy اکانت‌های native sing-box در payload مشترک؛ اعتبارسنجی پیش‌ نویس (شناسه خالی و entryهای غیر-object قبل از اولین write رد می‌شوند).
- `web/service/node_clients_test.go` (جدید): تست‌های adoption، mirror، upsert، هویت، sing-box و ویرایش کامل inbound.
- `web/service/node_service.go`: `adoptRemoteInbounds` تعریف inbound بدون clients/users؛ حفظ retry تصادم تگ؛ رد nested Node/VPN از adoption.
- `web/controller/inbound.go`: mirror بدون API محلی؛ حذف بدون واردکردن کاربران مستقل Node؛ استفاده از `RemoteId` معتبر؛ انتقال خطای sync به پاسخ؛ identity-sync بعد از projection و از حساب نهایی master.
- `web/controller/node.go` و `web/controller/node_clients.go` (جدید): گیرندهٔ upsert، endpoint نوشتنی `POST /nodeapi/clients/identity` با scope `node-admin`؛ sync هویت کاربران موجود هنگام ثبت Node.
- `web/runtime/remote.go`: ارسال بدون `NodeID`/`RemoteId` (`withoutNodeIdentity`); فراخوانی endpoint هویت؛ پاسخ کامل Node صرفاً acknowledgment است (مجاز import نیست).
- تست‌های دائمی جدید: ۱۸ تابع تست (+ subtestها) در `web/service/node_clients_test.go` و `web/controller/node_clients_test.go`؛ شامل `TestNodeMasterRenameKeepsUsageAndDoesNotImportRemoteUsers` و `TestNodeMasterRegistrationSeparatesUsersAndAlignsExistingIdentity`.
- تغییر نام در mirror بومی sing-box، شناسهٔ اکانت و شمارنده‌های مصرف (`up`/`down`/`all_time`) را حفظ می‌کند. ثبت Node هویت کاربران موجود master را به کاربران هم‌نام Node می‌فرستد، بدون واردکردن یا عضوکردن کاربران مستقل Node در master.

---

## ۴) کارهای نیمه‌تمام و موانع

- [ ] تکمیل commit/tag/push و تأیید workflow و سه asset ریلیز `v7.3.5` با مجوز فعلی کاربر؛ نصب روی **هر دو master و Node** برای آزمایش لازم است.
- [ ] پاک‌سازی کاربران قبلاً واردشده به master انجام نشده؛ داده‌های معتبر master باید از کاربران مستقل Node تفکیک شوند.
- [ ] آزمایش end-to-end تازهٔ چرخهٔ کامل inbound و مسیر کاملاً محلی روی daemon واقعی انجام نشده است؛ تست واحد merge/filter و suiteهای موفق با این آزمایش یکسان نیستند.
- [ ] پاک‌سازی فایلهای تست موقت (`test_add_inbound*.sh`, `check_*.sh`, `set_subid*.sh`, باینریها، کپی سورس) روی `ubuntu-test` — تعهد قبلی، بعد از اتمام کامل تستها.
- [ ] بهبود `HasScope` برای سلسله‌مراتب scope (`node-admin` باید `node-sync` را هم ضمنی دهد) — فعلاً فقط workaround (توکن دو-scope).
- [ ] وضعیت ابطال توکن افشاشدهٔ قدیمی نامشخص است؛ مقدار یا پیشوند آن در سند نگهداری نمی‌شود.
- [ ] baseline قدیمی inboundهای 18/19 و Node id=10 منسوخ است؛ آخرین مشاهدهٔ تاریخی معتبر، mirrorهای 22/23/24 و Node id=11 است.
- [ ] بازبینی self-update پنل (`web/controller/server.go`) — deferred، اولویت نسبت به کار فعلی نامشخص.
- [ ] تست dataplane واقعی یا production end-to-end انجام نشده؛ تست sing-box این دور از executable fixture استفاده می‌کند.
- [ ] `go build` روی Windows به دلیل syscall‌های Linux-only در فایل‌های غیرمرتبط (`vpnoutvia.go`، `control.go`، `gre.go`) شکست می‌خورد — محدودیت محیطی، نه رگرسیون؛ بیلد واقعی روی `ubuntu-test`/`GOOS=linux` PASS.
- [ ] حذف عضویت دوردست با untick/bulk revoke از تست‌های add/update اثبات نمی‌شود؛ مالکیت کاربران مستقل Node مدل‌سازی نشده و حذف کلی آن‌ها مجاز نیست.

---

## ۵) فایل‌های تغییر‌یافته و مسیرها

فایل‌های این تغییر دقیقاً:
- `web/service/node_clients.go` (جدید)
- `web/service/node_clients_test.go` (جدید)
- `web/service/node_service.go`
- `web/controller/inbound.go`
- `web/controller/node.go`
- `web/controller/node_clients.go` (جدید)
- `web/controller/node_clients_test.go` (جدید)
- `web/runtime/remote.go`
- `PROGRESS-node.md` (اسناد وضعیت)
- `config/version` (افزایش به `7.3.5` برای انتشار تأییدشده)

وضعیت تاریخی Git پیش از آماده‌سازی انتشار (2026-12-04T04:51:40):
- Modified: `PROGRESS-node.md`، `web/controller/inbound.go`، `web/controller/node.go`، `web/runtime/remote.go`، `web/service/node_service.go`.
- Untracked (جدید): `web/controller/node_clients.go`، `web/controller/node_clients_test.go`، `web/service/node_clients.go`، `web/service/node_clients_test.go`.
- Index: خالی. `config/version` تغییر نکرد (`7.3.4`). فایل‌های `tmp_*` scratch و تمام فایل Tunnel از هر commit خارج می‌شوند.

---

## ۶) تصمیمات معماری و دلیل آن‌ها

- Node باید روی `InboundService` فعلی (سوییچ خودکار Xray/sing-box) سوار شود، نه بازنویسی آن.
- Node = exit-point مستقل؛ بدون اتصال به ماژول Tunnel.
- مدل DB مرکزی صاحب رکورد inbound/client است (`model.Inbound.NodeID *int` nullable + `RemoteId *int`); ردیف mirror محلی روی master؛ اجرا remote از طریق `Runtime`.
- master کاربران Node را بار نمی‌کند؛ کاربر ساخته‌شده روی master برای inbound Node، با همان مشخصات روی همان inbound دوردست ساخته/به‌روزرسانی می‌شود.
- کاربران هم‌نام فقط `UUID`/`subId` سرور اصلی (master) را می‌گیرند؛ هرگز مسیر معکوس (از Node به master) وجود ندارد.
- `Remote` با `withoutNodeIdentity`، فیلدهای `NodeID`/`RemoteId` مربوط به master را پیش از ارسال پاک می‌کند تا مدیریت مستقیم Node به شناسه‌های master وابسته نشود.
- سرویس production یعنی `VPN-AIO.service` روی `sweden` (پورت 30002) دست‌نخورده می‌ماند.
- SSH Aliasها: `us1` = master، `us2` = Node (id تاریخی 10، اکنون id 11).
- گفتگو با کاربر فارسی است؛ کد و شناسه‌ها به شکل اصلی می‌مانند.
- commit/push/release نسخهٔ `7.3.5` با پیام فعلی کاربر مجاز شده است؛ این مجوز شامل نصب روی production یا پاک‌سازی داده نیست.

---

## ۷) خطاهای رفع‌شده و روش‌های ناموفق

**رفع‌شده (تاریخچه):**
1. تصادم تگ `adoptRemoteInbounds` و حذف خاموش mirror از نتیجه (v7.3.4): تلاش دوباره با پیشوند `node{nodeID}-` و تابع `isUniqueConstraintErr`.
2. رشتهٔ نسخهٔ قدیمی (v7.3.3): استخراج نسخه از `git describe` در `build.sh`.
3. mirror در `GetXrayConfig` → cert path not found (v7.3.2): skip `NodeID != nil`.
4. overwrite کامل mirror با `nodeResult.Settings` → import کاربران مستقل و عدم افزودن کلاینت تازه (v7.3.1): نوشتن فقط کلاینت پست‌شده + `syncClientIdentityToNodes`.
5. mirror یتیم غیرقابلحذف (node-row گم‌شده): `delInbound` خطای `record not found` + `nodeID != nil` را موفقیت می‌داند و mirror محلی را پاک می‌کند.
6. نشت `NodeID`/`RemoteId` به DB Node: `withoutNodeIdentity` کپی قبل از ارسال.
7. duplicate-email کاذب برای کاربران چند‌عضوگانه: `legitimateMembershipEmails` استثنا.
8. فراخوانی `loadNodes` روی آبجکت اشتباه UI: افزودن getter برای `nodes` و استفاده از `inboundModalVueInstance.loadNodes()`؛ کاربر بازشدن فرم را تأیید کرد.

**ناموفق/اعتبار ندارد:**
- فیکس تصادم تگ در `v7.3.4` مشکل همگام‌سازی کاربران را کامل حل نکرد؛ موفقیت آن تست صرفاً adoption را پوشش می‌داد.
- در مرحلهٔ تست فعلی، fixture دارای آدرس شامل port و جست‌وجوی نام دارای فاصله دو failure ایجاد کردند؛ fixture و trim نام اصلاح شدند.
- تست batch نامعتبر نشان داد کلاینت معتبر اول پیش از رد شناسهٔ خالی کلاینت بعدی نوشته می‌شد. اعتبارسنجی شناسه، آرایه و نوع entry پیش از اولین write منتقل شد و تست نهایی PASS شد؛ این به معنای تراکنش اتمیک برای هر خطای runtime نیست.
- فرض قبلیِ نبود workflow به‌دلیل پیدا نشدن فایل در checkout محلی نادرست بود؛ پیش از انتشار، workflow واقعی از `HEAD:.github/workflows/vpn-aio-release.yml` خوانده شد. انتشار باید از همان GitHub Actions انجام شود.
- متن ذخیرهٔ قبلی چند عبارت خراب، پیشوند حساس و وضعیت‌های منسوخ داشت؛ در آماده‌سازی این انتشار اصلاح شدند.

---

## ۸) تست‌ها و نتایج واقعی

- مقایسهٔ تاریخی و فقط‌خواندنی DBها: mirror 23 دارای ۱۲ کلاینت master در برابر ۱۱ کلاینت Node بود؛ mirrorهای 22/24 با remote 1/3 هرکدام ۱۱ کلاینت مطابق داشتند.
- `TestNode` (service+controller) PASS؛ suite کامل `web/service` (۲۱۷٫۲۲۰s) و `web/controller` (۶۱٫۳۴۴s) PASS؛ `web/runtime` کامپایل شد.
- `go build ./web/...` PASS؛ `go build -o node-sync-verified .` PASS.
- gofmt خالی؛ git diff --check PASS.
- ۱۸ تابع تست جدید (+ subtestها) در دو فایل تست جدید.
- ترتیب اجرا: suite کامل پیش از guard نهایی ثبت Node PASS شد؛ پس از guard، تست‌های `TestNode` و هر دو build مجدداً PASS شدند. ادعای اجرای دوبارهٔ suite کامل پس از guard نمی‌شود. شناسهٔ آخرین اجرای موفق: `sh_23ea0c045001VjR3RU3cZ3KmUJ`؛ اجرا تمام شده و نباید برای گرفتن دوبارهٔ نتیجه تکرار شود.
- end-to-end تاریخی روی `ubuntu-test` (باینری 7.1.4 واقعی): افزودن/ویرایش/حذف کلاینت روی inbound node-hosted تایید شد؛ حذف inbound هم Node و هم mirror را حذف می‌کند؛ inbound لوکال تغییری نمی‌کند؛ لینک subscription با آدرس واقعی Node تایید شد. (محیط تاریخی، دوباراً در این نشست اجرا نشده.)

---

## ۹) دامنهٔ کامیت انتشار

فقط فایل‌های فهرست شده در بخش ۵؛ خارج کردن:
- `PROGRESS.md`، `HANDOFF.md`، `docs/plans/tunnel-*`، `test_unit/tunnel_*`، `test_unit/test_tunnel_*`
- فایل‌های scratch `tmp_*`
- هر فایل نامرتبط با اصلاح Node و افزایش نسخه

---

## ۱۰) قدم بعدی مشخص

1. با مجوز فعلی کاربر، ده فایل مشخص‌شده را stage و diff کامیت را کنترل کن؛ سپس commit و تگ `v7.3.5` را بدون force به origin بفرست.
2. موفقیت workflow رسمی و انتشار `VPN-AIO-amd64`، `VPN-AIO-arm64` و `SHA256SUMS` را تأیید و نتیجه را ثبت کن.
3. کاربر هر دو master و Node را به `7.3.5` به‌روز و رفتار سه‌گانهٔ کاربران را آزمایش می‌کند؛ دادهٔ قبلی خودکار پاک نمی‌شود.
4. بررسی self-update پنل و تجمیع ترافیک کاربران هم‌نام همچنان جدا و عقب‌افتاده‌اند؛ تجمیع ترافیک نیاز به طراحی و مجوز مستقل دارد.

---

## ۱۱) دامنهٔ مرحلهٔ انتشار

درخواست فعلی مجوز commit، push و release نسخهٔ `7.3.5` است. نصب production، تغییر دادهٔ کاربران، dependency تازه و رسیدگی اجرایی به Tunnel در دامنه نیستند. نتایج انتشار فقط پس از پاسخ واقعی ابزار ثبت می‌شوند.
