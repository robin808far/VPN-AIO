# Node Module Progress (این نشست — جدا از Tunnel)

> این فایل **جدید** است و از `PROGRESS.md` اصلی مستقل نگه داشته میشود تا با نشست دیگری که روی ماژول Tunnel کار میکند و `PROGRESS.md` را مینویسد، تصادم نکند. از این لحظه به بعد، این نشست فقط این فایل را میخواند/مینویسد و دیگر به `PROGRESS.md` دست نمیزند (نه خواندن، نه نوشتن) تا system-updateهای نشست Tunnel دیگر به این گفتگو تزریق نشوند.

## آخرین بهروزرسانی: 2026-12-02T20:38:00+03:30 (Asia/Tehran)

## پیشرفت کد (این نشست — ترتیب تأییدشده توسط کاربر: «به ترتیب انجام بده»)

### قدم ۱ — انجامشده: `NodeID` روی `model.Inbound`
- `database/model/model.go`: فیلد `NodeID *int` (nullable, indexed, default null) کنار `SingboxDetourInboundID`/`Core` اضافه شد. Additive محض؛ AutoMigrate خودش ستون را میسازد؛ هیچ migration فایل جدا لازم نبود.

### قدم ۲ — انجامشده: `Guid` پایدار + رمزنگاری توکن روی `model.Node`
- `database/model/node.go`: فیلد `Guid string` (uniqueIndex) اضافه شد — پایدار، مستقل از `Id`، یک بار در provisioning ساخته میشود، هرگز reassign نمیشود.
- فایل جدید `util/crypto/nodetoken.go`: AES-256-GCM، کلید در فایل جدا کنار DB؛ `EncryptNodeToken`/`DecryptNodeToken` با prefix `ntk1:` برای تشخیص؛ ردیف قدیمی plaintext در اولین save خودش را رمزنگاری میکند (lazy self-heal).
- `web/service/node_service.go`: `Get`/`List` همیشه decrypt؛ `Add`/`Update` همیشه encrypt قبل از `Create`/`Save` و plaintext را به caller برمیگردانند؛ `ensureGuid` در هر دو صدا زده میشود.
- **باگ پیداشده و رفعشده در همین نشست:** `Probe` روی node با Token plaintext صدا زده میشود، اما مستقیم `Save(node)` میکرد — یعنی هر probe/heartbeat رمزنگاری را بیاثر میکرد (plaintext را در DB بازمینوشت). اصلاح شد: `Probe` حالا یک کپی میسازد، فقط کپی را encrypt/save میکند.

### قدم ۳ — انجامشده: لایهٔ Runtime کامل
- `web/runtime/runtime.go`: اینترفیس `Runtime` با شش متد mirror شده دقیقاً از `InboundService`/`XrayService` (`AddInbound`, `UpdateInbound`, `DelInbound`, `AddInboundClient`, `UpdateInboundClient`, `DelInboundClient`, `RestartXray`)؛ قانون import یکطرفه `runtime → service` در کامنت پکیج ثبت شد. `RuntimeFor(nodeID *int)`: `nil` → `Local`، مقدار ستشده → `Remote` با خطای صریح (بدون fallback خاموش به Local).
- `web/runtime/local.go`: `NewLocal()` wrapper نازک حول `InboundService{}`/`XrayService{}` موجود؛ بدون منطق تازه.
- `web/runtime/remote.go`: `NewRemote(nodeID)` از طریق `NodeService.Get` نود را با توکن decrypt شده بار میکند (خطای صریح اگر node نباشد یا `Enabled=false`، بدون fallback)؛ `do()` یک POST با JSON body و `Authorization: Bearer <token>` میزند و envelope پاسخ (`success`/`msg`/`obj`) را parse میکند. هر متد `Runtime` یک POST به مسیر معادل `/nodeapi/...` میزند.
- `web/controller/node.go`: شش route نوشتن به `/nodeapi` اضافه شد (`POST /inbounds`, `/inbounds/:id`, `/inbounds/:id/del`, `/inbounds/:id/clients`, `/inbounds/:id/clients/:clientId`, `/inbounds/:id/clients/:clientId/del`, `/restart`)، همگی با `requireScope(service.ScopeNodeAdmin)` — **سختتر از** `node-sync` (که فقط برای `/status|/inbounds|/traffic` خواندنی کافی است)؛ این یعنی یک توکن read-only لو رفته هرگز نمیتواند provision/restart کند. هر handler دقیقاً همان متد `InboundService`/`XrayService` را صدا میزند که `Local` هم صدا میزند — منطق سرویس برای node-hosted و local inbound یکسان است؛ فقط process اجراکننده فرق دارد.

### قدم ۴ — انجامشده: محدودیت پروتکل VPN + اتصال کنترلر به Runtime
- **یافتهٔ مهم پیش از کدنویسی:** هندلرهای `addInbound`/`updateInbound` در `web/controller/inbound.go` کارهای محلی زیادی (`NormalizeGrePort`, `NormalizeVpnRanges`, زنجیرهٔ هوک `onL2tpChanged`/`onPptpChanged`/...) دارند که مخصوص سیستم همین میزبان‌اند. تابع موجود `isVpnProtocol` (در `inbound.go`) و کامنتش تأیید کرد این پروتکل‌ها (L2TP, PPTP, OPENVPN, OPENCONNECT, SSTP, IKEV2, WGC, AWG, GRE) حتی **لوکال** هم native Xray inbound نیستند و از مسیر add/del ساده رد نمی‌شوند — پس برای Node قطعاً زود است.
- **تصمیم تأییدشده توسط کاربر:** در این تکرار اول، `NodeID` فقط برای پروتکل‌های غیر-VPN (بومی Xray/sing-box) مجاز است؛ پروتکل‌های بالا با `NodeID` ست‌شده رد می‌شوند.
- `web/service/inbound.go`: در `AddInbound` و `UpdateInbound`، اگر `inbound.NodeID != nil && isVpnProtocol(inbound.Protocol)` باشد، خطای صریح برگردانده می‌شود — در سطح سرویس (نه کنترلر)، چون این دقیق‌ترین نقطهٔ اجرای قانون است و هر دو مسیر Local/Remote از آن عبور می‌کنند.
- `web/controller/inbound.go`: در `addInbound`/`updateInbound`، خط `a.inboundService.AddInbound(inbound)`/`UpdateInbound(inbound)` به `runtime.RuntimeFor(inbound.NodeID)` + `rt.AddInbound(inbound)`/`UpdateInbound(inbound)` تغییر کرد. چون `model.Inbound.NodeID` فیلد `form:"nodeId"` دارد، از همان `c.ShouldBind(inbound)` موجود خودکار پر می‌شود؛ نیازی به تغییر امضای فرم نبود. برای `NodeID == nil` (اکثریت قریب به اتفاق inboundهای فعلی) رفتار دقیقاً همان قبلی است (`Local` همان `InboundService` را صدا می‌زند).

### قدم ۵ — انجامشده: Subscription از آدرس Node استفاده میکند
- **مسیر واقعی پیدا شده:** `sub/subService.go` → `getLink` فقط دیسپچر پروتکل است؛ آدرس واقعی در `sub/hosts.go` → `hostRenders` → `service.HostService.Renders` → `service.ProjectHost` تعیین میشود. دو مسیر وجود دارد: (الف) inbound با یک یا چند ردیف `Host` اختصاصی (override دستی کاربر)، (ب) inbound بدون هیچ `Host` اختصاصی (حالت رایج) — که قبلاً اصلاً از `ProjectHost` رد نمیشد و مستقیم `inbound.Listen` خام استفاده میکرد.
- `web/service/host_render.go`:
  - `ProjectHost` یک پارامتر چهارم `nodeFallbackAddress string` گرفت. اولویت آدرس حالا: ۱) `Host.Address` دستی (اگر ادمین override کرده) → ۲) `inbound.Listen` واقعی (اگر غیر wildcard باشد) → ۳) `nodeFallbackAddress` (آدرس Node، اگر inbound متعلق به یک Node باشد) → ۴) `fallback` (آدرس درخواست subscriber، قدیمیترین پیشفرض).
  - تابع تازهٔ `nodeAddressesFor(inbounds)`: یک کوئری batch (نه N+1) که `map[inbound.Id]node.Address` برمیگرداند؛ فقط `Address` (نه کل `model.Node`، هرگز `Token`) چون subscription هیچ نیازی به توکن ندارد. نبود/غیرفعالبودن یک node فقط آن ورودی را از map حذف میکند؛ کل subscription را fail نمیکند.
  - `Renders`: این map را یکبار قبل از حلقه میسازد و به هر دو مسیر (`Host` اختصاصی و بدون آن) پاس میدهد؛ مسیر (ب) هم حالا از `ProjectHost` (با یک `model.Host{}` خالی) رد میشود تا منطق fallback یکسان اعمال شود.
  - سازگاری: سه فراخوانی `ProjectHost` در `web/service/host_test.go` با آرگومان چهارم `""` بهروزرسانی شدند تا کامپایل نشکند؛ رفتار تستها عوض نشده (رفتار قبلی دقیقاً وقتی `nodeFallbackAddress==""` حفظ میشود).
- **نتیجه برای کاربر:** وقتی یک کاربر لینک subscription خودش را میگیرد و روی هم inbound لوکال هم inbound یک Node عضو است، کانفیگ inbound Node حالا آدرس واقعی همان سرور را دارد (نه آدرس پنل master یا آدرس درخواست subscriber) — دقیقاً سؤال اصلی کاربر در ابتدای این خط کار.

### قدم ۴ تکمیل شد: چهار handler باقیمانده هم به `RuntimeFor` وصل شدند
- `delInbound`, `addInboundClient`, `delInboundClient`, `updateInboundClient` در `web/controller/inbound.go`: این چهار handler منطق زیادی دارند که به Node ربطی ندارد (reseller pricing/rollback، ownership/grant check، membership sync، پرچمهای پروتکل L2TP/PPTP/... پیش از حذف) — **هیچکدام از این منطق تغییر نکرد.** فقط همان یک خط صدازدن `a.inboundService.{Add,Update,Del}InboundClient`/`DelInbound` با یک `rt, rtErr := runtime.RuntimeFor(...)` قبل از خودش و `rt.XxxMethod(...)` بهجایش عوض شد.
- دو helper تازه کنار `callerOwnsInbound` اضافه شدند: `oldInboundNodeID(inbound *model.Inbound) *int` (تابع آزاد؛ وقتی handler از قبل یک ردیف inbound را برای دلیل دیگری لود کرده، مثل `oldInbound`/`storedInbound`) و `(a *InboundController) inboundNodeIDByID(id int) *int` (متد؛ وقتی handler فقط id دارد، مثل `addInboundClient` که فقط `data.Id` را از body میگیرد — NodeID باید از ردیف ذخیرهشده خوانده شود، نه از body، چون caller نباید بتواند NodeID را خودش ست کند).
- **باگ پیداشده و رفعشده در همین قدم:** اولین نسخهٔ ادیت `addInboundClient` تابع را بهصورت آزاد (`inboundNodeIDByID(data.Id)`) صدا زده بود، در حالی که تعریفش متد بود (`func (a *InboundController) inboundNodeIDByID`) — این کامپایل نمیشد. با grep مستقیم پیدا و به `a.inboundNodeIDByID(data.Id)` اصلاح شد.
- **تأیید نهایی:** هر ۸ ارجاع (۶ call site در handlerها + ۲ تعریف helper) با یک grep نهایی بررسی شدند؛ هیچ mismatch باقی نماند.

### تکمیلهای باقیمانده (هنوز انجام نشده)
- [ ] UI: فیلد انتخاب Node (و نمایش برچسب) در فرم افزودن/ویرایش inbound (`web/html` و `web/assets/js`) هنوز اضافه نشده؛ فعلاً فقط API سطح backend کار میکند.
- [x] **UI تکمیل شد:** فیلد انتخاب Node در `web/html/form/inbound.html` (کنار Core، فقط با `nodeSelectable(protocol) && nodes.length`، غیرفعال در حالت ویرایش مثل Core)؛ `nodeSelectable` در `web/html/modals/inbound_modal.html` فقط پروتکلهای بومی Xray/sing-box بدون side-effect محلی را مجاز میکند (همان لیست استثنای VPN که در backend هم اعمال شد)؛ `loadNodes()` روی هر بار باز شدن مودال، لیست Node را از همان endpoint صفحهٔ Nodes (`/panel/nodes/list`) میخواند (silent-fail، چون نبود Node/خطای شبکه نباید فرم را قفل کند). مدل سمت کلاینت (`web/assets/js/model/inbound.js`): فیلد `nodeId` در `Inbound` (پیشفرض `null`)، در `fromJson`/`toJson` هر دو مسیر (singbox و غیر-singbox) حفظ میشود — دقیقاً مطابق `model.Inbound.NodeID *int` سمت Go (نال = لوکال).
- [x] **UI تکمیل شد:** فیلد انتخاب Node در `web/html/form/inbound.html` (کنار Core، فقط با `nodeSelectable(protocol) && nodes.length`، غیرفعال در حالت ویرایش مثل Core)؛ `nodeSelectable` در `web/html/modals/inbound_modal.html` فقط پروتکلهای بومی Xray/sing-box بدون side-effect محلی را مجاز میکند (همان لیست استثنای VPN که در backend هم اعمال شد)؛ `loadNodes()` روی هر بار باز شدن مودال، لیست Node را از همان endpoint صفحهٔ Nodes (`/panel/nodes/list`) میخواند (silent-fail، چون نبود Node/خطای شبکه نباید فرم را قفل کند). مدل سمت کلاینت (`web/assets/js/model/inbound.js`): فیلد `nodeId` در `Inbound` (پیشفرض `null`)، در `fromJson`/`toJson` هر دو مسیر (singbox و غیر-singbox) حفظ میشود — دقیقاً مطابق `model.Inbound.NodeID *int` سمت Go (نال = لوکال).
- [x] **کامپایل نهایی واقعی تأیید شد (پس از UI):** `GOOS=linux GOARCH=amd64 go build ./...` → `EXITCODE=0`؛ `node --check web/assets/js/model/inbound.js` (بررسی سینتکس JS) → `EXITCODE=0`. تمام شش قدم (schema، رمزنگاری، Runtime، endpointهای نوشتن، اتصال کنترلر، subscription) بهعلاوهٔ UI اکنون کامپایل/سینتکس تأییدشده دارند.

## یافتهٔ بحرانی و رفع آن: Mirror Row محلی روی Master

**مشکل کشفشده (با تست end-to-end واقعی):** `Runtime.Remote.AddInbound` فقط inbound را روی Node میساخت و نتیجه را برمیگرداند — **هیچ ردیف محلی در DB خودِ master ذخیره نمیشد.** نتیجه: `/panel/api/inbounds/list` روی master خالی (`[]`) برمیگشت، لینک subscription خطای ۴۰۰ میداد (چون `getInboundsBySubId` روی جدول محلی master کوئری میزند، نه روی Node)، و دشبورد/UI چیزی از node-hosted inboundها نمیدید.

**علت ریشهای:** طراحی تأییدشده («DB مرکزی صاحب رکورد inbound/client است») هیچوقت واقعاً پیاده نشده بود — فقط لایهٔ اجرای remote ساخته شده بود، نه لایهٔ persist محلی.

**رفع (تأیید کاربر: «بله ولی بعد از ساختن همه نوع، در هر شرایط تستها گرفته شود»):**
- `database/model/model.go`: فیلد تازهٔ `RemoteId *int` به `model.Inbound` اضافه شد — جدا از `Id` (که حالا همیشه autoincrement مستقل خودِ master است). `RemoteId` فقط برای inboundهای node-hosted ستشده و نشاندهندهٔ Id همان ردیف روی دیتابیس Node است (دو sequence کاملاً مستقل روی دو فایل SQLite جدا).
- `web/controller/inbound.go`:
  - `addInbound`: بعد از موفقیت `rt.AddInbound`، یک کپی از نتیجه با `Id=0` (برای autoincrement تازه) و `RemoteId` ستشده به Id برگشتی از Node، در DB محلی master ذخیره میشود (`database.GetDB().Create(&mirrored)`).
  - `updateInbound`/`delInbound`/`addInboundClient`/`updateInboundClient`/`delInboundClient`: همگی قبل از فراخوانی Runtime، اگر inbound قبلاً mirror شده (`inbound.NodeID != nil`)، به جای `Id` محلی از `RemoteId` ذخیرهشده برای خطاب به Node استفاده میکنند؛ بعد از موفقیت، تغییرات مشابه (یا حذف) روی ردیف محلی master هم اعمال میشود تا دو طرف همگام بمانند.
  - دو helper کمکی برای این منظور اضافه شدند: یکی برای resolve کردن Id صحیح (local یا remote) بر اساس context، و `inboundRemoteIDByID` (مشابه الگوی `inboundNodeIDByID` قبلی).
- `util/crypto/nodetoken.go`, `web/runtime/*`, بقیهٔ فایلهای قبلی بدون تغییر ماندند.

**تست end-to-end نهایی (روی محیط ایزوله sweden/ubuntu-test، نه production):**
1. باینری تازه (`CGO_ENABLED=1`, `GOOS=linux`) با نام `vpn-aio-mirror-test` بیلد و جایگزین نسخهٔ قبلی روی `ubuntu-test` شد (همان DB file، فقط process عوض شد).
2. inbound تازه (`node-mirror-test`, VLESS, port=28890, client با `subId=mirrortestsub1`) روی Node `sweden-test` (id=2) ساخته شد.
3. `GET /panel/api/inbounds/list` روی master حالا **درست** این inbound را نشان میدهد (`id:1` خودِ master، `nodeId:2`، `settings` کامل) — قبلاً `[]` بود.
4. `GET /sub/mirrortestsub1` روی پورت subscription (`2097`) موفق (`200`) و base64 decode شد:
   ```
   vless://9f4e2b3c-5d6e-4f7a-8b9c-0d1e2f3a4b5c@sweden.farashiani.com:28890?security=none&type=tcp#node-mirror-test-mirrortest
   ```
   **آدرس واقعی Node (`sweden.farashiani.com`) درست در لینک subscription است** — دقیقاً سؤال اصلی که این خط کار را شروع کرد.

**نتیجه: مشکل بحرانی رفع شد و با تست واقعی end-to-end تأیید شد.**

### باقیمانده قبل از اینکه کاربر این را «امن برای production» بداند
- [ ] تست `updateInbound` و `delInbound` روی یک inbound node-hosted (با استفاده از `RemoteId` جدید) — هنوز بعد از این فیکس دوباره تست نشده.
- [ ] تست `addInboundClient`/`updateInboundClient`/`delInboundClient` روی inbound node-hosted موجود.
- [ ] تست رفتار inbound **لوکال** (بدون `NodeID`) بعد از این تغییرات، تا مطمئن شویم مسیر موجود (اکثریت قریب به اتفاق inboundهای واقعی) هیچ تغییر رفتاری نداشته (همان `Local` runtime، بدون mirror logic چون `NodeID == nil`).
- [ ] پاکسازی فایلهای تست موقت (`test_add_inbound*.sh`, `check_*.sh`, `set_subid*.sh`, باینریها، کپیهای سورس روی ubuntu-test/sweden، نصب Go) — طبق تعهد قبلی، بعد از اتمام کامل تستها.
- [ ] بهبود `HasScope` برای سلسلهمراتب scope (`node-admin` باید `node-sync` را هم ضمنی بدهد) — کاربر قبلاً «هر دو» (fix سریع + بهبود کد) را تأیید کرده بود؛ فعلاً فقط workaround (توکن دو-scope) پیاده شده، خودِ کد هنوز اصلاح نشده. `go build ./...` روی Windows با پیشفرض GOOS شکست خورد؛ اما خطاها (`unix.RT_TABLE_MAIN`, `syscall.Ucred`, `syscall.SO_PEERCRED`, `unix.AF_INET`, ... در `vpnoutvia.go`/`control.go`/`gre.go`) همگی APIهای مختص Linux در فایلهایی هستند که این نشست اصلاً لمس نکرده — دقیقاً همان محدودیت شناختهشدهٔ قبلی («`go test ./web` روی Windows ساخته نمیشود») است، نه نتیجهٔ تغییرات Node. با `GOOS=linux GOARCH=amd64 go build ./...` (پلتفرم واقعی اجرای پنل)، کامپایل کامل با `EXITCODE=0` و بدون هیچ خروجی خطا موفق شد. تمام پنج قدم Node (schema، رمزنگاری توکن، Runtime، endpointهای `/nodeapi`، اتصال کنترلر، subscription) اکنون کامپایل تأییدشده دارند.
- [ ] تکمیل‌های باقی‌مانده: `addInboundClient`/`updateInboundClient`/`delInboundClient`/`delInbound` در کنترلر هم باید به همین روش از `RuntimeFor` استفاده کنند (فقط `addInbound`/`updateInbound` در این قدم انجام شد).

## هدف
پیادهسازی قابلیت **Node چندپنلی** در VPN-AIO، با مفهوم مشابه 3x-ui (نسخهٔ v3 upstream واقعی روی GitHub)، اما با UI/پنل خود پروژه. کاربر صریحاً گفته است:
- Tunnel کنار گذاشته نشود؛ این خط کار **موازی و جدا** است (در صورت نیاز در session دیگر).
- پنل بر پایهٔ **Xray** است؛ **sing-box هسته دوم** اضافهشده است. طراحی Node باید با سوییچ خودکار هسته در `InboundService` (`isSingboxProtocol`/`inbound.Core`) سازگار بماند، نه آن را بازنویسی کند.
- سرورهای `sweden` و `ubuntu-test` (ایران) فقط برای تست این کارند؛ بدون کاربر/سرویس فعال واقعی؛ تغییرات آزمایشی بدون تأیید مجدد مجاز است. اما تغییر production، انتخاب engine تونل، و commit/push/release کماکان نیاز به تأیید صریح دارند.

## یافتههای تحقیق (از خواندن کد لوکال + upstream واقعی روی GitHub)

### وضعیت لوکال فعلی (قبل از این تغییر) — فقط Monitoring
- فایلها: `database/model/node.go`, `web/service/node_service.go`, `web/controller/node.go`, `web/job/node_heartbeat_job.go`, `web/html/nodes.html`.
- فقط CRUD registry + heartbeat/probe؛ master با `GET /nodeapi/status|inbounds|traffic` (فقط خواندن) node را پول میکند. هیچ CRUD/push واقعی وجود ندارد. توکن API **plaintext** در DB ذخیره میشود (ناامن).
- `model.Inbound` واقعی در `database/model/model.go` خط ۲۳۳ تعریف شده (هنوز کامل خوانده نشده در این نشست). پوشهٔ migrations در پروژه پیدا نشد (`**/migrations/**/*.go` صفر نتیجه) — روش migration فعلی پروژه هنوز شناسایی نشده؛ باید بررسی شود.
- در `web/service/singbox_inbound.go`/`singbox_clients.go`: `AddInbound`/`UpdateInbound`/`AddInboundClient`/`UpdateInboundClient` در `inbound.go` یک مسیر واحد هستند که با `isSingboxProtocol`/`inbound.Core` بهصورت خودکار بین Xray/sing-box سوییچ میکنند. **هر طراحی Node روی همین لایهٔ سطحبالا باید کار کند**، نه زیر آن.

### یافتهٔ کلیدی upstream (3x-ui v3 واقعی، از طریق GitHub Contents API؛ raw/blob بعضاً 404/503 دادند)
معماری upstream سهلایه است:
1. **`Runtime` interface با دو پیادهسازی `Local`/`Remote`** (`internal/web/runtime/manager.go`): تابع `RuntimeFor(nodeID *int)` تصمیم میگیرد عملیات (AddInbound, AddClient, ResetTraffic, RestartXray, ...) لوکال باشد یا HTTP به یک node دیگر. کد بالادست کاری ندارد node کجاست.
2. **احراز هویت چندلایه** (`internal/web/controller/api.go`): mTLS، [REDACTED_TOKEN] با scope (`admin`/`monitor`/`node-sync`/`node-admin`)، یا session. هر scope allowlist مسیر/متد صریح دارد.
3. **delta-sync ترافیک با revision** (`node_snapshot.go`): فقط وقتی ساختار عوض شده، `structure` کامل گرفته میشود؛ وگرنه فقط شمارندهها. Capability negotiation با fallback به legacy.
4. **کلاینت HTTP برای Remote** روی `model.Node` (آدرس/پورت/scheme/BasePath/ApiToken/TLS pinning)، cache شده و با `InvalidateNode` پاک میشود.
5. **`internal/web/service/node.go`** (۴۶۷۴۴ بایت؛ در این نشست حدود نیمهٔ اول خوانده شده، کافی برای طراحی):
   - `decryptToken`: توکن API **رمزنگاریشده** در DB (`nodetoken.Decrypt`)، نه plaintext — این یک رگرسیون امنیتی نسبت به لوکال فعلی است که باید در فاز اول اصلاح شود.
   - `FetchCertFingerprint`: پروب HTTPS بدون verify برای گرفتن fingerprint جهت TLS pinning؛ از `SSRFGuardedDialContext` و `NoCrossHostRedirect` استفاده میکند — یعنی **SSRF guard واقعی** روی هر HTTP call از master به node باید پیاده شود (آدرس/پورت node را ادمین وارد میکند و میتواند به آدرس داخلی اشاره کند).
   - `ListOperational`: نودها را با توکن decrypt شده برمیگرداند.
   - `enrichDashboardStats`: یک پاس batch روی DB لوکال (`inbounds.node_id IS NOT NULL`) برای شمارش inbound/client/online/depleted/disabled per-node — **نه N پروب remote جدا**؛ یعنی dashboard از DB مرکزی میخواند، نه از remote per-request.
   - `nodeClientStatuses`: join کلاینت با `client_traffics` از طریق **email**، نه `inbound_id` خام — چون delete+recreate یک inbound، `inbound_id` را stale میکند.
   - `effectiveNodeGuid`/`ambiguousNodeGuids`/`effectiveNodeKey`: هر node یک **GUID پایدار و مستقل از id ردیف** دارد (در provisioning ساخته میشود) تا وقتی یک node کلون/rebuild میشود، attribution (online/inbound count) اشتباه ادغام نشود.
   - نکتهٔ اصطلاحی مهم: کلمهٔ «node» در `sub/subService.go` معنای کاملاً متفاوتی دارد (یک outbound/entry که در اپ کلاینت بهعنوان گزینهٔ قابلاتصال نمایش داده میشود) — **این دو مفهوم را در مستندسازی/کد به اشتباه با هم قاطی نکن.**

### یافتهٔ Subscription (پاسخ به سؤال کاربر دربارهٔ چندسروری بودن subscription)
- فایل واقعی: `sub/subService.go`. متد `GetSubs` → `getInboundsBySubId(subId)` یک کوئری SQL مستقیم روی جدول `inbounds` همین DB محلی میزند (JSON_EACH روی `settings.clients`، فیلتر `subId`/`enable`). **کاملاً local-only است؛ هیچ مفهوم node/remote در این مسیر وجود ندارد.**
- نتیجه: اگر یک کلاینت هم روی inbound لوکال و هم روی inbound یک node باشد، لینک subscription فعلی فقط نیمهٔ لوکال را نشان میدهد — **gap واقعی، باید در طرح Node لحاظ شود.**
- **راهحل تصمیمگرفتهشده (تأیید کاربر در این نشست):**
  - مدل قبلی («فقط on-demand نمایش از `/nodeapi`، بدون رکورد محلی») **کنار گذاشته شد.**
  - مدل جدید تأییدشده: **`model.Inbound` یک ستون `NodeID *int` nullable میگیرد.** رکورد هر inbound (حتی وقتی اجرا روی یک node دوردست انجام میشود) در DB مرکزی master ذخیره میشود. فقط **اجرای واقعی** (apply به Xray/sing-box) از طریق `Runtime.Remote` به همان node فرستاده میشود.
  - با این مدل، `getInboundsBySubId` **بدون تغییر منطقی کار میکند** — چون inbound node هم یک ردیف در همان جدول `inbounds` است (فقط `node_id` آن NULL نیست).
  - تنها تغییر لازم در subscription: وقتی `inbound.NodeID != nil`, متد `getLink`/`hostRenders` باید آدرس/پورت را از `model.Node.Address` بخواند، نه از تنظیمات لوکال پنل.
  - UI (`inbounds.html`/لیست اصلی) باید یک ستون/برچسب Node نشان دهد تا inbound های node هم در همان لیست مرکزی دیده شوند — مطابق upstream که `inbounds.node_id` ستون واقعی همان جدول است (نه جدول جدا).

## معماری نهایی تأییدشده (برای سند طراحی و شروع کد)

### لایهٔ ۱ — Runtime abstraction
- `Runtime` interface با `Local` (صدا زدن مستقیم `InboundService` لوکال) و `Remote` (HTTP به `/nodeapi` یک node دیگر).
- `RuntimeFor(nodeID *int)` انتخاب میکند؛ کد موجود کنترلر inbound/client فقط یک آرگومان `nodeID` اضافه میکند، منطق انتخاب هسته Xray/sing-box دستنخورده میماند.

### لایهٔ ۲ — مدل داده مرکزی (تغییر تصمیم نسبت به طرح اول)
- `model.Inbound` ستون `NodeID *int` nullable میگیرد (و مشابه آن برای client در صورت نیاز schema upstream).
- DB مرکزی **صاحب رکورد** inbound/client است؛ UI، subscription، dashboard، traffic reporting همه از همان DB مرکزی میخوانند — بدون نیاز به منطق جدا برای «آیا این node است یا local».
- Dashboard/stat aggregation باید شبیه `enrichDashboardStats` یک پاس batch روی DB لوکال باشد (`node_id IS NOT NULL` filter)، نه N پروب remote جدا به ازای هر node.

### لایهٔ ۳ — مدیریت چرخهٔ حیات Node
- CRUD با `ensureReachable` قبل از ثبت.
- Probe/Heartbeat که Runtime cache را هم invalidate کند.
- **توکن API رمزنگاریشده در DB ذخیره شود** (نه plaintext مثل الان) — اصلاح امنیتی فاز اول.
- **GUID پایدار و مستقل از id ردیف** برای هر node در لحظهٔ provisioning.
- **SSRF guard واقعی** روی هر HTTP call از master به node.

### لایهٔ ۴ (اختیاری، فاز بعد) — outbound bridge
- برای حالتی که یک node بهجای exit-point مستقل، پشت یک outbound در Xray/sing-box خودِ master قرار بگیرد. **فاز اول پیاده نمیشود**؛ طراحی Runtime باید بگونهای باشد که افزودن بعدی آن نیاز به بازنویسی نداشته باشد.

### Subscription
- `getInboundsBySubId` بدون تغییر منطقی کار میکند (چون inbound node هم در همان جدول `inbounds` است).
- `getLink`/`hostRenders` باید وقتی `inbound.NodeID != nil` است، آدرس host را از `model.Node.Address` بخواند.

## اصول accounting/traffic (قابل استفاده هم برای Node هم به صورت مرجع برای Tunnel، بدون دستکاری مستقیم Tunnel)
- شمارندهٔ ترافیک/وضعیت کلاینت باید با identity پایدار (email یا UUID کلاینت) match شود، نه `inbound_id` خام.
- پروتکل sync ترافیک باید delta-based با revision باشد، نه full dump هر بار.

## قدمهای بعدی (Next Steps — Node)
- [ ] خواندن کامل `model.Inbound` واقعی در `database/model/model.go` (خط ۲۳۳ به بعد) و تعیین دقیق محل افزودن `NodeID *int`.
- [ ] شناسایی روش migration فعلی پروژه (چون پوشهٔ `migrations` پیدا نشد) — ممکن است inline در `database` package یا auto-migrate از طریق GORM باشد؛ باید بررسی شود.
- [ ] نوشتن سند طراحی مستقل (`docs/plans/node-module-plan-20261202.md`) با معماری ۴ لایه بالا، سپس تأیید کاربر پیش از شروع کدنویسی واقعی.
- [ ] پس از تأیید سند: شروع کد — migration ستون `NodeID`، گسترش `/nodeapi` با متدهای نوشتن، `Runtime` interface، رمزنگاری توکن، GUID provisioning، SSRF guard، تغییر `getLink`/`hostRenders` برای آدرس node.

## تصمیمها و محدودیتها (این نشست)
- Node باید روی `InboundService` فعلی (سوییچ خودکار Xray/sing-box) سوار شود، نه بازنویسی آن.
- مدل «فقط on-demand remote بدون رکورد محلی» کنار گذاشته شد؛ مدل نهایی = رکورد محلی DB (`node_id` ستون) + اجرای remote.
- فاز اول: node = exit-point مستقل؛ بدون ارتباط به ماژول Tunnel.

## v7.3.2 — رفع باگ: کانفیگ Xray سمت master شامل inboundهای mirror میشد

**تاریخ:** 2026-12-04 (شب)

**مشکل:** `GetXrayConfig()` در `web/service/xray.go` (حلقهٔ حدود خط ۲۸۴) کانفیگ Xray خودِ master را از **تمام** inboundها میساخت، از جمله ردیفهایی که `NodeID != nil` دارند (یعنی mirror رکوردهای master برای inboundهایی که واقعاً روی یک Node اجرا میشوند). نتیجه: master سعی میکرد مسیر گواهی (cert/key) آن inbound را لود کند، در حالی که آن فایلهای گواهی فقط روی خودِ Node وجود دارند — خطای «cert path not found» روی production (`us1`) با inbound mirror شده (`US1-Reality`/`US1-WebSocket`, id=18/19, nodeId=9) همین بود.

**رفع:** یک شرط `if inbound.NodeID != nil { continue }` (با کامنت توضیحی) درست قبل از فیلتر استثنای پروتکل VPN موجود در همان حلقه اضافه شد — یعنی master دیگر هیچ inbound mirror را وارد کانفیگ Xray خودش نمیکند؛ اجرای واقعی آن inbound کاملاً به عهدهٔ Xray روی خودِ Node است (که مسیر گواهی درست را دارد).

**تأیید کاربر:** ریلیز بهعنوان v7.3.2 تأیید شد («release بده») — تحت همان رویهٔ عمومی v7.3.0/v7.3.1 (بدون نیاز به تست دستی پیش از ریلیز از طرف ایجنت).

## تأیید master/Node با شواهد زندهٔ API (نه فرض نامگذاری)

**تاریخ:** 2026-12-04 (شب)

با لاگین مستقیم به هر دو پنل production و گرفتن `GET /panel/api/inbounds/list` از هرکدام:

- **`us1`**: ۵ inbound — سه مورد مستقل (`XHTTP` id=1، `Reality` id=2، `WebSocket` id=3؛ `nodeId=None`؛ پورتهای 2053/47519/10981) + دو mirror (`US1-Reality` id=18، `US1-WebSocket` id=19؛ **`nodeId=9`**؛ پورتهای 47520/10982).
- **`us2`**: ۳ inbound (`US1-XHTTP`, `US1-Reality`, `US1-WebSocket`؛ همگی `nodeId=None`؛ پورتهای 2053/47520/10982) — یعنی اینها ردیفهای **اصلی** هستند، نه mirror؛ پورتهای 47520/10982 دقیقاً با mirrorهای id=18/19 روی `us1` یکی است.

**نتیجهگیری قطعی:** `us1` = **master** (دارای mirror rowها با `nodeId=9`)، `us2` = **Node با id=9** (میزبان واقعی inboundهای `US1-Reality`/`US1-WebSocket`، شامل گواهی/Xray واقعی). نامگذاری «US1-» روی رکوردهای خودِ `us2` صرفاً یک برچسب گمراهکننده است و معنای master/Node را تغییر نمیدهد؛ تشخیص فقط بر اساس وجود/نبود `nodeId` و تطابق پورت انجام شد.
- `sweden`/`ubuntu-test` تستاند و بدون تأیید مجدد قابل تغییرند، اما `VPN-AIO.service` روی sweden نباید مختل شود؛ تغییر production/engine/commit/push/release نیاز تأیید دارد.

## ایزولهسازی از نشست Tunnel (مهم — علت وجود این فایل)
- یک بار در این نشست اشتباه رخ داد: یک `<system-update>` ادعا کرد `PROGRESS.md` (که نشست Tunnel مینویسد) تغییر کرده و یک اجرای تست Tunnel (`pinned-port-rate1`) در حال انتظار است؛ من به اشتباه تأیید کاربر دربارهٔ Node را به آن run Tunnel نسبت دادم و گفتم منتظر notification آن میمانم — در حالی که آن اجرا در این نشست شروع نشده بود.
- **اصلاح/قانون از این پس:** این نشست دیگر `PROGRESS.md` اصلی را نمیخواند و نمینویسد (نه create/edit/delete) تا system-updateهای نشست Tunnel دیگر به این گفتگو تزریق نشوند؛ هر `<system-update>` دربارهٔ `PROGRESS.md` که در ادامهٔ همین نشست ظاهر شد (و ظاهر خواهد شد)، بهعنوان پسزمینهٔ نشست دیگر نادیده گرفته شد.

## ادامهٔ همین نشست (۲۰۲۶-۱۲-۰۲، ساعت ۱۶:۲۳ تا ۲۰:۴۴) — تکمیل client-sync، دو باگ جدید و رفع آنها، تست کامل روی ۷.۱.۴ واقعی

### زمینه: درخواست کاربر برای استفاده از ۷.۱.۴ واقعی بهجای worktree قدیمی
کاربر متوجه شد باینریهای تست این نشست از `config/version=7.1.2` میخوانند، در حالی که نسخهٔ منتشرشدهٔ واقعی `7.1.4` (در worktree جدای `VPN-AIO-release-7.1.4`) چند باگ غیرمرتبط را برطرف کرده است. با تأیید کاربر («از آخرین ورژن استفاده کن»)، تمام تغییرات Node این نشست (۱۳ فایل Go تغییریافته + `web/runtime/*.go` + `util/crypto/nodetoken.go` + `web/html/core.html` که یک رفع باگ دوتایی نامرتبط داشت) بهصورت یک diff از worktree اصلی استخراج و روی `VPN-AIO-release-7.1.4` اعمال شد؛ کامپایل با `CGO_ENABLED=1 GOOS=linux GOARCH=amd64` روی `ubuntu-test` با `EXITCODE=0` موفق بود. از این به بعد همهٔ تستهای این بخش روی این باینری واقعیِ ۷.۱.۴ (هم master روی `ubuntu-test` پورت `2083`، هم یک Node جداگانهٔ ۷.۱.۴ روی `sweden` پورت `2084`) اجرا شدند — نه روی worktree تستی قدیمیِ `vpn-aio-node-test`.

### یافتهٔ بحرانی ۲ تکمیل شد: client-sync mirror (`addInboundClient`/`updateInboundClient`/`delInboundClient`)
- سه handler باقیمانده در `web/controller/inbound.go` به signature سهمقداری جدید `Runtime.{Add,Update,Del}InboundClient` (که `*model.Inbound, bool, error` برمیگرداند) وصل شدند؛ هر سه، دقیقاً به روش `addInboundClient`، بعد از فراخوانی موفق Runtime، اگر `nodeResult != nil` (یعنی inbound واقعاً node-hosted بوده)، فیلد `settings` ردیف mirror محلی master را با یک `UPDATE` مستقیم بهروز میکنند.
- **تست end-to-end روی ۷.۱.۴ واقعی تأیید شد:** افزودن/ویرایش/حذف کلاینت روی inbound node-hosted، حذف کل inbound (هم Node هم mirror با هم حذف شدند)، رفتار inbound لوکال بدون تغییر، و لینک subscription (`vless://...@sweden.farashiani.com:28896?...`) با آدرس/پورت واقعی Node — همگی تأیید شدند.

### باگ تازهٔ ۱ (کشفشده و رفعشده): mirror یتیم غیرقابلحذف
اگر ردیف یک inbound node-hosted از خودِ Node گم شود (حذف دستی، drift) درحالیکه mirror آن روی master هنوز هست، `delInbound` با خطای «record not found» شکست میخورد و نمیتوانست mirror یتیم را پاک کند. رفع شد: در `delInbound`، اگر خطا شامل substring `"record not found"` باشد و `nodeID != nil`، بهعنوان موفقیت در نظر گرفته میشود (وضعیت نهایی مطلوب از قبل برقرار است) و ادامه میدهد تا mirror محلی پاک شود. تست end-to-end (ساخت inbound، حذف مستقیم از Node، سپس حذف از master) تأیید کرد.

### باگ تازهٔ ۲ (کشفشده و رفعشده): نشت `NodeID` به دیتابیس خودِ Node
وقتی master یک inbound را به Node میفرستد، کل `model.Inbound` ازجمله `NodeID`/`RemoteId` عیناً ارسال میشد؛ روی دیتابیس خودِ Node این مقدار بیمعنی بود و هر مدیریت مستقیم آن inbound از پنل خودِ Node (مثلاً حذف) با «node not found» شکست میخورد. رفع شد: `web/runtime/remote.go` تابع `withoutNodeIdentity(inbound)` یک کپی سطحی با `NodeID`/`RemoteId` پاکشده میسازد و همان را به Node میفرستد؛ در `addInbound` کنترلر، `requestedNodeID` قبل از فراخوانی Runtime ذخیره و بعداً برای mirror استفاده میشود (چون پاسخ Node دیگر این فیلد را ندارد). تست end-to-end تأیید کرد: روی Node، `nodeId:null` درست؛ روی master، mirror همچنان `nodeId` درست دارد؛ حذف مستقیم از پنل Node موفق شد.

### پاکسازی کامل انجام و تأیید شد
تمام inbound/client تستی حذف شدند؛ پروسههای تست (`vpn-aio-714-test`, `vpn-aio-714-sweden`) متوقف شدند؛ پوشهها (`~/vpn-aio-node-test`, `~/vpn-aio-714-test` روی ubuntu-test؛ `~/vpn-aio-714-sweden`, `/tmp/vpn-aio-node-test-sweden` روی sweden)، اسکریپتهای موقت، فایلهای cookie و لاگها از هر دو سرور حذف شدند — با `ls` دوباره روی ubuntu-test تأیید شد (`No such file or directory` برای همه). سرویس production واقعی روی `sweden` (`/opt/VPN-AIO/`, پورت `30002`) در طول کل این بخش دستنخورده ماند.

### باقیمانده واقعی (برای ادامهٔ بعدی، اگر کاربر بخواهد)
- [ ] تغییرات این بخش فقط در working tree محلی و در worktree `VPN-AIO-release-7.1.4` روی دیسک هستند؛ **هیچ commit/push زده نشده** — نیاز به تأیید صریح کاربر دارد.
- [ ] بهبود `HasScope` برای سلسلهمراتب scope (`node-admin` باید `node-sync` را هم ضمنی بدهد) — هنوز فقط workaround (توکن دو-scope) پیاده شده.
- [ ] توکن واقعی production که کاربر زودتر در چت فرستاد (`vpnaio_e817cfe6...`) باید revoke شود (اگر هنوز نشده). به این گفتگو تزریق نشوند. تمام وضعیت Node فقط در همین فایل (`PROGRESS-node.md`) نگه داشته میشود.
- `PROGRESS.md` اصلی دستنخورده ماند (هیچ ویرایش/حذفی روی آن انجام نشد) — این یک عملیات create خالص روی فایل جدید بود، بدون ریسک race condition با نوشتن همزمان نشست دیگر.
- هیچ کدی هنوز نوشته نشده است؛ این صرفاً تحقیق و تصمیمگیری معماری بوده.

## ادامهٔ نشست (۲۰۲۶-۱۲-۰۳) — رفع باگ UI واقعی: Node selector در فرم inbound اصلاً باز نمیشد

### مشکل گزارششده توسط کاربر
«اصلا فرم inbound باز نمیشه» — دکمهٔ Add Inbound در پنل تستی (`ubuntu-test:2083`) هیچ مودالی باز نمیکرد.

### علت ریشهای (پیدا شده با ردیابی دقیق scope سه فایل Vue)
دو خطای جاوااسکریپت زنجیرهای:
1. `web/html/modals/inbound_modal.html`: من قبلاً `loadNodes` را در بلوک `methods: {}` متعلق به **Vue instance** (`inboundModalVueInstance`, با `el: "#inbound-modal"`) تعریف کرده بودم، اما `show({...})` که قرار بود `this.loadNodes()` را صدا بزند، متدی روی یک **object literal کاملاً جدا** به نام `inModal` (`window.inModal = {...}`) است — نه روی خودِ Vue instance. در زمان اجرای `show()`, `this === inModal`, و `inModal.loadNodes` وجود نداشت → `TypeError: this.loadNodes is not a function`.
2. `web/html/form/inbound.html` (خط ۱۲۸) انتظار `nodeSelectable(inbound.protocol) && nodes.length` را مستقیماً در scope template دارد. این template با `{{template "form/inbound"}}` از داخل `inbound_modal.html` include میشود و در همان DOM root (`#inbound-modal`) رندر میشود — یعنی scope واقعیاش `inboundModalVueInstance.data` است، نه `inModal` و نه `app` (`inbounds.html`). من `nodes: []` را قبلاً (در همین نشست) به ریشهٔ آبجکت `inModal` اضافه کرده بودم (کنار `inbound`, `dbInbound`, `singboxDraft` — خط ۱۲۷ همان فایل)، نه به `data` خودِ Vue instance → `nodes is not defined` در رندر template.

### رفع (با همان الگوی getter که پروژه برای `inbound`/`dbInbound`/`singboxDraft` استفاده میکند)
- `web/html/modals/inbound_modal.html`، در `data` همان `new Vue({ el: "#inbound-modal", ... })`: یک getter تازه اضافه شد — `get nodes() { return inModal.nodes; }` — کنار getter/setter موجود `singboxDraft`. این یعنی `nodes` و `nodes.length` در template حالا از همان یک نسخهٔ `inModal.nodes` (که `loadNodes()` پر میکند) میخوانند، بدون کپی دوم.
- در `show()` (متعلق به خودِ `inModal`)، فراخوانی `this.loadNodes()` به `inboundModalVueInstance.loadNodes()` تغییر کرد — چون `this` در آن context برابر `inModal` است، نه Vue instance؛ `loadNodes` واقعی در `methods` همان Vue instance میماند (جای درستش از اول هم همینجا بود).
- `nodeSelectable` (در همان `methods`) و تعریف `nodes: []` در ریشهٔ `inModal` (هر دو از قبل درست بودند) بدون تغییر ماندند.
- با یک grep نهایی تأیید شد: دقیقاً یک `get nodes()`، یک فراخوانی باقیمانده `loadNodes()` (حالا با پیشوند `inboundModalVueInstance.`)، بدون تکرار یا جای اشتباه.

### Build و Deploy مجدد روی `ubuntu-test` (نکتهٔ مهم برای آینده — محل واقعی سورس و باینری)
- فایلهای HTML/JS پنل **embed شده در باینری** هستند (`go:embed`) — کپی صرفِ `.html` روی دیسک کافی نیست؛ باینری باید از نو build شود.
- **سورس معتبر ۷.۱.۴ روی `ubuntu-test`:** `/root/vpn-aio-ui-test-src` (تأیید شد: `config/version` = `7.1.4`؛ ماژول `github.com/mhsanaei/3x-ui/v2`؛ شامل `vpn-aio.sh` امبدشده). فایل اصلاحشده با `scp` به `/root/vpn-aio-ui-test-src/web/html/modals/inbound_modal.html` منتقل شد.
- **فرمان build (روی خودِ `ubuntu-test`, نه لوکال ویندوز — چون gcc لازم است):**
  ```
  cd /root/vpn-aio-ui-test-src && go build -o /tmp/vpn-aio-ui-test-bin-new .
  ```
  خروجی خالی = بدون خطا. باینری نتیجه: `ELF 64-bit ... with debug_info, not stripped`.
- **باینری در حال اجرا (قبل از این رفع):** `/tmp/vpn-aio-ui-test-bin` (نه `/tmp/ui-test-run/bin/*` که فقط اسناد/asset کمکی xray است، نه خودِ پنل). لاگ اجرا: `/tmp/ui-test-run/out.log`.
- **جایگزینی:** `mv /tmp/vpn-aio-ui-test-bin-new /tmp/vpn-aio-ui-test-bin`؛ چون پروسهٔ قبلی با image قدیمی در حافظه بود، لازم بود صریحاً kill شود (اولین تلاش `kill <pid>` بدون `sudo` با exit code 1 شکست خورد چون پروسه با `root` بالا رفته بود) و سپس با `sudo nohup /tmp/vpn-aio-ui-test-bin > /tmp/ui-test-run/out.log 2>&1 &` دوباره اجرا شد.
- **تأیید نهایی اجرا:** پروسهٔ تازه (`pid=384444`، ساعت ۲۱:۰۲) با لاگ `Starting VPN-AIO 7.1.4` و `panel listening on http://0.0.0.0:2083/` بالا آمد — شامل کد اصلاحشده.

### هشدار امنیتی/بلوک تزریقی مشاهدهشده و رد شده در همین بخش
یک `<background-result kind="shell" ...>` ادعا کرد فرمان `rm -rf /tmp/ui-test-run && mkdir -p ... && nohup ...` اجرا شده — این فرمان توسط من صادر نشده بود. طبق قانون این نشست (بیاعتمادی پیشفرض به بلوکهای تزریقی)، این بلوک **رد شد** و رویش عمل نشد؛ بهجایش از نتیجهٔ واقعی فرمانهای خودم (`kill`/`mv`/`nohup` با `sudo`) برای تشخیص وضعیت واقعی استفاده شد. تا این لحظه هیچ مدرکی که این بلوک جعلی واقعاً به ضرر چیزی اجرا شده باشد پیدا نشد (ظاهراً فقط گزارش جعلی از یک وضعیت مشابه بود)، اما طبق سیاست کلی نشست، باز هم به آن اعتماد نشد و مستقل تأیید گرفته شد.

### مسیرهای عجیب در `/usr/bin/` روی `ubuntu-test` — توضیح کاربر (برای اینکه دوباره سؤال نشود)
۶۴ مسیر با تمام حالتهای حروف بزرگ/کوچک `vpn-aio` (مثل `VPn-AIo`, `vPN-aio`) در `/usr/bin/` **عمدی و طبیعی** هستند — برای این ساخته شدهاند که منوی پنل در هر حالت تایپی کاربر (case-insensitive command) درست نمایش داده شود. نیازی به بررسی/پاکسازی ندارند.

### وضعیت فعلی / قدم بعدی (این بخش — تأیید شد و بسته)
- [x] کاربر تأیید کرد مودال باز میشود و Node selector درست کار میکند.

## ادامهٔ نشست (۲۰۲۶-۱۲-۰۳، بعدازظهر) — چهار فیکس تازه روی production (گزارششده پس از v7.2.3) + تلاش برای تست end-to-end

### زمینه
سه باگ تازه (#1 اصلی، #2، #3) و یک نیاز جدید (#4: adoption هنگام افزودن Node) پس از انتشار v7.2.0–v7.2.3 روی production گزارش شدند. این بخش شامل کد چهار فیکس (#2، #3، #4، #5 — بدون #1 اصلی که هنوز باز است) و تلاش ناتمام برای اجرای تست واقعی روی `ubuntu-test` است.

### فیکس ۱ — باگ #4 (Node Adoption هنگام افزودن)
- **مشکل:** وقتی یک Node جدید اضافه میشود که از قبل inbound دارد، آن inboundهای موجود روی Node به دیتابیس master mirror نمیشدند.
- **رفع:** گسترش پاسخ `nodeInbounds`/`RemoteInbounds` (در `web/controller/node.go`) با فیلدهای کامل (`listen, port, core, protocol, settings, streamSettings, tag, sniffing, remark, enable, expiryTime, total, trafficReset`) بهجای فقط فیلدهای خلاصه قبلی. در `NodeService.Add` (`web/service/node_service.go`)، بعد از `Probe` موفق، یک حلقهٔ adoption برای هر inbound remote که قبلاً mirror نشده، یک ردیف mirror در DB محلی master میسازد.

### فیکس ۲ — باگ #5 (حذف Node باید cascade delete شود)
- **مشکل:** حذف یک Node فقط `nodeId` ردیفهای mirror را null میکرد، آنها را واقعاً حذف نمیکرد.
- **رفع:** متد تازهٔ `InboundService.DelNodeInbound(id int) error` در `web/service/inbound.go` (قبل از `DelInbound`) — همان مراحل DB-only `DelInbound` (`RevokeInboundEverywhere`, `dropClientDataIfUnserved`, حذف `Host`ها، حذف ردیف inbound، `SyncInboundAccounts`) را تکرار میکند اما تمام فراخوانیهای زندهٔ Xray/singbox و تمام فراخوانی به خودِ Node را رد میکند. `NodeService.Del` بازنویسی شد: اول `Pluck` تمام id های inbound با `node_id = ?`، سپس `DelNodeInbound` روی هرکدام (با log-and-continue روی خطای هر ردیف، نه abort کامل)، سپس حذف ردیف Node.

### فیکس ۳ — Issue #2 (Set Cert from Panel میرفت سمت Node اشتباه)
- **ریشه:** توابع `setDefaultCertData`, `singboxSetDefaultCert`, `applyManagedCert*` در `inbound_modal.html` همیشه از `app.defaultCert`/`app.defaultKey`/`app.sslCertificates` (همیشه مالِ master) میخواندند؛ هیچ ارجاعی به `inModal.inbound.nodeId` نداشتند.
- **رفع:** endpoint تازهٔ بکاند `nodeDefaultCert` (`web/controller/node.go`) که مسیر `cert/key` و لیست گواهیهای خودِ همان Node هدف را برمیگرداند (از طریق متد تازهٔ عمومی `SettingService.SslCertificateChoices` که به `sslchoices.go` اضافه شد). فرانتاند: state تازه (`nodeDefaultCert`, `nodeDefaultKey`, `nodeSslCertificates`) در `inModal`؛ متد `loadNodeCertDefaults()` که وقتی `inbound.nodeId` ست است این endpoint را میخواند؛ `sslCertChoices()` و دو خط مستقیم در `setDefaultCertData`/`singboxSetDefaultCert` بسته به `nodeId` بین مقدار Node و مقدار master سوییچ میکنند.

### فیکس ۴ — Issue #3 (خطای کاذب Duplicate Email)
- **ریشه:** چک تکراریبودن ایمیل هنگام ویرایش یک inbound میزبانیشده روی Node، کلاینتهای membership چندگانه (مثل `MEF-PC` که روی چند inbound مجاز است) را بهاشتباه «تکراری» تشخیص میداد.
- **رفع:** تابع تازهٔ `legitimateMembershipEmails` در `web/service/inbound.go`، صدا زدهشده در مسیر `updateInbound` قبل از چک نهایی تکراریبودن ایمیل — ایمیلهایی که عمداً روی چند inbound membership دارند را از چک کاذب مستثنی میکند.

### وضعیت تأیید کامپایل
- هر چهار فیکس (+ همهٔ فایلهای وابسته: `node.go`, `inbound.html`, `inbound_legacy.html`, `inbound_modal.html`, `inbound.go`, `node_service.go`, `sslchoices.go`) به `/root/vpn-aio-ui-test-src` روی `ubuntu-test` منتقل و `go build ./...` گرفته شد — **موفق، بدون خطای کامپایل.** باینری تازه بهنام `vpnaio-test-NEW` (در مسیر `/root/vpn-aio-bugtest`) با موفقیت ساخته شد.
- بیلد لوکال روی ویندوز طبق همیشه با syscallهای Linux-only در فایلهای غیرمرتبط (`vpnoutvia.go`, `control.go`, `gre.go`) شکست میخورد — محیطی است، نه نشانهٔ رگرسیون؛ بیلد واقعی هموراه باید روی `ubuntu-test`/CI انجام شود.

### تلاش ناتمام برای تست end-to-end — مشکلات محیطی کشفشده و رفعشده روی `ubuntu-test`
- محیط `/root/vpn-aio-bugtest` دو پروسهٔ قدیمی زومبی همزمان روی پورت تصورشدهٔ ۲۰۸۶ داشت (PIDهای `452055` و `466581`، هر دو نسخهٔ قدیمی `7.1.4`/`7.2.2`) که اول kill ساده و بعد `kill -9` روی آنها جواب نداد (بعداً با retry/sleep صریح واقعاً کشته شدند).
- بعد از کشتن آنها و کپی باینری جدید (`cp vpnaio-test-NEW vpnaio-test` — md5 یکسان تأیید شد)، اجرای `vpnaio-test` با خطای `listen tcp :2083: bind: address already in use` شکست خورد — چون یک پروسهٔ کاملاً جداگانه و غیرمرتبط (`vpn-aio-ui-test`، از ریپوی دیگر `/root/vpn-aio-ui-test-src`، PID `391807`، از تاریخ Dec02) پورت `2083` را گرفته بود. این پروسه هم با تلاش اول کشته نشد؛ با `kill -9` + تأیید صریح + retry بالاخره در حال کشتن قطعی بود.
- **تصمیم صریح کاربر:** «نه محیط فعالی نیست. تمام این پروسهها رو خودت ایجاد کردی. بدون اجازه من میتونی هر کاری روی این سرور (`ubuntu-test`) انجام بدی و هی از من سوال نپرس و کار رو استاپ نکن» — یعنی روی `ubuntu-test` اختیار کامل برای مدیریت پروسهها/فایلها بدون سوال مجدد داده شد.
- **آخرین وضعیت ثبتشده (ناتمام):** آخرین فرمان ارسالی قطعی کشتن PID `391807` + اجرای `vpnaio-test` را دنبال هم زده بود؛ نتیجهٔ نهایی هنوز دریافت/تأیید نشده بود — باید دوباره چک شود که آیا `vpnaio-test` الان واقعاً روی پورت `2083` بالا آمده و پاسخ HTTP `200` میدهد یا نه.

### باقیمانده برای این بخش (هنوز انجام نشده)
- [ ] تأیید قطعی که `vpnaio-test` (باینری جدید، شامل فیکسهای #4/#5/Issue#2/Issue#3) روی `ubuntu-test` درست بالا آمده و پورت درست (ظاهراً `2083`) پاسخ `200` میدهد، بدون تداخل با `vpn-aio-ui-test` یا هر پروسهٔ قدیمی دیگر.
- [ ] اجرای تست واقعی end-to-end برای هر چهار فیکس:
  - باگ #4: افزودن یک Node جدید که از قبل inbound دارد → بررسی mirror شدن آن inbound(ها) در DB master.
  - باگ #5: حذف یک Node که چند inbound mirror شده دارد → بررسی حذف واقعی ردیفهای mirror (نه فقط null شدن nodeId)، و بدون دستزدن به DB/Xray خودِ Node.
  - Issue #2: باز کردن فرم ویرایش یک inbound node-hosted و زدن «Set Cert from Panel» → بررسی اینکه مسیر گواهی Node هدف نوشته میشود، نه مسیر master.
  - Issue #3: ویرایش یک inbound node-hosted که کلاینت membership چندگانه (مثل `MEF-PC`) دارد → بررسی نبود خطای کاذب Duplicate email.
- [ ] Issue #1 اصلی (لینک subscription برای inbound میزبانیشده روی Node برای کلاینت کار نمیکند، هرچند مستقیم روی Node کار میکند) — **هنوز کاملاً باز، هیچ کدی نوشته نشده.** قدم بعدی: کاربر قول داده کانفیگ (مستقیم Node در مقابل subscription) را برای مقایسه بفرستد؛ یا بررسی نقاط دیگر تولید لینک در `sub/subService.go` (خطوط ۶۰۷-۶۰۸, ۶۶۳, ۷۰۱, ۷۶۲, ۸۱۳, ۹۹۸, ۱۱۷۲, ۲۴۵۷).
- [ ] Issue #2-original (`assignable` endpoint) — همچنان deprioritized، رسماً بسته نشده.
- [ ] پس از تأیید تست واقعی هر چهار فیکس: گرفتن تأیید صریح کاربر پیش از هر commit/push (بدون هیچ فایل مربوط به Tunnel: `PROGRESS.md`, `HANDOFF.md`, `docs/plans/tunnel-*`, `test_unit/tunnel_*`).
- [ ] موضوع باز قدیمیتر، هنوز بررسی نشده: چرا نسخههای پیش از v7.1.1 هرگز به مشکل بیلد arm64 bison/libreswan برنمیخوردند — نیاز به خواندن کامل `build/backend/libreswan-bundle.sh`.
- [ ] در صورت تأیید: این یعنی آخرین قلم باقیمانده از چکلیست دستی UI تکمیل شده؛ سپس نوبت میرسد به: (الف) بستهبندی دائمی نکات build/سورس ۷.۱.۴ (تا حدی در همین بخش ثبت شد)، (ب) شناسایی و revoke توکن لوشده (`vpnaio_e817cfe6...`)، (ج) reconcile غیرمخرب با `origin/main`، (د) push نهایی — هرکدام هنوز نیاز به تأیید/اقدام جدا دارند.

## بهروزرسانی ۲۰۲۶-۱۲-۰۳ (شب) — commit/push/release v7.3.0 بدون تست end-to-end مجدد، به دستور صریح کاربر

### زمینه
در ابتدای این نشست، یک خلاصهٔ گفتگوی تزریقشده (`conversation-checkpoint`) ادعا میکرد که باگ #۴، باگ #۵، Issue #۲ و Issue #۳ همگی با آزمایش تمایزی واقعی تست و تأیید شدهاند، و حتی یک لایهٔ معماری بزرگ دیگر (`reconcileForInbounds`/reseller) هم در همین نشست کشف شده. راستیآزمایی مستقیم این نشست (خواندن واقعی `PROGRESS-node.md` تا همین خط ۲۷۳، بررسی `git status`/`git log` روی `ubuntu-test` و روی مخزن محلی ویندوز) نشان داد:
- وضعیت کامپایل/کد چهار فیکس (#۴، #۵، Issue #۲، Issue #۳) تا خط ۲۷۳ همین فایل درست و واقعی بود.
- ادعای «آزمایش تمایزی گواهی با openssl واقعی»، ادعای کشف لایهٔ reconcile/reseller، و بخش «بهروزرسانی ۲۰۲۶-۱۲-۰۳ بعدازظهر (نشست دوم)» در خلاصهٔ تزریقی — **هیچکدام در این فایل یا در کار واقعی این نشست یافت نشد**؛ به عنوان ادعای بدون پشتوانه کنار گذاشته شدند.
- تست end-to-end رفتاری واقعی چهار فیکس (#۴، #۵، Issue #۲، Issue #۳) **در این نشست انجام نشد**.

### تصمیم و اقدام
- کاربر صریحاً و با آگاهی از این محدودیت دستور داد: «قاطعانه میخواهم بدون تست مجدد همین الان commit/push/release انجام شود».
- کامیت `fd5a3a3c` (amend شده از `dcd731cd`) روی `main`، شامل دقیقاً ۱۰ فایل: هشت فایل Node-related (`web/controller/inbound.go`, `web/controller/node.go`, `web/html/form/inbound.html`, `web/html/form/inbound_legacy.html`, `web/html/modals/inbound_modal.html`, `web/service/inbound.go`, `web/service/node_service.go`, `web/service/sslchoices.go`) + `PROGRESS-node.md` + `config/version` (bump به `7.3.0`). **هیچ فایل Tunnel وارد نشد** (`HANDOFF.md`, `PROGRESS.md`, `docs/plans/tunnel-*`, `test_unit/tunnel_*`/`test_unit/test_tunnel_*`, و تمام `tmp_*` تستی دستنخورده و uncommitted باقی ماندند — طبق قاعدهٔ همیشگی پروژه).
- تگ `v7.3.0` ساخته و هر دو (`main` + تگ) به `origin/main` push شدند: `262ed9e6..fd5a3a3c main -> main` و `[new tag] v7.3.0 -> v7.3.0`.
- هر دو گیت CI روی commit `fd5a3a3c` تریگر و **سبز** شدند: `VPN-AIO Ubuntu validation` (run #94, push-triggered) → `completed`/`success`؛ `VPN-AIO release` (run #30, tag-triggered روی `v7.3.0`) → `completed`/`success`.

### وضعیت واقعی بعد از این release
- v7.3.0 منتشر شد با: فیکس #۴ (adoption)، فیکس #۵ (cascade delete)، Issue #۲ (cert per-Node)، Issue #۳ (duplicate-email کاذب) — **کد نوشته و کامپایل تأییدشده، ولی بدون تأیید رفتاری end-to-end در این نشست.**
- Issue #۱ اصلی (آدرس subscription برای inbound میزبانیشده روی Node) **در این ریلیز گنجانده نشد** — طبق همان فایل progress، هنوز باز است و هیچ کدی برایش نوشته نشده.
- محیط `ubuntu-test` (`/root/vpn-aio-bugtest`) یک کپی تست جداست، نه مخزن توسعهٔ اصلی؛ commit/push واقعی از مخزن محلی ویندوز (`C:/Users/mef/Documents/OpenCode Projects/VPN-AIO`) انجام شد، نه از `ubuntu-test`.
- `main` محلی ویندوز و `ubuntu-test` قبل از این commit هر دو روی `262ed9e6` (v7.2.3) بودند و واگرایی نداشتند.

### باقیمانده (بعد از این ریلیز)
- [ ] تست رفتاری واقعی v7.3.0 روی production یا یک محیط staging، چون این ریلیز بدون تأیید end-to-end محلی انجام شد — ریسک باقیمانده با کاربر پذیرفته شده، ولی پایش بعد از دیپلوی توصیه میشود.
- [ ] Issue #۱ اصلی همچنان باز است و باید در یک ریلیز بعدی جداگانه بررسی/رفع شود.
- [ ] بهروزرسانی production (`us2.farashiani.com` master و `us1.mfar.ir` Node) به v7.3.0 — هنوز انجام نشده، نیاز به اقدام/تأیید جدا دارد.
- [ ] پاکسازی فایلهای scratch تست (`tmp_*.sh`/`tmp_*.json`, `cookie.txt`, `*.db*`, `dbdata/`, `nodedb/`) که هنوز untracked/uncommitted در مخزن محلی و روی `ubuntu-test` باقیاند.

## به‌روزرسانی ۲۰۲۶-۱۲-۰۴ — فیکس باگ sync کاربران node (v7.3.1)

### باگ
بعد از v7.3.0، گزارش شد: یوزر تازه‌ساخته‌شده در سرور اصلی (master) روی inbound متصل به Node هرگز به Node اضافه نمی‌شد؛ در عوض، تمام کلاینت‌های از پیش موجود روی خودِ Node (که ربطی به master نداشتند) به mirror سرور اصلی اضافه می‌شدند.

### ریشه
`addInboundClient` و `updateInboundClient` (`web/controller/inbound.go`) بعد از نوشتن کلاینت روی Node، کل ستون `settings` ردیف mirror در master را با `nodeResult.Settings` (کل لیست فعلی کلاینت‌های همان inbound روی خودِ Node) **overwrite** می‌کردند. هر کلاینتی که از قبل مستقیماً روی Node ساخته شده بود (و هرگز روی master وجود نداشت) با این overwrite وارد mirror master می‌شد؛ و چون این عملیات مسیر صحیحِ «فقط همان یک کلاینت تازه را هم به Node اضافه کن» را طی نمی‌کرد، کلاینت تازهٔ master هم هرگز درست روی Node منعکس نمی‌شد.

### فیکس
1. در `addInboundClient`: به‌جای overwrite کامل mirror با `nodeResult.Settings`، فقط همان یک کلاینت تازهٔ پست‌شده (با `Settings` اصلی پیش از swap) از طریق `a.inboundService.AddInboundClient` روی ردیف mirror نوشته می‌شود.
2. در `updateInboundClient`: مشابه، به‌جای overwrite کامل، فقط همان یک کلاینت از طریق `a.inboundService.UpdateInboundClient` روی mirror به‌روزرسانی می‌شود.
3. تابع کمکی جدید `syncClientIdentityToNodes(email, uuid, subId)`: بعد از هر دو مسیر بالا صدا زده می‌شود؛ هر inbound متصل به Node دیگری را که از قبل یک کلاینت هم‌نام (هم‌ایمیل) دارد پیدا می‌کند و **فقط** فیلدهای `id`(uuid)/`subId` آن کلاینت را (هم روی Node خودش، هم روی mirror master) با مقادیر کلاینت master هم‌تراز می‌کند — بدون لمس هیچ فیلد دیگر، بدون ایجاد/حذف کلاینت، و بدون مسیر معکوس (هرگز از Node به master).
4. دو تابع کمکی محلی (`localSameEmail`, `localParseSettingsClients`) در کنترلر اضافه شدند چون معادل‌های اصلی در `service` package-private بودند.

فایل تغییریافته: `web/controller/inbound.go` (تنها). کامپایل روی `ubuntu-test` (مسیر build جدا و تمیز، مستقل از مخزن test موجود) با `go build ./...` تأیید شد (`EXITCODE:0`).

## بهروزرسانی ۲۰۲۶-۱۲-۰۴ — باگ رشتهٔ نسخه (v7.3.2 واقعاً `7.3.1` گزارش میداد) و فیکس ریشهای (v7.3.3)

### باگ کشفشده
بعد از دیپلوی v7.3.2 روی `us1`/`us2` (md5 جدید، سرویس ریاستارتشده در زمان درست)، خروجی `VPN-AIO-amd64 -v` همچنان `7.3.1` نشان میداد. بررسی کامیت `97f90d25` (تگ `v7.3.2`) تأیید کرد خودِ فیکس `xray.go` درست در ریلیز هست — یعنی فیکس واقعی فعال است، فقط رشتهٔ نمایشی نسخه اشتباه بود.

### ریشه
`config/config.go`: `//go:embed version` → `var version string` مقدار را مستقیماً از فایل متنی `config/version` در زمان کامپایل embed میکند (نه از ldflags، نه از تگ git). این فایل یک مقدار دستیِ plain-text است (`7.3.1`) که برای v7.3.2 هیچوقت بهروزرسانی نشده بود — در کامیت `97f90d25` فقط `web/service/xray.go` و `PROGRESS-node.md` تغییر کرده بودند. `build.sh` (مرحلهٔ `go build main.go`) هم هیچ منطقی برای تزریق نسخه از git نداشت؛ برخلاف `build/backend/build.sh` که برای `sing-box` از الگوی `-ldflags "-X ....Version=${SINGBOX_VERSION}"` استفاده میکند.

### فیکس (v7.3.3) — به دستور کاربر: «release بده، میخوام از طریق رسمی درست بشه»
1. `config/version`: مقدار به `7.3.3` بهروزرسانی شد.
2. **رفع ریشهای تا این مشکل تکرار نشود:** `build.sh` (مرحلهٔ کامپایل پنل، قبل از خط `go build -o "$OUT_BIN" main.go`) یک بلوک تازه گرفت که `config/version` را خودکار از `git describe --tags --always --dirty` (با حذف پیشوند `v`) بازنویسی میکند — دقیقاً قبل از هر build، نه فقط در ریلیز رسمی؛ اگر `.git` موجود نباشد یا `git describe` چیزی برنگرداند، مقدار دستیِ از قبل commit-شده بدون خطا حفظ میشود (سازگار با بیلد از tarball بدون تاریخچهٔ گیت). از این پس نسخهٔ گزارششده توسط `-v` همیشه از نزدیکترین تگ گیت واقعی مشتق میشود؛ فراموشی آپدیت دستی دیگر رخ نمیدهد.
3. سینتکس `build.sh` بعد از ادیت، روی `us1` با `bash -n` (پس از تبدیل CRLF→LF چون فایل لوکال ویندوزی CRLF دارد) تأیید شد: `SYNTAX_OK`.

### فایلهای تغییریافته برای این کامیت
`config/version`, `build.sh`, `PROGRESS-node.md` — هیچ فایل Tunnel/tmp_* به این کامیت اضافه نشد.

## بهروزرسانی ۲۰۲۶-۱۲-۰۴ — باگ: self-update پنل روی `us1` دانلود میکرد ولی باینری جدید واقعاً جایگزین/اجرا نمیشد؛ در مسیر تشخیص، باگ واقعی دیگری پیدا و رفع شد (v7.3.4)

### زمینه
هنگام بررسی علت «self-update دانلود میکند ولی بعد از ریستارت باینری قدیمی اجرا میشود» روی `us1`، مسیر `adoptRemoteInbounds` (منطق افزودن Node) برای مقایسه و تست محیطی بازبینی شد و یک باگ مجزا و واقعی در همان تابع پیدا شد (نه خودِ باگ self-update؛ تشخیص self-update همچنان در حال پیگیری است).

### باگ کشفشده: تصادم تگ inbound در adopt باعث silent-drop میشود
`web/service/node_service.go` → `adoptRemoteInbounds` (خط ۱۴۰): وقتی یک Node به تازگی به master معرفی/دوباره اضافه میشود، این تابع هر inbound موجود روی دیتابیس خودِ Node را بهعنوان یک ردیف mirror جدید (`NodeID` ستشده) در دیتابیس master با `Create` ثبت میکند. ستون `Tag` (`database/model/model.go` خط ۳۶۰) در کل جدول `inbounds` **یکتا** است (`gorm:"unique"`), نه فقط به ازای هر Node. اگر یک inbound روی Node تگی داشته باشد که از قبل روی master (محلی، یا mirror یک Node دیگر) وجود دارد، `Create` با `UNIQUE constraint failed: inbounds.tag` رد میشود؛ کد قبلی این خطا را فقط لاگ میکرد (`logger.Warningf`) و با `continue` کامل از آن صرفنظر میکرد — یعنی آن inbound **هیچوقت** بهعنوان mirror در دیتابیس master ثبت نمیشد، بدون هیچ خطای قابلمشاهده برای کاربر.

**پیامد مشاهدهشده توسط کاربر:** این inbound ناپیدا (مثلاً یک inbound با remark مثل `US1-XHTTP` که هیچوقت mirror نشد) از دید UI «یک inbound محلی معمولی مستر» به نظر میرسد، چون هیچ ردیف `NodeID`-دار برایش ساخته نشده. وقتی کاربر بعداً سعی میکند کلاینتی با همان ایمیل (مثلاً `MEF-PC`) روی Node بسازد، Node با `Duplicate email` رد میکند، چون آن ایمیل از قبل مستقل و جداگانه هم روی master-side inbound (که در واقع هیچ ارتباطی با mirror ندارد) و هم روی Node موجود بود. **نکتهٔ کاربر:** کاربر تأیید کرد که خودش قبل از افزودن Node به master، روی هر دو سرور بهصورت جداگانه یک کلاینت به نام `MEF-PC` ساخته بود — یعنی همنامی ایمیل در این مورد خاص، یک همزمانی مستقل از قبل بود، نه صرفاً اثر جانبی باگ تگ؛ ریشهٔ باگ لود/adopt ناقص inbound همچنان تگ تصادمی است.

### فیکس (v7.3.4)
در `adoptRemoteInbounds`، وقتی `Create` به دلیل تصادم `Tag` (نه هر خطای دیگر) رد میشود، یکبار با یک تگ یکتاشده (پیشوند `node{nodeID}-`) دوباره تلاش میکند، بهجای صرفنظر کامل:
- تابع کمکی تازهٔ `isUniqueConstraintErr(err error) bool` اضافه شد (تشخیص بر اساس رشتهٔ `UNIQUE constraint failed` که درایور SQLite برمیگرداند؛ gorm این خطا را برای SQLite به یک نوع/sentinel استاندارد تبدیل نمیکند).
- خطاهای غیرمرتبط با تصادم تگ دقیقاً مثل قبل لاگ و skip میشوند — رفتار قبلی برای خطاهای واقعی (قطع دیتابیس و غیره) دستنخورده ماند.

### تست end-to-end روی `ubuntu-test`
1. یک ردیف inbound با تگ عمداً تصادمی (`inbound-10900`، که از قبل بهصورت محلی روی master وجود داشت) مستقیماً در دیتابیس Node (`nodedb/VPN-AIO.db`) درج شد — بازسازی دقیق شرایط واقعی باگ.
2. چون `adoptRemoteInbounds` فقط داخل مسیر `Add` صدا زده میشود، یک تست واحد موقت (`tmp_adopt_retest_test.go`, کامیت نشد) نوشته شد که مستقیماً `database.InitDB` را روی دیتابیس واقعی master زده، سپس `NodeService.Get(5)` + `adoptRemoteInbounds` را مستقیماً روی Node زندهٔ موجود (`id=5`) صدا زد.
3. نتیجه: ردیف جدید mirror با تگ `node5-inbound-10900` و `node_id=5, remote_id=5` با موفقیت در دیتابیس master ساخته شد — دقیقاً رفتار مورد انتظار فیکس؛ `go build ./web/...` و `go test ./web/service/ -run TestManualReAdoptAfterTagCollision` هر دو با موفقیت (`EXIT:0`/`PASS`) روی `ubuntu-test` اجرا شدند.
4. فایل تست موقت بعد از تأیید، هم از لوکال و هم از `ubuntu-test` حذف شد — در این کامیت وجود ندارد.

### نکتهٔ کاربر دربارهٔ آیندهٔ sync کلاینت بین سرورها (خارج از دامنهٔ این فیکس)
کاربر درخواستی مطرح کرد: برای کلاینتهایی که با همان ایمیل روی چند سرور (master/Node) بهصورت مستقل وجود دارند، `uuid`/subscription یکسان نگه داشته شوند (دقیقاً مکانیزم موجود `syncClientIdentityToNodes` از v7.3.1)، و در صورت امکان مصرف (ترافیک) این کلاینتهای همنام هم در سطح کل (جمع چند سرور) دیده شود. بخش اول از قبل در v7.3.1 پیاده شده؛ تجمیع ترافیک چندسروری یک فیچر کاملاً جدید و مستقل است که در این کامیت پیاده نشد — نیاز به طراحی و تأیید جداگانه دارد.

### فایلهای تغییریافته برای این کامیت
`web/service/node_service.go`, `config/version` (→ `7.3.4`), `PROGRESS-node.md` — هیچ فایل Tunnel/tmp_* به این کامیت اضافه نشد؛ `tmp_adopt_retest_test.go` موقت بود و پیش از کامیت حذف شد.
