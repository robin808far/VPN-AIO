# نقشهٔ راه ماژول تونل VPN-AIO

تاریخ: **2026-11-29**
آخرین به‌روزرسانی طرح: **2026-11-30**؛ گیت‌های qualification و برنامهٔ مرحله‌ای Linux/Linux و MikroTik/Linux روشن‌تر شده‌اند. Diagnostic v3 C-TUNNEL نیز در کپی disposable اجرا و evidence محلی حفظ شد؛ هیچ آزمون روی سرویس live یا production انجام نشد. r2 و پیگیری conntrack قبلاً پایان یافته‌اند؛ contract ذخیره‌سازی Tunnel در checkout فعلی اضافه شده، اما UI/runtime/install/provisioning هنوز پیاده‌سازی نشده‌اند.
وضعیت: **طرح و POC ایزوله؛ هیچ پیاده‌سازی runtime محصول، نصب production یا انتخاب نهایی engine انجام نشده است. نیازمندی‌ها در 2026-11-29 دوباره به‌روزرسانی شدند. contract مدل/CRUD/API ذخیره‌سازی موجود است.**
پژوهش هشت مخزن: [بررسی فنی پروژه‌های تانل](tunnel-repositories-review-20261128.md)
شواهد POC: [نتایج آزمون‌های ایزوله](tunnel-poc-results-20261129.md)؛ build و آزمون واقعی روی `ubuntu-test` انجام شده، انتخاب engine و qualification MikroTik هنوز کامل نیست.

نتیجهٔ تاریخی r2: `2026-11-29T21:58:53–22:14:58 UTC`، ۹۶۵s، چهار exit صفر، ۵۶ پیام PASS/صفر FAIL/سه SKIP؛ آرشیو SHA256 `8cedd461ba74279cf87667f0dd31e0b6720dd51186bf2d2cdfeea257ee540f07`. حذف root در خروجی ابزار قبلی تأیید شده؛ `attempt-2/cleanup-final.log` محلی وجود ندارد. علت شکست guard تاریخی همچنان باز است.

Diagnostic C-TUNNEL v3 روی کپی disposable از pinned HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37`، assertion اصلی را نگه داشت و per-stream bytes/errors، server read totals و ACKهای تولید/ارسال/دریافت را در ابتدا/انتهای window ثبت کرد. ۱۰ case اجرا شد: ۸ PASS و ۲ FAIL؛ sequence اصلی و یک تکرار چهار-stream/پنجرهٔ کوتاه fail شدند، تک-stream کوتاه و چهار-stream بلند هرکدام ۳/۳ PASS شدند. در failureها receiver read محدود و client ACK داخل window صفر بود و در پایان `EOF`/`broken pipe` ثبت شد؛ علت/fix engine هنوز ثابت نشده است. evidence و cleanup در گزارش POC ثبت شده‌اند.

GitHub `v7.1.2` release و release workflow موفق‌اند. Ubuntu validation run `46241885596` با attempt 2 success شد، اما commit قدیمی را اجرا کرد؛ بنابراین فایل محلی اصلاح‌شدهٔ `test_unit/Containerfile` هنوز در CI آزموده نشده است. apt update/install اصلاح‌شده و image lifecycle روی disposable `sweden` پاس شدند؛ entrypoint در container بدون network و با capability لازم اجرا شد و ۲۹/۲۹ check پاس کرد. این نتیجه container-userland است، نه kernel/systemd qualification.

پیگیری conntrack روی `ubuntu-test` از `2026-11-29T23:18:26Z` تا `23:38:37Z` با چهار exit صفر، ۵۷ PASS/۰ FAIL/یک SKIP AES-GCM تمام شد. sold-port accounting/counter reload پاس شدند؛ benchmark loss با `NT_BENCH=1` اجرا و throughput ثبت شد. آرشیو SHA256 `d4475f2cd881b9472c2b4596f46822a62e3816c57a55345666ee731ac4cd7cb1` local verify، normalized audit diff و guarded cleanup شده است. MikroTik/دو میزبان، AES-GCM روی CPU سازگار، علت guard، OpenConnect user-plane و انتخاب engine بازند؛ فقط contract ذخیره‌سازی مستقل Tunnel در کد وجود دارد.

## ۱. تصمیم‌ها و نیازمندی‌های قطعی فعلی

وضعیت جاری qualification، جایگزین قدم‌های تاریخی بالا: suite یکپارچهٔ CPU-correct r2 با fixture `48AAC5C3860C110B3EA4B172BA15C4C1D94F6CCB6740016ED8CE588130FE9EAD` و guard بدون baseline اضافی، از `2026-11-29T21:58:53+00:00` تا `2026-11-29T22:14:58+00:00` (۹۶۵s) با خروج صفر wrapper/harness/filter/audit به انتها رسید؛ ۵۶ پیام PASS، صفر FAIL و سه SKIP صریح ثبت شد، نه ۵۶ تست مستقل. شواهد آرشیو/۱۲ فایل manifest با SHA256 `8cedd461ba74279cf87667f0dd31e0b6720dd51186bf2d2cdfeea257ee540f07` محلی تأیید شد؛ حذف root فقط در خروجی ابزار قبلی در `22:19:01 UTC` تأیید شده و فایل محلی `attempt-2/cleanup-final.log` موجود نیست. این ادامه سرور را دوباره بررسی نکرد و آزمون/cleanup تازه‌ای اجرا نشد. تلاش اول exit126 خطای staging بود و قبلاً بسته شد؛ shell/rootهای پایان‌یافته تکرار نشوند.

در r2 نخست سه SKIP بود: NeoObfs AES-GCM روی CPU فاقد AES، benchmark loss اختیاری، و sold-port accounting بدون conntrack. اجرای پیگیری conntrack benchmark و sold-port assertions را پاس کرد؛ تنها AES-GCM SKIP ماند. آرشیو پیگیری local verify شد، audit نرمال‌شده بررسی و cleanup guarded هر دو root تأیید شد. diagnostic C-TUNNEL خام انجام شده اما udpmux چهار-stream کوتاه‌پنجره نوسان دارد. گیت‌های باز و ترتیب آزمون پیشنهادی در بخش ۱۱ آمده‌اند؛ نتایج تفصیلی در گزارش POC و `PROGRESS.md` است.

- محصول یک سرویس تونل بین سرورهاست و باید **L2، L3 و port forwarding** را پوشش دهد.
- L2 باید با **MikroTik و Linux** سازگار باشد؛ این شرط interop باید با topologyهای واقعی و آزمون دوطرفه تأیید شود، نه فقط با نام یک protocol در UI.
- هدف نهایی کاربر پوشش کامل tunnel typeها/protocolهای واقعی با engineهای به‌روز است؛ این هدف به معنی ادعای سازگاری با تمام نام‌های README در نسخهٔ اول نیست. capability و interop استاندارد هر مورد باید ثبت و جداگانه qualify شود.
- یک سرور ایران می‌تواند به چند سرور خارج وصل باشد. tunnelهای هر مقصد مستقل‌اند و می‌توانند engine، پروتکل، تنظیمات و چرخهٔ عمر متفاوت داشته باشند.
- جهت **direct** و **reverse** لازم است؛ باید روشن باشد کدام سر، اتصال data plane را آغاز می‌کند. این با جهت عبور ترافیک کاربر یکی نیست.
- نسخهٔ اول **load balancing ندارد**. طراحی داده و API نباید active/backup را به تک‌مسیر ثابت محدود کند؛ فعلاً مسیر اصلی و فهرست مسیرهای جایگزین کافی است. اجرای هم‌زمان چند مسیر و تقسیم بار خارج از scope است.
- مصرف هر tunnel و port برای **مانیتورینگ** ثبت شود؛ quota روی خود tunnel/port نیاز نیست. quota کاربران و inboundها در VPN-AIO کاملِ خارج اعمال می‌شود. الزام قبلی سقف سرعت tunnel/port همچنان برقرار است و از quota جداست.
- در پنل کامل، ماژول در **Core Settings** به‌صورت core مستقل نصب/حذف می‌شود. ورودی Tunnel در sidebar فقط وقتی نصب و قابل استفاده است نشان داده می‌شود.
- بعد از نصب VPN-AIO هم مدیر می‌تواند ماژول را از وب نصب کند؛ حذف آن باید قبل از پاک‌کردن فایل‌ها، وجود tunnelها را بررسی و برای تعیین تکلیف آن‌ها تأیید صریح بگیرد.
- برای سرور خارج دو روش bootstrap لازم است: (۱) نصب از راه دور با SSH، (۲) دستور enrollment کوتاه‌عمر که مدیر روی سرور اجرا می‌کند.
- **ایران:** بدون نصب کامل VPN-AIO، نسخهٔ **Tunnel-only** اجرا شود: کنترل‌کننده و همان پنل/ظاهر اصلی با Dashboard، Core Settings، Panel Settings و بخش Tunnel؛ سایر ماژول‌های VPN نصب/ارائه نشوند.
- **خارج:** نصب کامل VPN-AIO با تمام ماژول‌ها الزامی است؛ inboundها و کاربران VPN در همین پنل/سرور خارج تعریف و مدیریت می‌شوند و کاربر نهایی از مسیر سرور خارج و تونل به inboundهای خارج متصل می‌شود. حالت خارجِ agent-only جایگزین نیازمندی فعلی نیست.
- wizard وب باید با shell، RTL، دسترسی و الگوهای فعلی VPN-AIO هماهنگ باشد و ساخت را با تست، پیش‌نمایش و وضعیت مستقل هر دو سر ساده کند.
- **نام‌گذاری پنل:** در فهرست، wizard، جزئیات، گزارش‌ها و APIهای نمایشی، از نام خود تونل/نوع تونل/پروتکل یا نام دلخواه مدیر استفاده شود (برای نمونه EoIP، GRETAP، VXLAN، GRE، WireGuard، TCP/TLS). نام یا برند مخزن/پروژهٔ سازنده نباید به‌عنوان نام تونل یا در UI، پاسخ API مصرفی پنل، منو، هشدار یا متن راهنما دیده شود. مدل داخلی ممکن است engine را برای پشتیبانی/تشخیص خطا نگه دارد، اما این شناسه به رابط کاربر نشت نکند.
- کاربر مجوز جداگانه برای **Kariz، TunTunnel و Overal-Tun** را اعلام کرده و تصریح کرده لازم نیست نامه/حدود مجوز کنار رکورد dependency نگهداری شود. LICENSEهای upstream و dependencyها همچنان باید رعایت شوند؛ نگهداری سند grant به‌عنوان gate این طرح لازم نیست.
- کاربر دسترسی SSH را با aliasهای `ssh sweden` و `ssh ubuntu-test` اعلام و اجرای کامل تست‌ها روی هر دو را مجاز کرده است. در به‌روزرسانی اولیهٔ نیازمندی‌ها هیچ SSH یا آزمونی اجرا نشد؛ POC بعدی روی `ubuntu-test` انجام شد و `sweden` دست‌نخورده ماند. اجرای بعدی باید با snapshot/rollback و جداسازی تست‌ها از سرویس‌های موجود انجام شود.

## ۲. مدل محصول: جدا نگه‌داشتن مفهوم‌ها

در UI و API، این مفهوم‌ها صریح و جدا باشند:

1. **Tunnel group / جفت دو سر:** رابطهٔ مدیریتی کنترل‌کنندهٔ Tunnel-only ایران و سرور کامل VPN-AIO خارج، شناسهٔ ثابت، capability/version هر دو سر و وضعیت synchronization.
2. **Path / مسیر شبکه:** یک data path با engine، جهت dial، carrier، رمزنگاری، endpointها و تنظیمات مختص خودش.
3. **Tunnel kind:** خروجی L2 bridge، L3 routed interface یا اتصال L4/port forwarding. L2/L3 ساخت interface و route است؛ forwarding سرویس یک مفهوم دیگر است.
4. **Port mapping:** protocol ورودی TCP/UDP، listen، target/port مقصد، حالت حفظ IP و limit/accounting. این تنها شکل ترافیکی نیست که L2/L3 interface حمل می‌کند.
5. **Carrier:** بستر بین دو host، مثلاً UDP/TCP/TLS/WS/ICMP. نام‌هایی که فقط framing شبیه QUIC/OpenVPN دارند نباید به‌عنوان implementation استاندارد یا سازگاری با client آن پروتکل نمایش داده شوند.

گروه داده در MVP برای هر مقصد جداست. مدل امکان چند `path` را از آغاز نگه می‌دارد، با یک primary و ترتیب standby؛ load-balancing policy یا چند مسیر active تعریف/اجرا نمی‌شود.

## ۳. هدف معماری

### ماژول به‌عنوان core اختیاری

- ردیف مستقل، مثلاً `tunnel`, در `web/service/corecatalog.go`: metadata، backend، binaries/bundle، kernel prerequisites، config roots، runtime state و uninstall ownership. `GetCoresStatus()` در `web/service/core.go` نیز فهرست status را explicit می‌سازد؛ `CoreOption.Inbounds` شمار inboundهای VPN در DB است، نه tunnel. status/count/health tunnel باید مستقل و با resourceهای خودش ثبت شود.
- «نصب‌شدن core» و «وجود tunnel فعال» دو state جدا هستند. Sidebar بر اساس install state همان core ساخته می‌شود؛ route/API و صفحه علاوه بر نصب همچنان server-side permission/auth دارند. در پنل فعلی sidebar داخل shell است و soft navigation آن را بین routeها نگه می‌دارد؛ پس بعد از موفق‌شدن install باید status دوباره load و navigation refresh شود (یا پس از نصب shell reload شود) تا منوی تازه بی‌نیاز از logout/relogin نمایان شود.
- **ریسک واقعی provisioning فعلی:** `CoreController.provision` به `StartProvision` می‌رسد. انتخاب خالی در `StartProvision`/`runProvisionSteps` یعنی «همهٔ installable cores». `runProvisionSteps` حتی برای یک core انتخابی، modprobe و بازنویسی `/etc/modules-load.d/vpn-aio.conf`، `ip_forward`، rp_filter drop-in، firewalld، نصب احتمالی `nftables`/`iproute2` و `migrateFromSystemd()` را انجام می‌دهد. سپس `StartProvision` مقدار global `vpnProvisioned=true` را ثبت و بی‌قید تمام `InitL2tp/Pptp/OpenVpn/Ocserv/Sstp/Ikev2` و `RestartXray(true)` را اجرا می‌کند. ماژول Tunnel نباید selection خالی بفرستد یا این side effectها را بگیرد؛ provision باید explicit و feature-scoped شود.
- نصب Core فعلی `vpnProvisioned=true` را ثبت می‌کند و inbound creation هم `IsProvisioned()` را می‌سنجد. پس نصب tunnel-core به‌تنهایی ممکن است گیت «VPN backend آماده است» را اشتباهاً باز کند؛ این flag باید برای Tunnel-only/تک‌ماژول معادل provisioned بودن کل VPN-AIO تلقی نشود و stateهای آماده‌سازی از هم تفکیک شوند.
- shared requirements به شکل owner/reference-count ثبت شوند: daemon/binary، kernel module، config directory، systemd unit، port، interface، subnet، firewall table/rule و sysctl. uninstall فقط resourceهای ثبت‌شدهٔ خود ما را آزاد کند و تا وقتی tunnel تعریف/درحال‌استفاده است core را پاک نکند.
- Core Settings نصب state را از `provisionedProtocols`/catalog می‌گیرد. Sidebar فعلی با `templatePerms` فقط permissions را render می‌کند و Core install state را نمی‌داند؛ `/panel/*` و Core API routes نیز permission middleware دارند. پس menu فقط بعد از installed/enabled state نمایش داده شود و خود page/API نیز سروری محافظت شوند.
- sidebar بخشی از shell ماندگار است؛ `softnav.js` body/page scripts را عوض می‌کند و shell/sidebar را نگه می‌دارد. پس از نصب async باید Core status و navigation refresh شوند یا shell به‌شکل کنترل‌شده reload شود تا منوی جدید دیده شود. پاسخ‌های صفحه private cache دارند؛ cache/prefetch هم باید با تغییر وضعیت هماهنگ شود.
- `provisionedProtocols` منبع وضعیت ثبت‌شدهٔ Coreهاست؛ Core uninstall فعلی تعداد inboundهای VPN را در DB می‌سنجد. برای tunnel configs/peers/paths/forwards و shared network resources state/ownership جدا لازم است؛ حذف core تا تعیین تکلیف tunnelهای فعال باید رد شود.
- از daemon manifest/extraction و process manager برای daemonهای user-space استفاده شود، نه اینکه engine شبکه صرفاً child process فرض شود. `backend.Daemons` عمدتاً flat است و tree bundleها مسیر جدا دارند؛ artifact چندفایلی باید مستقل، versioned/per-arch و atomic extract/update شود؛ engine kernel نیز مالکیت route/interface/firewall می‌خواهد.
- permission bits در `database/model/permission.go` positional هستند؛ bit تازه فقط append شود. مجوز Tunnel جدا از Core Settings یا استفاده از همان مجوز باید تصمیم شود؛ uninstall و host networking تغییرات destructive‌اند و سروری enforce شوند.

### دو حالت نصب با implementation مشترک

- **سرور خارج:** نسخهٔ کامل VPN-AIO با تمام ماژول‌ها و inbound/user management؛ سرویس tunnel/peer با کنترل‌کنندهٔ ایران pair می‌شود و quota کاربران/inboundها در همین پنل کامل باقی می‌ماند.
- **Tunnel-only ایران:** همان shell و اجزای پنل موردنیاز (Dashboard، Core Settings، Panel Settings و Tunnel) همراه با controller؛ coreهای غیرمرتبط VPN و صفحاتشان نصب/نمایش داده نمی‌شوند. state و سرویس tunnel از provisioning عمومی VPN جدا باشند.
- **Embedded در آینده:** امکان نصب اختیاری tunnel core در یک نصب کامل VPN-AIO حفظ شود، اما نقش عملیاتی فعلی، ایران Tunnel-only و خارج full-panel است.
- هر دو سمت artifact/version/capability مشترک و control protocol سازگار دارند؛ controller باید عملیات محدود و role-bound روی سرور خارج انجام دهد. کلید/credential سرور یا Tunnel-only نباید در مرورگر ارسال شود.

### کنترل و pair دوطرفه

- control plane، احراز هویت و health آن از data plane تونل مستقل گزارش شوند. ترجیح: peer agent با mTLS و fingerprint/public key pin، enrollment یک‌بارمصرف، زمان‌دار و role-bound، key rotation و revoke. API bearer scopes محدود و rate-limited؛ remote shell عمومی در کنترل روزانه ممنوع.
- SSH فقط bootstrap/install/upgrade است: host-key verification، preflight OS/architecture/kernel/disk/ports، credentialهای کوتاه‌عمر یا SSH key، انتقال artifact امضاشده و ثبت audit. پس از bootstrap، دسترسی tunnel lifecycle از API agent انجام شود؛ نگهداری root password دائمی در DB گزینهٔ پیش‌فرض نباشد.
- فرمان همراه revision/idempotency id باشد. هر تغییر: validate/preflight هر دو سمت، ذخیرهٔ staged با journal، apply ترتیب‌دار، handshake/probe واقعی، commit یا rollback جبرانی. نتیجهٔ «ایران»، «خارج» و data path جدا گزارش شود؛ partial success هرگز success سبز تلقی نشود.
- اگر شبکه فقط یک جهت dial را می‌پذیرد، reverse mode همان نیاز را برآورده می‌کند، اما control channel نباید صرفاً به تنها data path وابسته باشد؛ در غیر این صورت با خرابی path مدیریت/repair هم قطع می‌شود.

## ۴. Engineها و scope پروتکل‌ها

- از گزارش هشت repo یک **capability registry** استخراج شود: engine/version/commit، L2/L3/L4، TCP/UDP، direct/reverse، standard-vs-shaped، encryption، platform/kernel/capability، PROXY/IP preservation، limits/metrics، config validator، cleanup و pair wire compatibility.
- **یک primary engine** برای MVP انتخاب شود، نه ادغام هم‌زمان تمام هشت manager. NeoTunnel و C-Tunnel/BackPack نامزدهای بررسی L2/L3 هستند؛ WatTunnel یا upstream FRP نامزد L4/مقاومت carrier هستند. هر کدام باید روی نسخهٔ فعلی پروژه، معماری هدف، license permission کاربر، static/relocatable bundle و عملیات بدون manager داخلی جدا qualify شود. هیچ‌کدام هنوز انتخاب نشده‌اند.
- Adapter interface واحد داشته باشد: `Capabilities`, `Validate`, `Prepare`, `Apply`, `Probe`, `Stats`, `Stop`, `Rollback`, `Cleanup`, `Version`. Engine-specific config و status در backend بماند؛ UI براساس capability جواب دهد و گزینهٔ unsupported را نشان ندهد.
- هویت داخلی engine از نام نمایشی جدا باشد: `display_name` نام دلخواه مدیر و `kind_label` نام دقیق تونل/پروتکل است؛ شناسهٔ engine/repository ورودی selector یا برچسب UI نشود. برای روش اختصاصی، نام فنی توصیفی و برچسب اختصاصی بودن بده؛ آن را به‌اشتباه protocol استاندارد معرفی نکن. پیام خطای backend قبل از نمایش باید به پیام فنی بدون برند و شناسهٔ پیگیری تبدیل شود؛ log خام برای توسعه/تشخیص داخلی باقی بماند.
- «آخرین نسخهٔ upstream» در زمان build یک عدد mutable نیست: نسخه/commit immutable pin، checksum/signature، SBOM/license inventory و CI artifact provenance ثبت شود. به‌روزرسانی هر engine یک تغییر جدا با compatibility matrix و rollback است.
- فهرست protocolها در UI از کد واقعی و آزمایش دو طرف تولید شود. protocol خام kernel (GRE/IPIP/SIT)، WireGuard، VXLAN/GRETAP/EoIP، TCP/UDP stream forwarding و carrierهای proprietary طبقه‌بندی‌های جدا هستند. `game-dtls`, `quic-shaped`, `openvpn-dco-shaped` و مشابه صرفاً به‌سبب نام، استاندارد یا interop ادعا نمی‌شوند.

## ۵. Accounting و محدودیت سرعت

- سطح‌های مانیتورینگ جدا: **bytes روی interface/tunnel** (outer overhead ممکن است وارد شود)، **payload tunnel** و **هر port mapping**. panel باید روشن کند کدام را نمایش می‌دهد و traffic دو سر را دوباره جمع نکند. Tunnel/port quota وجود ندارد.
- Port counters از nftables counterهای نام‌دار/مقاوم به reload یا API معتبر engine خوانده شوند؛ tunnel counters از interface/kernel/engine. برای portهای چندگانه، UDP و TCP شمارندهٔ جدا نگه‌داری شود. L2 bridge ممکن است port مفهومی نداشته باشد؛ حداقل آمار interface داشته باشد و محدودیت L2 per-device را تا اثبات enforcement ادعا نکند.
- سرعت در سطح tunnel و port، هر جهت جدا و end-to-end تعریف شود. در kernel از qdisc/class (tc) یا روش adapter که واقعاً enforce می‌شود؛ در userspace از limiter معتبر engine. UI مقدار configureشده را از مقدار enforceشده جدا نشان دهد.
- سنجه‌های مصرف پایدار و قابل تفکیک باشند؛ آزمون accounting پس از restart/reload/failover و روی چند protocol انجام شود. quota کاربران/inboundها به سامانهٔ موجود VPN-AIO تعلق دارد و نباید به quota تونل تبدیل یا دوباره‌شماری شود. آزمون سقف سرعت (در صورت پشتیبانی engine) از مانیتورینگ جداست.

## ۶. Wizard و مدیریت روزانه

### ساخت tunnel

1. انتخاب peer موجود، Add peer با SSH، یا نمایش one-time enrollment command.
2. انتخاب نقش/جهت؛ نمای تصویری روشن کند کدام host گوش می‌دهد/اتصال را آغاز می‌کند و ترافیک کجا وارد و خارج می‌شود.
3. انتخاب نوع خروجی L2, L3 یا port-forward؛ سپس فقط protocol/carrier سازگار با OS، kernel و peer capability نمایش داده شود.
4. آدرس/subnet/tunnel IDs/port و forwarding targets؛ preflight collision برای port/interface/subnet/VNI/firewall.
5. Encryption و MTU/IPv6، profile؛ insecure/legacy روش‌ها با هشدار دقیق.
6. Test this combination؛ نتایج اتصال، loss/RTT/throughput/CPU و هزینهٔ ترافیک؛ امکان انتخاب دستی باقی بماند.
7. Preview هر دو سمت و resourceهای host، apply staged، handshake/health واقعی، سپس نمایش config/status/audit و ابزار بازتولید setup.

### فهرست و جزئیات

- لیست tunnelها و destinations با statusهای جدا: installed, configured, applied on each peer, control online, data connected, healthy/degraded/down, failover active path.
- گراف: مصرف tunnel و port per-direction، RTT/loss، speed، CPU/queue، active/standby path، event/failover history؛ range، timezone و واحدها مشخص.
- Actions: probe/diagnose, start/stop/restart, edit/apply, set rate, view usage, backup/restore config, rotate credentials, failover policy, delete pair/one endpoint. هر destructive host action owner-aware و قابل audit باشد.
- عملیات remote در job stream با phase و نتیجهٔ هر سمت؛ UI فارسی/RTL و mobile، بدون iframe از پنل engine ثالث.

## ۷. Failover و مسیر رشد

- MVP data model از ابتدا یک logical forwarding object را به primary path و ordered backup paths وصل کند؛ نام پایدار group/forward از engine-specific interface و tag مستقل باشد. این schema آینده را ممکن می‌کند، اما هیچ load balance در MVP فعال نیست.
- Failover مرحلهٔ بعد **active/backup** است: مسیر پشتیبان از پیش ساخته و probe شود؛ آستانهٔ loss/timeout، چند نمونهٔ متوالی، hysteresis و minimum dwell مانع flapping شوند. برای failover بین protocolها هر دو agent باید revision/policy مشترک را تأیید کنند.
- Path switch باید route/forward atomically و fail-closed تغییر دهد؛ standby نباید هم‌زمان همان L2 segment یا inner IP/subnet را conflict کند. در L3 policy route/metric و endpoint health هر دو سنجیده شوند؛ در L2 MAC loop/storm و duplicate frame policy لازم است.
- active-active/weighted load balancing در فاز جدا: فقط برای engine/protocolی که session affinity، UDP flow affinity، reply route، duplicate accounting و health semantics را پشتیبانی و آزمایش کند. صرف list چند server مجوز تقسیم بار نیست.
- Persistence fields می‌توانند `group_id`, `path_id`, `primary_path`, `backup_order`, `active_path`, `failover_policy` و `revision` باشند؛ versioned migration و backward compatibility الزامی است. State روی دو peer باید proposal/revision digest داشته باشد تا split-brain قابل تشخیص باشد.

## ۸. ترتیب اجرا و gateهای خروج

### فاز 0 — قرارداد و انتخاب (پیش از کدنویسی)

- capability matrix هشت repo را برای scope L2/L3/forwarding ببند و LICENSEهای upstream و dependencyهای هر candidate را رعایت کن؛ ثبت نامه و scope مجوزهای جداگانهٔ اعلام‌شده شرط این gate نیست.
- topologyهای لازم برای L2 MikroTik↔Linux و Linux↔Linux، نگاشت metrics، ظرفیت peers، OS/arch، encryption default، port ownership و ساختار پنل خارجِ کامل/ایرانِ Tunnel-only را مشخص کن. برای tunnel quota طراحی نکن.
- Gate: یک engine قابل نصب/مستند که هیچ مورد unsupported را پنهان نمی‌کند؛ طراحی control protocol، peer roles و rollback تأیید شده.

### فاز 1 — prototype شبکهٔ ایزوله

- ابتدا روی Linux network namespaces/محیط‌های disposable یک L3، L2، TCP+UDP forwarding، direct+reverse و cleanup/restart را آزمایش کن. سپس با مجوز فعلی کاربر، qualification کامل end-to-end روی دو میزبان `ssh sweden` و `ssh ubuntu-test` انجام شود؛ برای L2، interop با MikroTik و Linux باید در topology واقعی آزموده شود. قبل از تغییر host snapshot/rollback تهیه و تست از production service جدا شود.
- دو یا سه candidate را با یک workload، loss/RTT control، MTU، CPU/RAM و throughput مقایسه کن؛ README benchmark معیار انتخاب نیست.
- Gate: build per-arch candidate، config validation، symmetric compatibility، clean setup/teardown و ترافیک واقعی pass؛ هر warning host-resource/permission حل شود.

### فاز 2 — ماژول، Core Settings و ownership

- Tunnel engine/agent manifest و per-core config/state ownership؛ status/version/install/uninstall; role-aware artifact selection; host prerequisites opt-in و reference-counted.
- Refactor provisioning تا نصب Tunnel از broad VPN setup و Initهای نامرتبط جدا شود. Core Catalog و sidebar source یک حقیقت باشند؛ menu فقط وقتی backend نصب/فعال است ظاهر شود. Route API permission جدا از صرفاً مخفی‌بودن UI.
- deployment modes: full VPN-AIO با همهٔ ماژول‌ها و inbounds/users روی خارج؛ Tunnel-only controller در ایران با Dashboard/Core Settings/Panel Settings/Tunnel. State dir، DB، credentials، ports، systemd unit و upgrade/rollback از بخش‌های نامرتبط ایزوله.
- Gate: Core Settings install/remove/upgrade، restart، panel start/stop، selection-only provision، rollback و preserve-existing-host-resource tests.

### فاز 3 — secure onboarding و pair lifecycle

- Enrollment token یک‌بارمصرف/محدود، agent identity/certificate pinning، SSH host key verification، capability/version negotiation، audit, revoke/rotate.
- دو method برای peer: SSH installer job و CLI one-time code؛ SSH secret persist نکن مگر انتخاب مستند مدیر.
- API v1 و job contract با idempotency/revision؛ staged save, cross-peer apply, health confirmation, rollback جبرانی, disconnected-peer recovery.
- Gate: کپی/تکرار request، token expiry/revoke، one-side apply failure، manager restart و offline peer بدون drift ناخواسته تست شوند.

### فاز 4 — L3 و سپس L2/port mappings

- L3 site-to-site: address/subnet allocation، routes، MTU/PMTUD، IPv4/IPv6، encryption، collision checks، NAT/route firewall. سپس port map TCP/UDP.
- L2 جدا: bridge domain/VNI/tunnel IDs، broadcast/loop protection، MAC visibility/limits و cleanup؛ فقط kinds واقعی/سازگار advertise شوند.
- Direct/reverse برای هر carrier با capability flag و probe path مستقل.
- Gate: traffic end-to-end در namespace/VM، route isolation/no leak، firewall coexistence، reboot/reconcile و idempotent uninstall.

### فاز 5 — پایش مصرف، shaping و UI

- Per-tunnel/per-port RX/TX برای مانیتورینگ، history/periods، panel charts/API/logs؛ تطبیق counterهای kernel با payload و جلوگیری از دوباره‌شماری دو endpoint. tunnel/port quota خارج از scope است؛ quota inbound/user روی پنل کامل VPN-AIO خارج می‌ماند.
- TC/nftables/engine enforcement per adapter. Limit unsupported at L2/interface/port should be visibly unavailable rather than display-only.
- Wizard, pages, translations, RTL/mobile, core install status and standalone Tunnel Console use same API/contracts.
- Gate: reload/reboot/accounting tests، صحت عدم دوباره‌شماری، rate-shape tests، تفکیک quota موجود inbound/user از tunnel، templates/i18n parity و UI smoke.
- Gate نام‌گذاری: menu، Core Settings، selector نوع، cards، wizard، جزئیات، خطاها، متن راهنما و payloadهای مصرفی پنل برچسب engine/repository نمایش ندهند؛ فقط نام تونل/پروتکل و نام انتخابی مدیر دیده شود. این gate در POC فعلی هنوز پیاده‌سازی یا آزمون UI نشده است.

### فاز 6 — failover فعال/پشتیبان

- Logical group primary+ordered backups; health probes, threshold/hysteresis, sync revision on both endpoints, route/forward switch, event history, recover-to-primary dwell.
- Test path failure, false positive, endpoint reboot, stale control channel, simultaneous failover decisions, L2 loops/subnet conflict and no-path fail-closed.
- Load balancing remains disabled and explicitly out of MVP.

### فاز 7 — انتشار کنترل‌شده

- Reproducible amd64/arm64 artifacts; pin/hash/signature/SBOM; disposable full panel package and standalone installer; upgrade/rollback/uninstall/ownership contract; docs/backup/restore.
- Local/disposable tests + Linux netns tests first؛ سپس full end-to-end از طریق `ssh sweden` و `ssh ubuntu-test` طبق اجازهٔ کاربر، با snapshot/rollback و جداسازی سرویس production. به‌علت تجربهٔ قطع route، کلاینت `openconnect` را روی خود `sweden` اجرا نکن؛ تست client-side باید از host/namespace مستقل انجام شود.
- Gate: no release/deploy until remote apply, measured traffic, accounting, failover and rollback all pass on disposable hosts. Every result must name exact artifacts, OS/kernel, architecture, network topology and test evidence.

## ۹. پیشنهادهای افزوده

- **Capability-aware best-fit test:** UI ابتدا route/privilege feasibility را می‌سنجد، سپس فقط transportهایی را که هر دو peer واقعاً پشتیبانی می‌کنند تست می‌کند؛ score چندمعیاره قابل توضیح باشد، نه یک «بهترین protocol» جادویی.
- **Control-plane survival:** data failover و management bootstrap مستقل باشند؛ هنگام down بودن tunnel راه recovery از setup code/SSH/console باقی بماند.
- **Network ownership ledger:** پیش از تغییر هر resource snapshot بگیر؛ هر interface/firewall/rule/sysctl/port با owner ID ثبت شود؛ remove فقط resource خود ما، preserve unknown resources.
- **Change preview:** قبل از Apply دقیقاً diff سمت ایران/خارج، ports/interface/subnet/route/host-wide changes و downtime احتمالی نشان داده شود؛ برای routing اعمال‌شده از safe-confirm deadline/rollback بهره ببر.
- **Benchmark budget:** پیش از throughput test میزان حداکثر ترافیک/مدت/تعداد stream را مشخص کن؛ آزمون نباید مصرف واقعی user را مخدوش کند و نتایج آزمایشی باید از گزارش production جدا باشند.
- **Audit & recovery pack:** pair ID, engine version, config digest, per-side apply revision, last health, active path و audit log؛ secretها export نشوند مگر encrypted backup و fresh-auth.

## ۱۰. ورودی‌های باقی‌مانده از کاربر

1. دامنهٔ port forwarding: فقط TCP/UDP mapping است یا نیاز به transparent IP/PROXY protocol و SOCKS egress هم هست؟
2. برای SSH: کلید و host fingerprint می‌پذیری یا الزام password؛ root استفاده شود یا sudo محدود؟
3. سطح رمزنگاری پیش‌فرض و protocolهای legacy (GRE خام، PPTP-shaped methods و مانند آن) که باید در UI ممنوع یا هشداردهی شوند.
4. دقیقاً کدام توپولوژی‌های MikroTik↔Linux و کدام مدل‌های MikroTik باید در آزمون L2 پوشش داده شوند؟ مدل، نسخهٔ RouterOS، دسترسی به دستگاه/VM آزمایشی و نیاز به VLAN مشخص شوند؛ secret این دسترسی در اسناد ثبت نشود.
5. engine/protocol MVP، architecture و اندازه‌گیری مصرف (interface/wire در برابر payload) هنوز باید بر پایهٔ POC و آزمون روی دو میزبان انتخاب شوند.

این ورودی‌ها برای آزمون یا تصمیم وابسته لازم‌اند؛ نبود دستگاه MikroTik مانع بررسی مستقل udpmux، guard یا شواهد محلی نیست.

## ۱۱. گیت‌های باز و برنامهٔ qualification دو میزبان/MikroTik

این جدول وضعیت شواهد موجود را از برنامهٔ پیشنهادی جدا می‌کند. هیچ ردیفِ «باز» با PASSهای namespace یا CI upstream بسته نمی‌شود؛ هر اجرا باید artifact/version، OS/kernel/معماری، topology، log و audit before/after خودش را داشته باشد.

| گیت | وضعیت مستند | شرط عبور | پیش‌نیاز/مانع |
|---|---|---|---|
| C-TUNNEL udpmux و سنجش نرخ | diagnostic v3 با ۱۰ case اجرا شد: sequence اصلی و یک چهار-stream کوتاه FAIL، هشت case دیگر PASS. در failureها همهٔ streamها ready و echo ۱۵/۱۵ بودند؛ server read/ACK محدود و client ACK داخل window صفر بود و پایان stream `EOF`/`broken pipe` داشت. این نتیجه gap را دقیق‌تر می‌کند، اما root cause/fix نیست | رفتار worker/transport/timing را در source pinned بازبینی کن؛ در صورت نیاز یک diagnostic کم‌تغییر دیگر با timestamp دقیق ACK و همان assertion اجرا شود. تا علت یا limitation پذیرفته‌شده روشن نشده، engine انتخاب نشود | فقط کپی pinned/disposable؛ CPU این میزبان AES ندارد؛ evidence v3 محلی و audit/cleanup ثبت شده؛ هیچ fix upstream/product اعمال نشده |
| NeoObfs→AES-GCM | SKIP صریح در CPU بدون AES؛ روی CPU سازگار آزمایش نشده | CPU features پیش از اجرا ثبت شوند؛ هر دو peer روی CPU سازگار؛ مهاجرت، ترافیک دوطرفه و بازگشت/حذف لایه بررسی شود | runner Linux دارای AES instructions و زمان‌بندی کافی برای مراحل cipher |
| علت شکست guard | حل/طبقه‌بندی نشده: یک focused قدیمی شکست ping داشت؛ diagnostic جدا، focused instrumented و r2 پاس شدند | failure قدیمی با همان assertion بازتولید یا با state capture قابل‌اتکا طبقه‌بندی شود؛ PASSهای بعدی به‌تنهایی root cause را نمی‌بندند | fixture/binary pinned و capture کم‌اثر از rules/routes/neighbors/ICMP در لحظهٔ خطا؛ setup key/secret ثبت نشود |
| EoIP loopback | باز: codec و ترافیک e2e پاس شدند، ولی `TestLoopbackFrames` روی loopback شکست خورد | تفاوت fixture/مسیر loopback با e2e طبقه‌بندی و assertion اصلی حفظ شود؛ نتیجه از interop MikroTik جدا ثبت شود | همان snapshot و محیط Linux ایزوله؛ موفقیت e2e به‌تنهایی رفع این failure نیست |
| Linux↔Linux روی دو میزبان مستقل | در POC دو endpoint داخل namespaceهای یک host بودند؛ qualification واقعی انجام نشده | L3 و نیازمندی‌های L2 واقعی با direct و reverse، traffic assertion، MTU، route isolation، restart/cleanup و accounting ضروری pass شوند | endpointهای disposable/ایزوله، مسیر شبکهٔ قابل‌آزمون، snapshot/rollback و تأیید هر تغییر host/network |
| MikroTik↔Linux L2 | انجام نشده؛ دستگاه/model/RouterOS و topology دقیق هنوز مشخص نیست | bridge/VLAN و frameهای موردنیاز روی RouterOS واقعی در دو جهت عبور کنند؛ loop/storm، MAC behavior، MTU، firewall و teardown بدون تغییر ناخواسته بررسی شود | مدل و RouterOS، دسترسی و backup/export، port/VLAN آزمایشی و انتخاب دقیق پروتکل؛ نام EoIP در POC به‌تنهایی اثبات interop نیست |
| انتخاب engine/protocol MVP | مسدود؛ هیچ engine انتخاب نشده | همهٔ capabilityهای اجباری hard-gate شوند؛ سپس مقایسهٔ کارایی/CPU/memory/metrics/operations روی workload یکسان؛ limitationها آشکار و پذیرفته شوند | بستن توپولوژی و پروتکل‌های لازم، گیت‌های بالا، pin/version/hash و بسته‌بندی قابل‌نصب |
| UI/runtime/enrollment/provisioning | شروع نشده؛ contract storage و CRUD/API وجود دارد | ownership، نصب/حذف scoped، auth/permissions، staged apply/rollback و UI بدون برند مستقل از full-panel provisioning آزموده شوند | انتخاب engine و تکمیل فاز قرارداد معماری؛ هیچ gate فعلی مجوز تغییر product runtime نیست |

### ترتیب اجرای پیشنهادی (برنامه است، اجرا نشده)

1. **بستن ورودی‌های هر شاخه:** topologyهای لازم را مشخص کن: Linux↔Linux (L2/L3)، MikroTik↔Linux (مدل و RouterOS)، port-forwarding موردنیاز و معنای حفظ IP (transparent/PROXY/SOCKS فقط اگر لازم است)، direct/reverse، encryption/legacy policy و معیار metrics. فقط آزمون وابسته منتظر ورودی مجهول بماند؛ بررسی مستقل failureهای موجود ادامه‌پذیر است. مقدار نمونه را تصمیم کاربر تلقی نکن.
2. **آماده‌سازی آزمایشگاه:** برای هر candidate نسخه/commit/checksum دقیق، artifact معماری هدف و dependencies را ثبت کن. ابتدا دو VM/host disposable مستقل با snapshot/rollback انتخاب شوند. میزبان زندهٔ `sweden` را برای client یا default-route tunnel به‌کار نبر؛ هیچ سرویس VPN-AIO یا route/firewall مشترکی را تغییر نده. اگر تغییر host لازم است، پیش از آن scope و rollback را با کاربر هماهنگ کن و audit before/after داشته باش.
3. **بستن failureهای قابل‌آزمون در isolation:** diagnostic v3 per-stream upload bytes/errors، receiver read totals، ACK bytes/errors در writer و reader و timestampهای sample را ثبت کرده است؛ assertion اصلی حفظ شد و ۱/۴ stream و window کوتاه/بلند مقایسه شدند. نتیجه هنوز علت را نمی‌بندد. اکنون source/evidence را review کن؛ سپس AES-GCM فقط روی CPU دارای AES و guard با همان assertion/capture sanitizeشده بررسی شود. عدم تکرار یک failure را «رفع‌شده» اعلام نکن.
4. **Linux↔Linux data-plane:** در هر دو جهت dial، L3: route/subnet و IPv4/IPv6 موردنیاز، bidirectional TCP/UDP، MTU/PMTUD، fail-closed و عدم نشت route؛ L2: broadcast/unicast/VLAN فقط طبق نیازمندی مرحلهٔ ۱، MAC/loop guard و MTU. برای L4 mapping، TCP و UDP را جداگانه و حفظ IP/PROXY semantics را فقط طبق نیازمندی تأییدشده بسنج. آزمون‌ها را با restart/reboot simulation، disconnect، reconcile، uninstall و preserve-unowned-resource تکمیل کن.
5. **MikroTik↔Linux:** پس از مشخص‌شدن دستگاه و پورت آزمایشی، backup/export و baseline بگیر؛ به production bridge/VLAN نچسبان. از یک bridge/VLAN اختصاصی و ترافیک آزمایشی استفاده کن؛ frame/counter دو طرف، ARP، unicast، broadcast و VLAN tagهای موردنیاز را ثبت کن. قطع مسیر باید نتیجهٔ fail-closed و cleanup دقیق داشته باشد؛ configuration نامرتبط نباید تغییر کند. اگر دستگاه یا topology موجود نیست، این gate «نااجرا/باز» می‌ماند، نه PASS.
6. **مقایسه و تصمیم:** ابتدا matrix اجباری pass/fail/unsupported را تکمیل کن؛ فقط candidateهای عبورکرده را با همان payload/مدت/RTT/loss، تعداد stream و محدودیت CPU/RAM مقایسه کن. نرخ‌های namespace یا README معیار ظرفیت نیستند. weighted score بدون توافق معیار/وزن ساخته نشود. در پایان limitationها و نتیجهٔ qualification به کاربر ارائه شود؛ انتخاب engine مستقل از نتیجهٔ تست است و بدون تصمیم کاربر صورت نگیرد.

### معیارهای مشترک و توقف

- نتیجهٔ قابل‌قبول باید ترافیک واقعی دوطرفه را بسنجد، نه فقط process-up/handshake یا API success. حفظ IP، tunnel/port bytes، quota و سقف سرعت معیارهای جدا هستند؛ tunnel quota همچنان خارج scope و speed cap جداگانه enforce می‌شود.
- هر endpoint نتیجهٔ apply/health/rollback خودش را دارد؛ partial apply، مسیر نامطمئن، route leak، L2 loop/storm، حذف resource نامرتبط یا cleanup ناموفق یعنی FAIL و توقف آن run.
- قبل/بعد host network/service/resource audit و hash artifact/fixture ثبت شوند؛ secret، credential، identity خام یا full config در سند/آرشیو عمومی نیاید. cleanup فقط در مسیر/namespace/owner اختصاصی و پس از حفظ evidence.
- مجوز قبلی کاربر برای آزمون ایزوله روی دو alias برقرار است؛ همان مجوز اجازهٔ تغییر سرویس production را نمی‌دهد. هر نیاز تازه به تغییر سرویس زنده یا نصب dependency جدا هماهنگ شود. انتخاب engine و commit/push نیز تصمیم‌های جدا هستند. OpenConnect client روی خود `sweden` اجرا نشود.
- active/backup اجرایی و آزمون L2 failover متعلق به فاز ۶ هستند؛ برای MVP تک‌مسیر، سلامت/قطع امن و مدل primary/standby لازم است، نه ادعای failover پیاده‌سازی‌شده.
