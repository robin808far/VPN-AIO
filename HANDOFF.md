# HANDOFF

آخرین به‌روزرسانی: 2026-11-30T22:39:56+03:30؛ Diagnostic v3 C-TUNNEL اجرا و evidence/cleanup تأیید شد؛ مستندات با commit محلی `docs(tunnel): record udpmux diagnostic v3` ثبت شدند، push انجام نشد. engine نهایی انتخاب نشده و UI/runtime/enrollment/provisioning هنوز بازند.

## وضعیت جاری و تحویل — qualification ادامه دارد

- **آخرین گیت diagnostic — 2026-11-30:** در کپی disposable C-TUNNEL pinned با HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37`، instrumentation مرزی per-stream bytes/errors، server read totals و ACKهای تولید/ارسال/خوانده‌شده اضافه شد؛ assertion و workload اصلی حفظ شدند. `bash -n`، `go test -count=1 ./pkg/speedtest ./pkg/conntest` و cross-compile Linux/amd64 PASS شدند؛ باینری hash=`7893e24d3659e5ecec9f73b8cca63D0F08689FC86B83A85E459F44BEB85523EA`.
- preflight `ubuntu-test` در `2026-11-30T18:43:26Z` پاک بود: root/process/netns آزمایشی absent، serviceهای مرتبط not-found/inactive و CPU فاقد AES. runner در `18:49:38Z` با ۱۰ case در namespace خصوصی اجرا شد: ۸ PASS/۲ FAIL. sequence اصلی و یک چهار-stream کوتاه FAIL؛ چهار-stream کوتاه دو اجرای دیگر، تک-stream کوتاه ۳/۳ و چهار-stream بلند ۳/۳ PASS. در failureها همهٔ streamها ready و echo ۱۵/۱۵ بودند، server read/ACK محدود و client ACK داخل sample صفر بود و پایان `EOF`/`broken pipe` ثبت شد؛ علت/fix ریشه‌ای ثابت نشده است.
- post-audit `18:55:07Z` PASS شد؛ process/netns و resource نامرتبط باقی نماند و host network/service baseline تغییر قابل‌مشاهده‌ای نداشت. evidence در `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-v3-20261130-evidence\` حفظ شد و root دقیق با `EXACT_V3_CLEANUP_CONFIRMED` پاک شد. هیچ product/upstream/dependency/live-service/production change انجام نشد.

- **Commit محلی — 2026-11-30T21:03:59+03:30:** کاربر commit همین snapshot را تأیید کرد؛ ۲۱ فایل stage‌شده commit شدند. سپس همان commit برای ثبت وضعیت در این دو سند amend شد؛ محدودهٔ فایل‌ها تغییر نکرد. diff check پیش و پس از commit PASS شد و پس از amend نهایی `git status --short` خالی بود. push/remote بررسی نشد؛ هیچ test/build یا کار بیرونی در این نوبت انجام نشد.
- گیت Linux+CGO/SQLite، `go vet`، `go build` و تست route واقعی با permission اختصاصی در ادامهٔ پیشین PASS شده‌اند؛ این نوبت آن‌ها را تکرار نکرد.
- **گام بعدی:** diagnostic v3 و preflight/runner/audit/cleanup انجام شده‌اند، اما علت/fix udpmux هنوز باز است. قدم بعدی review evidence/source و سپس qualification مستقل Linux/Linux است؛ شاخهٔ MikroTik به model/RouterOS/topology/VLAN نیاز دارد. push/CI همچنان نیازمند تأیید جداگانه است.
- **ادامهٔ contract و بازبینی 2026-11-30T20:47:01+03:30:** source/cache/toolchain روی `sweden` در container disposable با شبکهٔ قطع، `/tmp` اجرایی و mountهای source/module/toolchain read-only استفاده شدند. تست‌های مدل، service، controller، permission و translation، `go vet` و `go build` با `INTEGRATION_VERIFY_PASS` و `ALL_TUNNEL_CGO_GATES_PASS` موفق شدند. هشدار syslog و نبود `/var/log/VPN-AIO` محیطی بودند.
- اجرای اول به‌دلیل mount غیرقابل‌اجرا روی `/tmp` شکست محیطی داشت؛ با tmpfs دارای `exec` تکرار و PASS شد. هیچ source یا host live تغییر نکرد.
- diff contract و formatting بازبینی شد؛ `git diff --check` بدون خطا بود. تست `TestTunnelAPIRequiresDedicatedPermission` اضافه شد و route `/panel/api/tunnels/list` را بدون `PermTunnel` به‌درستی مسدود کرد. تغییر موقت baseline ترجمه برگشت داده شد چون localeهای غیر فارسی fallback عمدی دارند.
- **وضعیت پس از آن مرحله:** commit محلی انجام شده است؛ push/CI و هر تغییر runtime همچنان نیازمند تأیید جداگانه‌اند. engine/runtime/UI/enrollment/provisioning هنوز بازند.

- **ادامهٔ qualification محلی 2026-11-30T19:29:42+03:30:** roadmap و گزارش POC با این سند و `PROGRESS.md` هماهنگ شدند؛ جدول gate و طرح دو میزبان/MikroTik تکمیل شد؛ log/source diagnostic udpmux read-only بررسی شد. assertion یا کد محصول تغییر نکرد و runner/SSH/build/نصب/تغییر سرویس/commit/push اجرا نشد. `git diff --check` و بررسی لینک‌ها/ترتیب بخش‌های roadmap پاس شدند؛ remote و وضعیت سرورها دوباره بررسی نشدند.
- نتایج Linux+CGO/SQLite، lifecycle disposable ۲۹/۲۹ و CI/release از ثبت قبلی به‌دست آمده‌اند و در این ثبت دوباره اجرا نشدند. ترافیک OpenConnect تأیید نشده است.
- engine تونل هنوز انتخاب نشده است. مدل/CRUD/API ذخیره‌سازی اضافه شده، اما UI/runtime/نصب/provisioning هنوز انجام نشده‌اند.
- **بازبینی read-only udpmux:** دو failure چهار-stream/پنجرهٔ کوتاه log می‌کنند که همهٔ streamها ready و echo ۱۵/۱۵ بوده، اما شمار ACK برنامه‌ای در upload طی sample از صفر به صفر مانده است؛ `errU` و `ctx_err` نیز nil بودند. source diagnostic نشان می‌دهد write/read errorهای post-readiness از worker به measurement propagate نمی‌شوند؛ این gap علت ریشه‌ای را ثابت نمی‌کند. برای دو failure این run، context در انتهای حدود ۱٫۱s sample خطا نداشت؛ علت قدیمی/کلی deadline اثبات نشده.
- قدم بعدی مستقلِ همان checkpoint: در کپی disposable pinned، per-stream send/write errors و bytes، receiver read totals و ACKهای تولید/ارسال/خواندن را instrument کن؛ assertion و workload اصلی حفظ شوند. این قدم بعداً با diagnostic v3 انجام شد؛ نتیجهٔ واقعی و audit/cleanup در بلوک جاری ابتدای سند ثبت شده است. پیش از شاخهٔ MikroTik، مدل/RouterOS و topology/VLAN لازم است.
- گیت تکمیلی قبلی contract با marker `INTEGRATION_VERIFY_PASS` شامل database/model و append-only permission، `go vet` و build بود؛ اجرای کامل `go test ./...` برای checkout فعلی نیست. Lifecycle روی release asset بود، نه contract محلی. حذف source/cacheهای موقت CGO و image آزمون از شواهد حاضر تأیید نشده؛ مسیرها در `PROGRESS.md` هستند.

- diagnostic C-TUNNEL و runner isolated conntrack اجرا و نتیجه‌دار شدند. هیچ engine/product runtime یا dependency تغییر نکرد؛ `test_unit/Containerfile` برای apt retry/error mode اصلاح شد. lifecycle image با asset release در container بدون network و با capability لازم ۲۹/۲۹ PASS شد. سرویس live روی `sweden` تغییر نکرد؛ client OpenConnect روی host اجرا نشد.
- release workflow `v7.1.2` run `46241888866` موفق است. Ubuntu validation run `46241885596` attempt 2 با success تمام شد، اما HEAD آن `f7ed37ae...` است و تغییر محلی Containerfile را شامل نمی‌کند.
- **r2 نخست (تاریخی):** markerهای `INTEGRATED_EXIT_CODE`, `OUTPUT_FILTER_EXIT_CODE`, `HOST_AUDIT_EXIT_CODE`, `HARNESS_EXIT_CODE` همگی صفر و log آن ۵۶ PASS/۰ FAIL/سه SKIP داشت. این شمارش تعداد تست مستقل نیست؛ سه SKIP آن مربوط به AES-GCM، loss benchmark و sold-port/conntrack بود. پیگیری بعدی benchmark و sold-port/conntrack را پاس کرد؛ تنها SKIP باقی‌مانده AES-GCM روی CPU بدون AES بود.
- **پیگیری conntrack:** نتیجه و markerهای اجرای دوم در بندهای بالاتر همین سند ثبت شده‌اند؛ آن run sold-port/counters و benchmark را اجرا کرد، پس فهرست SKIP قدیمی صرفاً مربوط به r2 نخست است.
- آرتیفکت‌ها در `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-integrated-prep-20261130\attempt-2\`: آرشیو ۸٬۵۴۴ بایتی با SHA256 `8cedd461ba74279cf87667f0dd31e0b6720dd51186bf2d2cdfeea257ee540f07`، `verified-evidence/`، `analysis-summary.json`، `host-network-comparison.json` و `launch-summary.log`. بررسی مستقل read-only این نوبت hash آرشیو، ۱۲ فایل manifest و ۱۳ فایل استخراج‌شده شامل manifest، مدت ۹۶۵s، هشت input hash و همهٔ markerها/پیام‌ها را تأیید کرد؛ استخراج/analyzer تکرار نشد.
- before/after میزبان فقط در IPv6 RA-route `expires` (65483→65503) فرق دارند؛ با حذف فقط همین فیلد زمان‌دار، address/route/rule برابرند؛ nft tableها و moduleها یکسان‌اند. حذف فقط `/tmp/vpn-aio-tunnel-integrated-20261130-r2` با `INTEGRATED_CLEANUP_CONFIRMED` در `22:19:01 UTC` و سپس `BASE_GONE`، `NO_ENGINE_PROCS` و netns خالی در خروجی ابزار قبلی تأیید شد. **`attempt-2/cleanup-final.log` محلی وجود ندارد**؛ این provenance خروجی ابزار است، نه فایل محلی یا audit تازهٔ سرور. cleanup تکرار نشود.
- guard/multi-master/teardown در r2 یکپارچه پاس شدند؛ موفقیت آن علت شکست guard قدیمی را حل نمی‌کند و qualification همهٔ شاخه‌ها یا دو میزبان واقعی نیست. engine انتخاب نشده؛ مدل/CRUD/API ذخیره‌سازی اضافه شده، اما runtime ماژول پیاده‌سازی نشده است.
- اجرای پیگیری conntrack در `/tmp/vpn-aio-tunnel-integrated-20261130-conntrack` با fixture مستقل r2، `NT_BENCH=1` و ابزار extractشده از download موقت تمام شد: `23:18:26–23:38:37 UTC`, چهار exit صفر، ۵۷ PASS/۰ FAIL/یک SKIP AES. sold-port rate cap و accounting/quota/counter reload پاس شدند؛ benchmark loss اجرا شد. آرشیو remote 8,629 B با SHA256 `d4475f2cd881b9472c2b4596f46822a62e3816c57a55345666ee731ac4cd7cb1` منتقل و verify شد؛ audit نرمال‌شده و حذف guarded هر دو root تأیید شده‌اند.
- C-TUNNEL pinned HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37` در کپی disposable `C:\Users\mef\AppData\Local\Temp\opencode\ctunnel-diagnostic-20261130\` instrument شد. test packageها و cross-compile Linux test binary موفق شدند. sequence اصلی با assertion حفظ‌شده ۱۵/۱۵ echo و ۷ transport PASS شد؛ udpmux raw D=`151.482`, U=`6.672 Mbit/s`, errors nil. ۴ stream/کوتاه‌پنجره: ۲/۳ raw U=0 و FAIL؛ تک stream: ۳/۳ positive؛ ۴ stream با 800ms warmup/3s window: ۳/۳ positive. این sensitivity علت نهایی/fix را ثابت نمی‌کند.
- اصلاح `test_unit/Containerfile`: `Acquire::Retries=5` و `APT::Update::Error-Mode=any`؛ mirror به HTTPS تغییر نکرد. apt و lifecycle Docker image با release asset در محیط disposable روی `sweden` build شدند؛ entrypoint جداگانه بدون network و با capability لازم ۲۹/۲۹ PASS شد. CI attempt 2 موفق است، اما commit قدیمی را اجرا کرده است.
- **OpenConnect:** build ocserv 1.6.0 با RADIUS فعال، TLS 1.3، RADIUS PAP، DTLS 1.2/PSK/AES-256-GCM handshake و تخصیص IP صحیح قبلاً پاس شده‌اند. فقط عبور ping/HTTP از user-plane تأیید نشده و آزمون ترافیک عمداً پس از اختلال دسترسی host متوقف شد. client روی خود `sweden` اجرا نشود؛ آزمون فقط از VM/namespace مستقل.
- **ثبت قبلی (18:23):** در آن ثبت client OpenConnect روی خود `sweden`، تغییر سرویس production، MikroTik، انتخاب engine یا runtime تونل انجام نشد. مدل/API CRUD و permission contract اضافه شده بود؛ تست SQLite-backed contract و lifecycle disposable پاس شده بودند؛ UI/runtime/enrollment/install/provisioning هنوز انجام نشده‌اند. جزئیات ادامهٔ طراحی در ابتدای همین handoff ثبت است.
- ورودی‌های باز هر شاخه در بخش ۱۰ و طرح گیت‌ها در بخش ۱۱ roadmap هستند. مجوز قبلی آزمون ایزوله برقرار است؛ تغییر سرویس live و افزودن dependency همچنان هماهنگی جدا می‌خواهند. CI شامل اصلاح Containerfile به commit/push جدید نیاز دارد که در این ادامه انجام نشد. ترافیک OpenConnect تأیید نشده و طبق وضعیت قبلی بر عهدهٔ کاربر است.

## Integrated suite — historical r2 preparation; result superseded by current status above

The observations below describe the period before r2 completion. Its result,
evidence and cleanup are complete. A later conntrack follow-up is recorded in
the current status above; evidence verification and guarded cleanup of that
separate root were also completed as recorded there.
Do not wait for or rerun old shells, reuse their PIDs, or repeat cleanup.

- Documentation checkpoint at 01:42 (+03:30): all four state/POC/roadmap docs
  read back consistently; git diff --check passed with existing LF/CRLF warnings.
  Last remote observation remains 22:04:38 UTC, not a fresh runtime result.
  No repeated polling, new test, product/dependency edit or commit/push.
- Independent source-only C-TUNNEL triage while r2 runs: clean checkout and
  pinned HEAD `5702a87a2650d9a3a870be178e6e277d32e48e37` reverified. Directional
  measurement errors are not propagated by conntest; public Down maps to
  responder U, which counts application ACK bytes for the loopback test target;
  post-readiness worker errors need not become directional errors. V2 rounds
  rates to 0.1 Mbps. These are diagnostic gaps, not a demonstrated root cause.
  Local detailed note: preparation-root `ctunnel-measurement-triage.md`; POC
  report updated. Future disposable diagnostic should capture raw rates/errors,
   context and byte/ACK deltas before packing and retain original assertions.
   A subsequent disposable diagnostic and its outcomes are recorded in the
   current POC section and `PROGRESS.md`; pinned upstream source was not changed.
- New continuation observation at `2026-11-29T22:04:38+00:00`: original
  start remains 21:58:53 UTC, no end marker, RESULT_PENDING. Log passed L2TPv3,
  EoIP, transparent/PROXY/relay forwarding, SOCKS/HTTP, fetch, backup/graphs and
  panel traffic/MTU/live settings. Optional NT_BENCH=1 remains explicit SKIP.
  Passwordless-proxy refusal is a successful negative control, not suite FAIL.
  Saved `attempt-2/continuation-observation.log`. Do not poll or start a duplicate.
- The prior conversational claim of eight processes was wrong: original
  21:59:11 UTC observation counted three engine-name processes, not daemon count.
  r2 executable permission and input hashes had already passed before launch.
- Reviewed recovery scripts and their Bash syntax. Only the local evidence
  analyzer was strengthened: wrapper/harness agreement, eight input hashes,
  valid timestamps/duration, final assertion marker for exit zero. Verified
  against actual attempt-one archive; a hash-consistent archive with deliberately
  inconsistent exit markers was correctly rejected. Saved analysis-validation.json;
  analyzer SHA256 `9EB2BB567E415F5F624FA8DDF73C866820988D991CCA20DD2426246DAE51B9A4`.
   At that historical point the r2 fixture was still running; packaging and cleanup
   were pending then. Both completed afterward; see the current status above.
- First attempt finished: notification for `sh_2294e5785001hPMqwEMpAVLOzY`
  and markers agree on 21:55:32–21:55:36 UTC Nov 29, test exit 126,
  filter/audit exit 0. Staged Windows-origin binary lacked executable permission;
  the initial node command was denied. No engine assertion ran. Correct staging
  with `chmod 700 neotunnel` and `test -x`; do not alter the binary or assertions.
- Attempt-one archive SHA256 `3E942E8865C9DE695F6AF8E7CB5AD8A9F7FAF5C4D80BEF022D90AAAA90A406C3`,
  ten manifest files verified locally. Failure-only capture was preserved.
  Host network differed only in RA-route expires 65448→65444; normalized
  network, nft tables and module lists match. Exact-root cleanup confirmed at
  `2026-11-29T21:56:52+00:00`. Local analysis/comparison/cleanup logs retained.
- Current retry: local `attempt-2/`; remote root
  `/tmp/vpn-aio-tunnel-integrated-20261130-r2`. Fresh preflight, mode 700/test -x,
  all eight input hashes and remote Bash syntax passed. Same fixture/binary,
  only runner paths changed. Launched with 2400s internal timeout plus 60s kill
  grace in private mount/network namespaces, private /etc/netns handles and
  fake systemctl; tool timeout 2700s. Existing shell
  `sh_22951688f001yRCJBQmAOR1hjc` awaits its completion notification.
  Start marker: `2026-11-29T21:58:53+00:00`. One read at 21:59:11 UTC found no
  end marker and three neotunnel-name processes, not an assertion result or
  daemon count. Do not poll, rerun or clean up an active root.
- On notification, verify this r2's start/end/result and harness markers against
  local launch-summary. Prepared local `attempt-2/package-evidence.sh`,
  `analyze-evidence.py` and `cleanup-verified.sh` are not yet executed on r2.
  Preserve only sanitized logs/evidence/audits, compare archive/manifest hashes
  and host state, then guarded removal of this exact root and verify absence.
  Never copy etc-private, identities, backup/full state/config. Completed first
  attempt and historical focused shells/roots are not rerunnable inputs.
- A fresh user continuation resumed qualification. Read the entire 1175-line
  adaptive fixture and pinned crypto/CPU source. Original fixture SHA256 is
  `635A67DDCC87FAC3D67B832029256AF8518F6F8C2C861436E6873F6C0F8BC0CD`;
  unchanged binary SHA256 is `B42860100EB85F51418AE91A84C3FFE57A003A0DB29F1489B8ED397D57313D61`.
- Local preparation root:
  `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-integrated-prep-20261130\`.
  Includes builder, complete `e2e-integrated.sh`, CPU and failure-capture helpers,
  runner/audit scripts, `fixture.diff`, `preparation.json`, `verification.json`.
  Fixture SHA256 `48AAC5C3860C110B3EA4B172BA15C4C1D94F6CCB6740016ED8CE588130FE9EAD`.
- Expected ciphers come independently from the first CPU flags/Features record,
  matching pinned source; both namespace peers share the CPU. a5 starts on the
  correct final IPsec rung. Rate-cap PASS and accounting SKIP are separate.
  Original guard block is byte-identical: no baseline ping or live packet capture.
  Failure-only sanitized snapshot runs before cleanup; HUP is limited to the
  fixture daemons and process cleanup to its private namespaces. No engine change.
- Local checks passed: Bash syntax for all prepared scripts, six CPU cases,
  exit 0/1/143 preservation even on capture/cleanup errors, capture order and
  setup/XFRM/daemon-key redaction. These checks are not runtime qualification.
- Read-only ubuntu-test preflight at `2026-11-29T21:54:01+00:00` passed: root,
  tools and TUN available; no engine processes/netns/config/unit; both services
  not-found/inactive; proposed `/tmp/vpn-aio-tunnel-integrated-20261130` absent;
  CPU has no AES, conntrack unavailable. Network/modules/hosts metadata saved in
  `preflight.log`. This is the initial snapshot before attempt one, not current
  host state; r2 is running as recorded above. Preserve sanitized evidence,
  audit and exact-root cleanup after its completion. No access to sweden,
  product/dependency edit, engine selection or commit/push.

## Guard focused-sequence reproduction — historical, completed before r2

- Scope: repeat the CPU-aware focused sequence, retaining all assertions and
  original failure status. Instrument state before cleanup, capture ICMP/ARP,
  and preserve sanitized evidence. This is separate from the historical full
  adaptive and standalone guard/lifecycle runs; no complete-suite PASS is claimed.
- Read-only preflight `2026-11-29T21:22:08+00:00`: root SSH/tool access verified;
  no netns or exact-name neotunnel/ctunnel processes; both services
  not-found/inactive; host config/unit and the fresh root absent.
- Inputs were uploaded to mode-700 `/tmp/vpn-aio-guard-repro-20261130`.
  Local artifacts: `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-guard-repro-20261130\`.
  Binary SHA256 remains `B42860100EB85F51418AE91A84C3FFE57A003A0DB29F1489B8ED397D57313D61`.
  Focused fixture SHA256 `A35F3B75A9A4C533B0CCC381C146A01C8EB100874284E738074EECDD9B3A7428`;
  private runner `4F96D411DF9228CFEFFA2F895887F241B2745769FFA70A03A67C4D688D2C5FF9`;
  wrapper `232796B22CCE3A6737CB1821E08EC6840E02E3454110607D05BF7A3BF9745E71`.
  Local/remote hashes and `bash -n` passed before launch.
- Sandbox: `timeout 1200s unshare -m -n`, copied/private `/etc`, fake systemctl,
  private netns handles. HUP targets only these two daemon PIDs. Capture adds
  a baseline and timing overhead; this successful rerun does not prove
  the earlier guard failure fixed. Engine code/binary is unchanged.
- Existing shell `sh_22932c358001MbT4W7lMhNv98M` completion notification and
  start/end/exit markers agreed: 21:25:25–21:32:50 UTC, 445s, exit 0, 19 PASS
  messages and zero FAIL messages (message counts are not independent test counts).
  Plain→ChaCha20 took 40s, AES-256→obfs 47s, hub safe rollback 62s. Pools,
  PMTUD, safe confirmation/two-sided rollback, guard, multi-master/removal,
  offline catch-up, orphan cleanup and down/FOU all passed in this sequence.
  Previously tested benchmark/forwarding/failover stages are omitted, so this
  is not a complete integrated suite.
- Guard baseline ping 2/2. Both packet traces show two unanswered requests
  while closed, then two matching request/reply pairs at 21:30:33–21:30:34 UTC
  after auto-off. Post-PASS snapshot has no guard table and `guard.on=false`.
  Earlier failure remains unclassified, not erased or fixed.
- Local `evidence.tar.gz` SHA256 matched remote:
  `AC93C11CB50D5F20D7533127D8F3A30CB9E703C231A9FD9FD4AA54D12F28E5E4`.
  All 16 manifest files verified in `verified-evidence/`; focused log SHA256
  `542CA02B6D358E86ECD7CF55173B264167A320881A21482D38B376750652C020`.
  `analysis-summary.json`, `host-network-comparison.json` and `cleanup-final.log`
  are local. No raw private `/etc`, identity or full state/config was copied.
- Final audit 21:33:13 UTC: no engine processes/netns/config/unit, four default
  nft tables, both services not-found/inactive; hosts file unchanged. Raw host
  network comparison differed only in IPv6 RA-route `expires` (65308/65350/65327).
  Removing only that time-dependent field made all address/route/rule snapshots
  identical; no host route was changed. After local hash verification and an
  executable-ownership check, removed only `/tmp/vpn-aio-guard-repro-20261130`.
  `FOCUSED_REPRO_CLEANUP_CONFIRMED` at 21:35:04 UTC confirmed absent root,
  processes/netns/config and normal networking. No test is active; do not
  rerun old shell IDs or treat the removed root as executable.
- Next qualification: a full CPU-correct integrated suite with explicit SKIPs
  and low-impact state capture, plus timing/baseline differences from the
  failed focused run. MikroTik/two-host, C-TUNNEL measurement, counters and
  engine/design selection remain open; no additional test was started here.

## State-save checkpoint — 2026-11-30, 00:45 (+03:30)

- Scope: finish the user's state-save request only. Both root state documents
  were read in full before this update. This checkpoint edits `PROGRESS.md`
  and `HANDOFF.md` only; no SSH, GitHub/release query, build, runtime test,
  install, cleanup, product/dependency edit, commit/push, `/compact` or `/new`.
- Fresh local observation at `2026-11-30T00:45:42+03:30`: repository root is
  `C:\Users\mef\Documents\OpenCode Projects\VPN-AIO`, branch `main`, HEAD
  `f7ed37ae5c49926b5956ce9064d6ff896f8566de`, version `7.1.2`. No remote fetch
  or fresh comparison with `origin/main` was performed.
- Pre-save status: four modified docs (`PROGRESS.md`, `HANDOFF.md`,
  `docs/README.md`, `docs/plans/tunnel-repositories-review-20261128.md`) and
  two untracked docs (`docs/plans/tunnel-module-roadmap-20261129.md`,
  `docs/plans/tunnel-poc-results-20261129.md`). Preserve all prior work.
- Runtime/cleanup statements below are historical observations from the
  2026-11-29 UTC runs. Latest recorded host audit: `21:01:46 UTC`; both exact
  remote test roots were absent and no test was active then. Current remote
  processes/services and continued existence of local evidence were not
  rechecked during this checkpoint. A separate guard PASS does not resolve
  the focused failure; conntrack SKIP is not PASS; no complete green suite.
- Primary open goal: qualify/design the tunnel module, including direct and
  reverse modes and an independent tunnel per abroad destination. Next tunnel
  gate is the original focused sequence with state capture at guard failure,
  followed by a CPU-correct integrated suite with explicit SKIPs. Release-tag
  CI/assets, OpenConnect traffic, level 2/3 upgrades, C-TUNNEL measurement,
  MikroTik/two-host interop and counter semantics remain separate open work.
  This checkpoint starts none of those tasks and selects no engine.
- Historical sections retain earlier version, deployment, backup and pending
  work observations. They are not current host state or execution instructions;
  do not act on stale process IDs, paths or old “next” steps. Current scope and
  open work are recorded here and in `PROGRESS.md`.

## Background — historical research and earlier gates (2026-11-29)

Historical next-step/full-suite-pending statements below predate r2 and are
superseded by the current handoff above. Other unverified work remains open.

- Current target: L2/L3 and port tunnels, with one Iran Tunnel-only controller
  managing multiple independent abroad servers. Iran's reduced installation
  uses the same panel shell with Dashboard, Core Settings, Panel Settings and
  Tunnel. Each abroad server must run full VPN-AIO with all modules; its inbound
  and user management stays there, and users reach those inbounds through the
  abroad host and tunnel. L2 must interoperate with both MikroTik and Linux.
  Tunnel/port usage is for monitoring, not quota; existing VPN-AIO inbound/user
  quotas remain on the full panel abroad. The previously requested tunnel/port
  speed caps remain a separate requirement. Load balancing is out of MVP;
  active/backup failover may be prepared for a later phase. No engine is selected
  and no implementation or installation is done.
- Peer setup can use SSH or short-lived enrollment. User explicitly provided
  SSH aliases `sweden` and `ubuntu-test` and authorized comprehensive testing on
  both. The initial documentation update did not connect or run tests; the
  isolated POC was performed later as recorded below. Preserve rollback and
  production isolation in any further testing.
- Persistent report:
  [بررسی هشت پروژهٔ تانل](docs/plans/tunnel-repositories-review-20261128.md).
  It records the eight pinned source snapshots, data-plane types, direction and
  pairing, configuration, controls/API, metrics/limits, packaging, licensing,
  candidate integration seams, known caveats and upstream references.
- The seven-repository report from 2026-11-28 was retained and extended. The
  changed BackPack, WatTunnel and Overal-Tun snapshots were diffed against the
  earlier clone; Kariz, C-TUNNEL, tuntunnel and Arange-tun had unchanged HEADs.
  NeoTunnel was reviewed from source/docs, including its kernel engine,
  userspace TUN and stream-mux paths, agent/pairing, panel/API, state, metrics,
  install and CI contract. The report distinguishes code observations from
  upstream documentation and upstream CI results.
- Read-only GitHub API evidence: pinned-HEAD CI succeeded for BackPack,
  WatTunnel, Kariz, C-TUNNEL and NeoTunnel; WatTunnel release workflow also
  succeeded. NeoTunnel's matching CI run is
  <https://github.com/neoauroraproject/neotunnel/actions/runs/44483076402>.
  No workflow run was returned for tuntunnel or Overal-Tun; Arange-tun's
  successful runs were for older commits. These are upstream CI results, not
  tests executed locally.
- Important design boundary: these repositories do not all implement the same
  thing. Port forwarding, a routed L3/TUN interface and a SOCKS egress are
  distinct contracts. NeoTunnel has both kernel links and stream/relay
  forwarding, but its nftables/netlink/module/route ownership is a system-level
  lifecycle, not a managed child process alone. User says separate permission
  was obtained from the authors of Kariz, TunTunnel and Overal-Tun; user says
  there is no need to retain the grant letter/scope beside dependency records.
  This is the user's statement, not independent verification. Public upstream
  and third-party dependency licenses still apply. BackPack's helpers are pinned and checksummed but introduce per-helper/glibc
  constraints. Specific details are in the report and roadmap.
- Roadmap:
  [نقشهٔ راه ماژول تونل](docs/plans/tunnel-module-roadmap-20261129.md).
  It covers candidate architecture, Core Settings provisioning side effects,
  full-panel abroad/Tunnel-only Iran roles, pair protocol, staged rollback,
  capability registry, accounting, wizard, failover phases and disposable test
  gates. Remaining decisions include exact MikroTik↔Linux L2 topologies, port
  forwarding/IP preservation, usage-counter semantics, SSH policy and
  encryption defaults. Tunnel quota is out of scope. No engine is chosen.
- Verification before the POC: source/documentation and read-only GitHub
  metadata only. The later isolated POC ran real builds and network tests on
  `ubuntu-test`; see the POC section below. No dependency addition,
  product-source edit, commit, push or release occurred. The pre-existing local
  `PROGRESS.md` edits were preserved.
- Changed project files in this task: report, roadmap, `docs/README.md`,
  `PROGRESS.md` and this `HANDOFF.md`. `git diff --check` passed with only
  the environment's LF/CRLF conversion warnings. No product tests were
  required or run for these documentation-only changes.
- Roadmap update recorded the current Core Settings contract: `GetCoresStatus`,
  `provisionedProtocols`, `StartProvision`/`runProvisionSteps`, sidebar
  permissions, soft navigation, private page cache, `ProcManager`, daemon
  manifest, positional permission bits and `CanUninstallCores`. It also records
  that Tunnel-only must not reuse the full-panel provisioned flag or VPN core
  init/restart side effects. User clarified server roles, L2 interop, no tunnel
  quota, and authorized comprehensive testing on both named SSH aliases.
- Next qualification gate: reproduce/classify the earlier guard ping failure in its original focused sequence with state capture at failure; a separate successful guard diagnostic does not resolve it. A complete CPU-correct suite with explicit SKIPs, real MikroTik/two-host interop, C-TUNNEL download measurement and counter semantics remain open before engine selection/integration. The authorized cleanup/e2e/documentation phase is closed; do not repeat completed tests or cleanup from stale shell IDs. Do not run an OpenConnect client on `sweden`.

## Tunnel engine isolated POC (2026-11-29)

- Latest continuation: all 23 C-TUNNEL Linux test packages ran with loopback up:
  21 passed in the full run; webpanel subsequently passed completely twice from
  a cwd containing its required `panel.go` fixture. Aggregate evidence is 22
  passing packages, not a single green full-suite run. The remaining conntest
  reverse-L4 `udpmux` throughput assertion failed in two of three focused
  repetitions (download 0; the passing repetition logged about 1 Mbit/s).
  Separate TCP/UDP transport tests for `udpmux` passed in both directions.
  Root cause remains unknown; do not equate this with total transport failure.
  These C-TUNNEL observations are historical; no C-TUNNEL rerun occurred in
  the cleanup/e2e continuation. Detailed results and
  evidence paths: [POC report](docs/plans/tunnel-poc-results-20261129.md).
- Pinned snapshots: NeoTunnel `51c8257f0603c35bae25a746e9a783852b90b981`,
  C-TUNNEL `5702a87a2650d9a3a870be178e6e277d32e48e37`. Built on Windows with
  Go 1.27.4, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`: NeoTunnel 25,992,887 B
  (SHA256 `B4286010…3D61`), C-TUNNEL 18,764,062 B (`F7432C38…7279`),
  engine 14,643,912 B (`70A85E15…0233`), local 17,775,038 B
  (`13744FC5…2F8B`).
- All POC work ran on `ubuntu-test` (`root@10.10.10.180`, Ubuntu 24.04.5,
  kernel 6.8.0-149-generic, x86_64, 4 CPU, 409G free, Docker 29.1.3 active,
  `VPN-AIO.service` inactive). `sweden` was used only for read-only host
  inspection and stayed untouched (`VPN-AIO.service` active).
- Sandbox: `unshare -m -n` with a bind-mounted `/etc` copy and a fake
  `systemctl`, because NeoTunnel's installer really creates
  `/etc/systemd/system/neotunnel.service`. The binary must be a real file named
  `neotunnel` (not a symlink), because the harness calls `realpath`.
- NeoTunnel run 1 passed all major checks: 6to4 ping, rename/persistence, VXLAN
  push add/remove, interactive menu creation, IPIP/FOU on UDP 3001, offline
  and automatic catch-up, control channel with TLS dropped, forwards on
  8080/9090, local/127.0.0.1/public access, tunnel test (~1.74/2.10 Gbit/s),
  benchmark (GRE fastest; L2 GRETAP/GENEVE/VXLAN ~7-8.6 Gbit/s; WireGuard
  ~472 Mbit/s; L2TPv3 ~490 Mbit/s), panel auth/overview/API, IPsec AES-GCM
  over GRE, WireGuard and NeoObfs.
- NeoTunnel run 2 reached NeoObfs then failed at "ping through tcp tunnel c1"
  (`Network is unreachable`). This was a harness defect, not an engine defect:
  the e2e reload uses `pkill -HUP -f "neotunnel daemon"`, but the binary was
  named `neotunnel-linux-amd64`, so daemons never got SIGHUP.
- NeoTunnel run 3 used a real copy named `neotunnel` and passed TCP/TLS, EoIP
  over GRE and UDP, transparent forward with the real client IP, PROXY protocol
  v1, relay (plain/encrypted/PROXY), SOCKS5+HTTP egress with loopback refused
  and password enforced, split-tunnel downloads, backup state+key, graphs
  history, panel traffic/MTU/live settings and smart queue. It stopped at "the
  slow download did not connect" because `ubuntu-test` has no
  `/proc/net/nf_conntrack` and no `conntrack` binary; that section needs
  connection tracking. Benchmarks in run 3: GRE 8.74/6.31, GENEVE 8.60/6.18,
  VXLAN 8.20/6.15, GRETAP 8.43/6.08 Gbit/s; L2TPv3 ~478-522 Mbit/s;
  WireGuard ~421-450 Mbit/s; 6to4 ~1.95-2.37 Gbit/s; direct 9.46/5.91 Gbit/s.
- NeoTunnel EoIP codec tests passed on Linux (GRE/EtherIP wire format,
  round-trip, padding, foreign-packet rejection). `TestLoopbackFrames` failed
  on `ubuntu-test` ("no frame reached the far TAP" over 127.0.0.1 and ::1 after
  bringing lo up), while the same EoIP passed in the real e2e; root cause not
  confirmed. Full `go test ./...` passed on Windows for all packages.
- C-TUNNEL: `go test ./...` failed on Windows (`syscall.Statfs_t` undefined,
  plus failures in `pkg/health`, `pkg/l4`, `pkg/tunnel`). Twenty-three Linux
  test binaries were built and run inside `unshare -m -n`; only 11 packages ran:
  PASS for `agent`, `catalog`, `cli`, `crypto`, `dpi`, `eoip`; FAIL for
  `engine`, `conntest`, `health`, `l4`, `localproxy`. Twelve packages did not
  run. Most failures were `dial tcp 127.0.0.1:...: network is unreachable` or
  "proxy never listened" because `lo` was down in the netns, so this run is not
  valid engine evidence. This initial result is superseded by the loopback-up
  run and focused repetitions recorded at the beginning of this section.
- Historical host side effect and cleanup, before the old 600s timeout: NeoTunnel's internal installer created and
  enabled `/etc/systemd/system/neotunnel.service` running the POC binary. It was
  stopped, disabled and removed; `/etc/neotunnel` was moved to
  `/tmp/vpn-aio-tunnel-poc-20261129/recovered-host-state/neotunnel`;
  `daemon-reload` ran. Verified clean: service not-found, no `/etc/neotunnel`,
  no POC processes/netns/links, normal routes, only default docker nft tables,
  `/etc/hosts` unchanged (221 B, mtime 2026-11-17), `VPN-AIO.service` inactive.
- Cleanup/e2e continuation (2026-11-30 local): removed the exact old root
  `/tmp/vpn-aio-tunnel-poc-20261129`, including its disposable `/etc` copies
  and recovered test identity. The earlier response's `20251129` date was a
  typo. Preserved local inputs and 27 C-TUNNEL logs (53,153 B) are under
  `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-tunnel-poc-preserved-20261129\`.
- Historical rerun root (now removed): `/tmp/vpn-aio-tunnel-e2e-20261129`; identical NeoTunnel
  binary/hash, private mount/network namespaces, private `/etc`, fake systemctl,
  and 2400s internal timeout. First run exited 1 at its fixed AES-128 log
  assertion; the engine actually selected ChaCha20. Source `CryptoRungs`
  deliberately prefers ChaCha20 when either endpoint lacks AES-NI, and this
  VM's CPU flags lack AES. The second run verified ChaCha20 recovery (~40s),
  real ping, API state and cipher events, then exited 1 at a second fixed
  AES-128 assertion about preserving the current automatic step.
- Only the independent harness copy changed; engine/product code did not.
  Current harness `e2e-isolated-adaptive-crypto.sh` SHA256:
  `635A67DDCC87FAC3D67B832029256AF8518F6F8C2C861436E6873F6C0F8BC0CD`.
  Prior attempt logs: `e2e-rerun.log`, `e2e-adaptive-crypto-attempt-1.log` in
  the local preserved directory. `bash -n` passed. At 20:33:57 UTC Nov 29,
  preflight confirmed empty netns, no exact-name neotunnel/ctunnel processes,
  absent host config/unit. A prior argv-based process check matched itself.
- Fresh read-only continuation after the user's «ادامه بده»: at
  `2026-11-29T20:44:04+00:00`, the final log passed through port-order,
  backup in 19s, primary recovery in 61s and second-backup selection in 13s;
  final-end.txt was absent. A later process-tree check confirmed the original
  timeout wrapper and harness remained active, not just orphaned daemons.
  During this private-mount execution, host `ip netns list` showed the three
  test names and `Peer netns reference is invalid`; final cleanup must be
  assessed after the run, not inferred from this in-progress observation.
- The remaining CPU-dependent last-rung fixture was confirmed by the hub
  daemon: a1 moved plain→ChaCha20 at 20:44:22 UTC and a5 moved
  ChaCha20→AES-128 at 20:45:18 UTC. On this CPU the last IPsec cipher is
  AES-256, so the 150s expectation of an immediate obfuscation layer from
  ChaCha20 is invalid. The prepared `e2e-focused-tail.sh` uses CPU-derived
  first/last ciphers, retains pairing and remaining auto-encryption, pools,
  PMTUD, safe-apply, guard, multi-master and teardown assertions. SHA256:
  `ECB37EFCEFA0FAB579DDD06CD0F132EFE31BBDB0AA635D9BF8E64E84B3558052`.
  The full adaptive run indeed ended at `a5 did not get its NeoObfs layer`,
  exit 1, 20:34:33–20:47:13 UTC (760s). The log has 43 PASS messages, one of
  which combines rate-cap PASS with explicit conntrack/accounting SKIP; this
  is not a count of independent passing tests or a full-suite PASS. a1
  recovered in 48s; last-rung and subsequent sections did not complete.
- Preserved `e2e-adaptive-crypto-final.log`: 21,719 B, local/remote SHA256
  `FDC03906C70C39F01A7686F4DF8DE06C1B88A18004B7E28B274B3F79A5DA0936`.
  Post-run audit: no exact neotunnel/ctunnel processes, empty netns, absent
  host config/unit, neotunnel/VPN-AIO both LoadState=not-found and
  ActiveState=inactive, normal host routes, four default ip/ip6 nat/filter
  nft tables only. This audit predates the focused run, not its final cleanup.
- The focused fixture started at 20:48:04 UTC after clean preflight, with
  unchanged binary/hash, private mount/network namespaces, copied /etc,
  fake systemctl and a 1200s remote timeout. The initial local tool shell
  `sh_2291093c90011RkCo7Mf5ySt0x` hit its mistakenly short 60s timeout;
  at 20:49:31 UTC the same remote wrapper PID 42920, timeout PID 42924,
  harness PID 42925 and two daemons were still active. a1 ChaCha20 recovery
  passed in 40s and a5 started from CPU-specific last cipher AES-256.
  No rerun occurred. Read-only waiter shell `sh_229123e69001WYb9Tx4GlqgIrK`
  used pidfd readiness for that wrapper and confirmed focused-end.txt and
  FOCUSED_EXIT_CODE; its result was received. These process IDs are historical.
- Focused result received: 20:48:04–20:53:09 UTC, 305s, exit 1. a1
  ChaCha20 recovery took 40s; the a5 obfuscation layer appeared in 46s,
  carried traffic and disappeared again after manual cipher selection.
  Pools/invalid ranges, PMTUD on both peers, safe-change confirmation and
  two-sided rollback with the agent path cut all passed (hub rollback 61s).
  Guard auto-off removed its table and logged the action, but the following
  client→hub ping failed. Subsequent multi-master and teardown assertions
  were not reached. Do not attribute this new failure to the engine or
  fixture without evidence.
- Focused log preserved: e2e-focused-tail.log, 4,403 B, local/remote SHA256
  `53AC1545F48BE15C2D9B5496E338DD2021392724F2A8FA7D289952B1B8A05064`.
  Fresh 20:53:35 UTC audit confirmed empty netns, no engine processes, absent
  host config/unit, both services not-found/inactive, default nft tables only.
  Host and fresh-netns icmp_echo_ignore_all=0, rp_filter all/default=0.
- New diagnostic/lifecycle fixture (outside repo only) SHA256
  `C81291AC375AAFA0B3E400ECDF0DFB90400C9BA5070E0D9A6E4C715BB45CFDE0`;
  runner SHA256 `F295F159F96F4B66171C14A895A8BDFF1A27FDB2197C11F869F529E6166B4315`.
  Syntax and clean preflight passed; the 900s private mount/network run in
  shell `sh_229189e75001fCO3cieWiaW3Tr` completed with 1200s tool allowance.
  It retained original guard assertions and recorded baseline ping,
  nft/routes/neighbors/sysctl and late ping; any failed guard assertion would
  remain FAIL/exit 1 while independent lifecycle checks continued.
- Final diagnostic result: 20:56:51–21:00:33 UTC, 222s, exit 0. Baseline ping
  2/2, post-auto-off ping 2/2 and late ping 3/3 passed. Saved rules had no
  guard table; routes/neighbors and ICMP policy were normal. Both masters'
  colliding t1/subnet handling, persistent local-only removal, offline peer
  removal/catch-up, orphan-interface doctor/daemon cleanup preserving an
  unrelated interface, disposable IPsec/rules/config cleanup and FOU down
  all passed. This isolated run did not reproduce the focused guard failure;
  the earlier failure is not erased or classified as fixed.
- Preserved e2e-guard-lifecycle.log: 8,791 B, local/remote SHA256
  `2C927746389D7C4223C366586D536937DD8A7A5C9A68938294C570800393C0CC`.
  All six final/focused/guard start/end files were copied and hashes matched.
  Local preserved directory contains all five recent attempt logs, harnesses,
  runner/build helpers, timing files, 27 C-TUNNEL logs and final-host-cleanup.log.
- Final audit at `2026-11-29T21:01:46+00:00`: no engine processes, netns or
  host test links, normal routes, policy rules 0/32766/32767 only, four
  default nft tables, absent host config/unit, both services not-found/inactive;
  /etc/hosts 221 B with Nov 17 mtime. After evidence/hash checks, removed only
  `/tmp/vpn-aio-tunnel-e2e-20261129` with exact-path/symlink/process guards;
  verified both that root and `/tmp/vpn-aio-tunnel-poc-20261129` absent and
  FINAL_CLEANUP_CONFIRMED. No test is active; remote rerun paths are gone.
- After the client-reported server restart, resumed only local document
  synchronization using the saved state and audit; no completed test or
  remote cleanup was repeated, and no new host state was inferred.
- Still unverified: guard failure cause and a single green full suite,
  real MikroTik interop, full C-TUNNEL management qualification, repeated
  `udpmux` measurement failure, exact counter semantics and engine selection.
  Loss-induced forward failover and recovery passed in multiple namespace
  runs; this does not prove two-host or L2 failover qualification.

## Previous task — VPN core version/security review (2026-11-29)

- sing-box 1.14.6, libreswan 5.3.3 and ocserv 1.6.0 with RADIUS were built and
  committed/pushed; tag `v7.1.2` was pushed. Real TLS, RADIUS and DTLS handshakes
  succeeded. User traffic over the OpenConnect tunnel and the GitHub Actions
  result for the release tag were not verified in that task.
- StrongSwan, accel-ppp, telemt, xl2tpd and the OpenVPN branch decision remain
  follow-up work. Exact historical verification and safety constraints remain
  in [PROGRESS.md](PROGRESS.md). No live service change is authorized by that
  saved status.

## Previous task — v7.1.0 release + live sing-box runtime testing (2026-11-28)

Historical checkpoint: the incomplete OpenVPN/Hysteria Realm work described
below was later recorded as completed/tested by the v7.1.1 cycle in
`PROGRESS.md`. Those old next steps are superseded; backup and live-host
observations in this section have not been rechecked in the state-save task.

- Released **v7.1.0** (version bump from 7.0.2): pushed `main` + tag, both
  release/validation CI succeeded, amd64/arm64 assets + SHA256SUMS verified.
  User updated the live host `sweden` to v7.1.0 themselves.
- With the user's explicit, repeated authorization, ran live operational
  tests directly on `sweden` (not just code review): created real inbounds
  through the panel API, ran the actual bundled `sing-box check`, and
  inspected running processes/network connections. A full backup was taken
  first at `/home/ubuntu/assistant-test-backup-20261128/` (DB, sing-box
  config, running binary) and has not yet been restored — see
  [PROGRESS.md](PROGRESS.md) for exactly what state that leaves.
- **Snell**: verified end-to-end (real inbound created, `sing-box check`
  passed, instance running). Key semantics captured as a learned note: a
  manual JSON `users[]` entry needs both `password` and `userkey` (the panel
  reads `password` for validation, sing-box itself only honors `userkey`);
  the UI form already emits this correctly. Valid `version` is `5` or `6`,
  not `4`.
- **Listen fields** (tcp_fast_open/tcp_multi_path/udp_fragment/keep_alive):
  verified end-to-end the same way.
- **Cloudflared**: found and fixed **five separate real bugs** that each
  independently made this protocol non-functional (committed as `cfa97d22`):
  a missing `with_cloudflared` build tag on the bundled sing-box binary, and
  four separate code paths in the panel (`validateSingboxLimits`,
  `saveSingboxInbound`, `runtimeInbound`, `applyGroup`) that unconditionally
  required a managed `users[]` array / `listen_port`, which cloudflared
  (an admin-token-only tunnel client) never has. The last one was the most
  dangerous: it failed silently, stopping the whole sing-box process group
  with no visible error. After all five fixes, the user supplied a real
  Cloudflare Tunnel token from their own Zero Trust dashboard; the rebuilt
  sing-box instance showed four live UDP connections to Cloudflare's edge
  (198.41.192.0/24:7844) — a genuine live tunnel, not just config
  acceptance. The test inbound was deleted after confirming; the user still
  needs to delete the test Tunnel from their own Cloudflare dashboard.
- **OpenVPN endpoint — bug found, fix in progress, NOT complete**: the
  `addOpenvpnServerEndpoint()` template in `core.html` put an extra `name`
  field in each user object that real sing-box rejects
  (`unknown field "name"`); fixed locally (uncommitted) to emit only
  `username`/`password`. After that fix, a *second*, same-shape bug
  surfaced: the bundled sing-box binary is also missing the
  `with_openvpn` build tag, so even a correctly-shaped OpenVPN endpoint is
  rejected at the sing-box layer with "OpenVPN is not included in this
  build". This was not fixed or re-tested before this save — next session
  must add `with_openvpn` to `build/backend/build.sh`, rebuild sing-box on
  `sweden`, and re-verify.
- **Hysteria Realm**: NOT operationally tested in this session (only
  earlier browser-shim tested in a prior session, which does not exercise
  real sing-box).
- New working method captured for future sessions: `sweden` has a real
  Go+gcc toolchain reachable over SSH (a temporary Go install in
  `/tmp/go-toolchain` plus the project's full source copied via `scp`/`tar`
  builds the real panel binary with `CGO_ENABLED=1`, unlike cross-compiling
  from this Windows machine, which silently produces a stub
  `go-sqlite3` that crashes on startup — this happened once and was
  recovered from a backup with no data loss). The bundled sing-box binary
  itself was separately rebuilt via `docker run ... golang:1.25.5-alpine`
  with a corrected `-tags` list, reusing the already-installed `docker` and
  the project's pinned `vpn-aio-limits` patch.
- Full detail, exact file list, and the precise next steps are in
  [PROGRESS.md](PROGRESS.md) — read it first in any continuation of this
  task before touching `sweden` again.

## Historical predecessor — seven tunnel repositories (2026-11-28)

- The first seven repositories were reviewed in a prior task and their report
  is now extended by the eight-repository report above. Its source links and
  details remain pinned to the original snapshots; consult the report's
  2026-11-29 snapshot update for current BackPack/WatTunnel/Overal-Tun notes.
- At that time the checkout was observed at `7d688912ecc807d13f1023a0e272d5636bc1c486`,
  version `7.0.1`; that observation is historical and does not describe the
  current checkout. The previous review was source/documentation research only;
  no local runtime, throughput, kernel or ARM64 test was claimed.

## Prior checkpoint — v7.0.0 released and verified (2026-11-28)

- Remote `main`, local HEAD and peeled tag `v7.0.0` all resolve to
  `6f2ef77deee873f6f2551c14c0fd17e103ef0ce1`; `config/version` is `7.0.0`.
  Only `PROGRESS.md` and `HANDOFF.md` are modified (state-save, not committed).
- v7.0.0 content: bundled sing-box upgraded to **1.14.5** (limits patch
  re-ported, builder `golang:1.25.5-alpine`, release CI cache key now hashes
  `build.sh` + patch); removed features migrated (`block`/`dns-out` -> action
  rules, `geosite` -> remote `rule_set`, explicit `http_clients`); UI for the
  1.12–1.14 TLS/Hysteria2/ShadowTLS/DNS options; sing-box base-config editor,
  "Set Cert from Panel", two-line VPN Services chips; dashboard/core UI; and
  the Hysteria picker -> sing-box `hysteria2` fix.
- Release CI **46069263983** and Ubuntu validation **46069258533** succeeded.
  Public assets downloaded on `sweden`: `sha256sum -c SHA256SUMS` OK for amd64
  (409,505,056 B, `84da4e5f...`) and arm64 (403,888,912 B, `d0035344...`);
  `VPN-AIO-amd64 -v` = `7.0.0`; latest-release API = `v7.0.0`.
- Verification: `go build ./...` OK, `go vet` clean, `./web/... ./sub/...`
  tests pass except `TestCustomGeoValidateURL` (isolated-netns DNS only);
  `node test_unit/export_test/singbox.test.js` PASS; the docker-built 1.14.5
  core ran `TestSingboxAudit` with 26 PASS / 1 SKIP (by design) / 0 FAIL.
  A disposable-container browser check confirmed core-card order, lock tag,
  base-config editor, dashboard tile and two-line chips, and created a
  Hysteria2 sing-box inbound through the UI; its generated config ran and
  carried real traffic (wrong obfs password timed out as a negative control).
  The container and temp files were removed.
- Not verified: the embedded sing-box inside the released 7.0.0 binaries was
  not extracted/executed; the full runtime suite was not run against the
  released build; ARM64 runtime, 13-distro matrix, installer contract,
  VM/systemd/kernel and physical mobile were not run. Snell, listen
  keep-alive, cloudflared, sing-box OpenVPN server and Hysteria2 Realm are
  not implemented yet.
- Live host: last observed running **6.6.0** (user-deployed, verified
  2026-11-27); not re-checked today and untouched by the 7.0.0 work. The
  upgrade is the user's action with explicit authorization; the assistant
  only verifies. Stray old panel PID 510411 and its sing-box PID 531113 were
  not touched.
- Next: run the full sing-box feature runtime suite against the released 7.0.0
  artifacts, then implement the remaining approved options. See
  [PROGRESS.md](PROGRESS.md) for the detailed state.

## Historical status — v6.5.0 release verification (2026-11-27; superseded by v7.0.0 above)

- Remote main, local detached HEAD and peeled `v6.5.0` tag all resolve to
  `a52abcd71639f74c6d3b3f57102ea435125ae4eb`. Source and picker fixes are
  committed/pushed. Earlier statements below about uncommitted fixes or no
  release are historical; current evidence is here and in [PROGRESS.md](PROGRESS.md).
- [Release CI 45991545057](https://github.com/robin808far/VPN-AIO/actions/runs/45991545057)
  and [Ubuntu validation 45991539428](https://github.com/robin808far/VPN-AIO/actions/runs/45991539428)
  completed successfully. [v6.5.0](https://github.com/robin808far/VPN-AIO/releases/tag/v6.5.0)
  is public Latest, not draft/prerelease, with amd64/arm64 binaries and SHA256SUMS.
- Downloaded both complete public binaries on `sweden`: checksums match the
  downloaded manifest and GitHub digests; both execute `-v` as `6.5.0` (amd64
  natively, ARM64 under temporary QEMU user emulation). Full artifact hashes and
  sizes are in PROGRESS.md.
- Examined actual architecture-specific embedded sing-box files because CI
  reused daemon caches. Both have the `vpn-aio-limits` marker and execute
  `version` as `1.12.14` with `with_v2ray_api`. amd64 core SHA-256 matches the
  previously runtime-tested `6ea33f44...`; ARM64 core SHA-256 is `00c6e6bb...`.
- Installer caveat resolved: Git index and public raw `main` copies of both
  `install.sh`/`deploy.sh` use LF; CRLF is confined to local working copies.
  No source changes or installer execution were required.
- Removed only this continuation's verification directories (including extracted
  QEMU/sysroot); no host packages installed, panel/container started, or live
  service/database/listener changed. The original sibling `VPN-AIO` checkout's
  unfinished Nodes changes were only inspected and remain untouched.
- This continuation changes PROGRESS.md and HANDOFF.md only, without a new
  commit/push. Private candidate matrix/UI/runtime results remain attributed to
  that candidate, not the public CI binaries. Full ARM64 runtime, VM/systemd/kernel
  and physical mobile qualification remain unperformed. Release verification is
  complete; production deployment still requires separate user authorization.

## systemd install test on WSL2 Ubuntu 24.04 (2026-11-27)

- Public v6.5.0 installed and runs under systemd (enable, restart, kill -9
  recovery, distro restart all OK; panel HTTP 200). Microsoft WSL2 kernel, so
  not a full VM/stock-kernel qualification.
- Unfixed installer defect: non-interactive installs hang/fail on `/dev/tty`
  prompts (`deploy.sh` ~458/505). Details in PROGRESS.md.
- Test distro, `.wslconfig` and temp files removed (user-approved). Docs pushed;
  no source change since v6.5.0, so no 6.6.0 release.

## Historical audit — independent 6.1.0 review on sweden (2026-11-25)

The current user authorized review and isolated testing on `ssh sweden`, plus handoff updates. The published 6.1.0 sing-box integration has important defects; the local managed-account remediation below has passed isolated Linux verification but is not deployed or released. Read [the full review](docs/releases/6.1.0-audit-20261125.md) before deploying customer sing-box inbounds.

- Reviewed release `v6.1.0` at `b9dad8618c0f793b1036850f851802ff4f439ce8`, plus main `60951c62e3d5624cb1694868ac1387ae6d1d2144`. The latter changes only the CI checkout; runtime source is identical. GitHub's successful release run is <https://github.com/robin808far/VPN-AIO/actions/runs/45560156102>.
- The live host already had the official 6.1.0 panel installed at 06:34 UTC before this review. Verified `/opt/VPN-AIO/VPN-AIO-amd64`: **403,042,152 bytes**, SHA-256 `60ec1bc3714747b48db87abc283f2e944cd4ce7c8fd38040e5d6f9fcf8d31919`. Kept that exact release binary and the active systemd service.
- Installed only the optional release-bundled **sing-box 1.12.14** at `/opt/VPN-AIO/bin/sing-box` (SHA-256 `b2ae95c753335acd51a18c5a605621c82ca7520f5d17fd3e2dbdea2f159cc834`). Added `singbox` to the existing `provisionedProtocols` manifest, preserving ten prior entries. The core is left **idle**, with no production sing-box inbound. Status incorrectly leaves its version blank because it invokes `--version` instead of `version`.
- Before those host changes, made root-only rollback snapshot `/var/backups/VPN-AIO/audit-6.1.0-20261125T072851Z/`: binary, consistent SQLite backup (`integrity_check=ok`), service unit and configuration archive. Directory 0700, files 0600. Previous backups retained.
- Live production data preserved: **4 enabled inbounds (3 VLESS, 1 AWG), 1 account, 1 panel user, 0 nodes, 0 API tokens**. All three existing VLESS profiles (XHTTP/TLS, WS/TLS, XHTTP/Reality) successfully carried trusted external HTTPS. Live panel/subscription HTTPS, DB integrity and a temporary local sing-box VLESS tunnel passed; **11/11 final host checks**.

### Findings in the published 6.1.0 binary (pre-remediation)

- **Security/accounting:** a reseller granted a sing-box inbound receives unowned raw `users` credentials; raw users do not enter Clients/account management; transferred traffic is not accounted and a 1 KiB quota allowed repeated 128 KiB transfers. Do not regard sing-box limits as enforced.
- **Sing-box GUI/storage/runtime:** the draft lives on the modal Vue instance but submit reads another object; GUI submits Xray settings. Model round trips discard `core` and raw user settings. Create/edit restart before DB commit and see old state. Invalid configs are stored and runtime errors are swallowed. Engine changes are acknowledged without persisting `Core`. Several GUI defaults fail the bundled core's check.
- **Uninstall:** sing-box counts are absent from `inboundCountsByCore`; engine-aware ownership is missing from deletion. A disposable fixture reported zero inbounds, accepted core uninstall without an inbound disposition, removed the binary and left the inbound enabled. This was NOT run on the live host.
- **UI:** Inbounds → Nodes → Inbounds produces `INBOUND_SECTIONS` redeclaration; the inbound modal remains detached and does not open. Repeated visits retain WebSocket callbacks (1→2→3). Persian mobile rail dialogs are unusable because an unconditional RTL `row-reverse` overrides the mobile column layout; pane measured 32 px wide at x=766.7 in a 388 px viewport.
- **Nodes:** form-encoded API-token creation fails (`name/scopes` lack form tags); JSON token creation works. Rename is not saved. Bare IPv6 URLs lack brackets. Authentication/scopes/revocation and real prefixed worker probes/reads passed. Remote inbound/client mutation and traffic sync remain unimplemented, as previously documented.
- **Other:** fresh sing-box base-config save fails until its directory exists; raw share-link generator selects the first user, loses WS/Reality fields, can panic for Hysteria2 without obfs, and mishandles password URI encoding. Manual release dispatch does not check out its requested tag. Full evidence and source locations are in the review.

### Verification and retained evidence

- Full existing Go suite: **2,308 passing test/subtest results, zero failures** with CGO/SQLite. Four opt-in skips were then independently executed and passed: AWG kernel attributes, AWG handshake/counters/peer removal in private mount/network namespaces, OpenSSH+sshpass forwarding in a disposable container, and live MASQUE add/remove/re-enable with the exact bundled Xray.
- `go vet ./...`, all six frontend Node scripts and the installer contract passed. Existing tests did not cover the new sing-box/soft-navigation failures.
- Exact public binary: Happ HTTP **53/53**; disposable lifecycle/native-core/transport/uninstall **30/30**; legacy accounts HTTP **34/34** with the pool assertion corrected in a staged test copy to accept a valid empty list. Its missing-core OpenVPN refusal is not proof of certificate validation.
- New feature HTTP **20/29**; extended pages/auth/Reality/engine checks **29/32**; isolated sing-box uninstall safeguards **0/3**. Eleven independent direct regression expectations also failed (twelve result events include their parent test). These are unresolved product findings, not successful checks.
- Fresh lean installation **7/7**: only the base geo pair was embedded; saving the first Iran rule fetched `geoip_IR.dat` (16,350,058 bytes); real Xray validation and restart succeeded.
- Browser exercised actual UI, payload generation and navigation, including Persian desktop and a phone-width iframe. `browser-findings.json`, screenshots and HTTP/Go logs retained. No real ARM machine or current real-device Happ/global-option test; no claim of end-user validation for every native protocol on every OS.
- Server scripts/results: `/home/ubuntu/vpn-aio-audit-6.1.0-20261125/codex-review/`. Local scripts/results: `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-610-review\`. Production credentials/subscription tokens were not printed or added to the handoff/report.
- Review checkout: `C:\Users\mef\Documents\Default Project\VPN-AIO-review-6.1.0`. The original `VPN-AIO` checkout is behind main and contains uncommitted user work; it was preserved. At the time of the initial audit no product fixes, commits, pushes or releases had been made; the uncommitted local remediation candidate is recorded below. The original checkout remains untouched.
- Source/runtime verification is complete for the exercised paths: the managed-account candidate maps native users into accounts, memberships and traffic rows, enforces supported quota/expiry, and refuses unsupported limits/operations. The 2026-11-27 continuation below also implements panel-managed ShadowTLS multi-inbound chaining. This is not a claim that sing-box is problem-free overall, and the published/installed 6.1.0 binary was not updated by the local remediation. The latest isolated full suite, vet/build, chained runtime test, and amd64 verification candidate passed; the previously recorded scoped lifecycle/browser checks belong to the earlier candidate. Remaining platform/UI qualification and separate release approval are recorded below. Older notes are historical and superseded by the latest continuation.

### Latest continuation — panel-managed ShadowTLS chaining (2026-11-27)

- Added `SingboxDetourInboundID` as an internal inbound relation (`json:"-"`) and an idempotent `migrateDetourInboundIDs` backfill. The migration resolves existing raw detour tags, persists only the relation column transactionally, and leaves settings JSON unchanged. It runs before sing-box startup and during process restart.
- Refactored sing-box runtime/config operations to operate on connected process groups. Each group has one root process/config/stats API port; rendering uses current generated tags. Cycles, self-detours, missing targets, and non-sing-box targets are rejected. Deleting a target clears references, stops old standalone processes before group startup, and restarts remaining groups. A chained process reports user stats with `InboundId = 0` to avoid double attribution while retaining per-member inbound rows.
- Added the ShadowTLS detour selector to the inbound form and handling in the modal. Local `node test_unit/export_test/singbox.test.js` passed and exercises self/Xray-target filtering plus select/clear behavior. The disposable browser smoke used SSH tunnel `127.0.0.1:22345`: login, inbound list, and Add/Edit inbound modal rendered; the sing-box Shadowsocks target on port 23457 was created in the UI. The API-created ShadowTLS front on port 23458 displayed the selector, which listed only the managed sing-box target; selecting it wrote raw `detour: "inbound-127.0.0.1:23457"`, and saving returned HTTP 200. The resulting runtime had one active `server-2` process containing both inbounds and a shared stats API group; the old standalone `server-3` process was not running. The group config contained both tags and the detour.
- The smoke also found a separate picker omission: `Protocols` had no ShadowTLS entry, so Add could not create it. Added `Protocols.SHADOWTLS` and the `ShadowTLS` label to `web/assets/js/model/inbound.js`, with regression assertions in `test_unit/export_test/singbox.test.js`. Rebuilt candidate `6bdbeb42dcdb7f55199235a83428d46466baa3bd2a77fa7428a3bded741cbae2` (271,661,032 bytes, version 6.1.0); the Add dropdown then visibly listed `ShadowTLS`. A new UI-created ShadowTLS inbound on port 23459 was accepted with HTTP 200 and persisted with version 3, a users array, and the entered handshake server. Its no-detour configuration ran separately as `server-4`. The disposable container was then removed.
- Focused group/render/migration tests passed, including `TestSingboxMigrationBackfillsStableDetourID`. The opt-in real patched-core test `TestSingboxAuditBundledShadowTLSV3ManagedMultiInboundRuntime` passed in a private network namespace; it verified the generated two-inbound process config and an end-to-end proxied HTTP request through the managed ShadowTLS → Shadowsocks chain.
- Full Linux `CGO_ENABLED=1 go test -count=1 -timeout=15m ./...`, `go vet ./...`, and `go build ./...` passed in a private mount/network namespace with loopback, local `example.com` DNS, `GODEBUG=netdns=go`, and the lean geo asset path. The suite included the managed chained runtime test.
- Final refreshed isolated amd64 candidate: `/home/ubuntu/vpn-aio-managed-accounts-20261125/build/out/VPN-AIO-amd64`, **271,661,024 bytes**, SHA-256 `cb476c47d61ea93011011c11e8cb421e786a296173a7bae1791295d0a1834914`; `vpn-aio-limits` marker confirmed and `-v` reports 6.1.0. Built with `bash ./build.sh --quick --skip-bundle --geo-lean`, reusing cached Xray/geo and daemon bundle. This is a private verification candidate, not a release artifact. An intermediate build was superseded after hash comparison showed the isolated copy lacked the new UI templates; the templates and Node regression test were synced and the final candidate rebuilt.
- Historical pre-picker-fix attempt: the existing `audit-shadowtls-target` inbound was Xray, so its core selector was disabled, and the Add dropdown omitted ShadowTLS. A first API/JSON-editor attempt also exposed the managed-users-array validation and replacement issue. This is superseded by the completed browser qualification in lines 40–41 above.
- Fresh observation (2026-11-27, this session): picker-fix candidate 6bdbeb42... passed the 13-distro disposable container userland lifecycle matrix (13/13) on sweden (	est_unit/container-matrix.py --binary build/out/VPN-AIO-amd64 --expected-version 6.1.0, run as root). The matrix is container userland only; no VM/systemd/kernel qualification. The reported results path was not found during a later sweden check; pass recorded from observed command output. Installer contract/full browser harness reruns for 6bdbeb42..., ARM64 packaging, VM/systemd/kernel, and physical mobile qualification remain pending. The previously recorded four review/audit containers and live listener on port 12301 were not accessed. Commit 122e8866b5e294254144b16a8d5ba88e681294cf was explicitly pushed to origin/main; the picker-fix follow-up remains uncommitted locally. No release or production deployment was made.

### Earlier mitigation candidate (not deployed; superseded below) — 2026-11-25

- Built `VPN-AIO-candidate` on `sweden` from the uncommitted review checkout. Build, full Go suite, `go vet ./...`, installer contract, exact sing-box defaults, `softnav.test.js`, and `singbox.test.js` passed. The candidate's HTTP regression suite passed **19/19** checks covering token form binding, node rename, fresh base config, version display, explicit refusal of unsupported raw-user/quota operations, post-commit listener start/edit/disable/enable/delete, invalid-config rollback, core uninstall safeguards, and a real local VLESS transfer.
- Rechecked Persian mobile inbound form in Chromium against the candidate at a **388×842** iframe viewport. The modal is 372px wide, uses a column layout, the Identity section is 332px wide with three visible inputs, and the document has no horizontal overflow. Browser console had no errors. Capture: `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-610-review\persian-mobile-fixed.png`.
- At this intermediate stage raw sing-box users remained unmanaged; that limitation is superseded by the managed-account remediation below. This candidate rejected operations whose limits or ownership it could not enforce. Engine switching was explicitly rejected.
- Disposable evidence and candidate remain under `/home/ubuntu/vpn-aio-fix-610-20261125/out/`. After validation, removed only the named `vpn-aio-fix-610-ui` container and its dedicated `vpn-aio-fix-610-net` network, and stopped the local SSH tunnel on `127.0.0.1:22062`. Production panel, database, and service were not changed.

### Managed-account remediation verification (not deployed) — updated 2026-11-26

- Local review worktree: `C:\Users\mef\Documents\Default Project\VPN-AIO-review-6.1.0`, dirty and detached at `60951c62e3d5624cb1694868ac1387ae6d1d2144`. No commit, push, release, production database or live service change was made during this remediation. Preserve unrelated worktree changes.
- Native sing-box `users` now migrate/project through `Account`, `AccountInbound` and `ClientTraffic`; account policy edits project to memberships while native users retain credentials. Per-user V2Ray-compatible stats use `v2ray.core.app.stats.command.StatsService`.
- Supported account/inbound quota and expiry are applied by traffic state and listener refresh. Speed/IP policy is enforced through the shared sidecar and patched bundled sing-box; physical-device counting remains rejected because sing-box cannot enforce it honestly. Bulk edits and depleted-user sweeps fail closed. Legacy quota, expiry, enable, Telegram ID and reset paths use the account-aware service; Xray memberships request reconciliation when runtime policy changes.
- Current Go source was copied to the isolated, non-Git test tree `/home/ubuntu/vpn-aio-managed-accounts-20261125` on `sweden`. After the controller, rename-compensation and reseller bulk-policy fixes, `CGO_ENABLED=1 go test -count=1 -timeout=10m ./...`, `go vet ./...` and `go build ./...` passed in private network namespaces, and the opt-in runtime test passed again. The full test used a local dnsmasq fixture for `example.com` and `GODEBUG=netdns=go`; no external DNS or host network namespace was used.
- The opt-in real VLESS → SOCKS → local HTTP → stats/quota runtime test passed in a private network namespace. Its temporary sing-box binary was built from tag `v1.12.14`, source revision `f56d9ab94569d46a48bfc2bcd97eea566ad365c8`, using Go 1.23.1 and the `with_v2ray_api` build tag, under `/tmp/vpn-aio-managed-accounts-singbox-build/sing-box`. This focused test binary reported `version unknown` because the build omitted version-stamping linker flags.
- Follow-up stamped build: the release-script sing-box command was rebuilt with resource caps from tag `v1.12.14`, verified source revision `f56d9ab94569d46a48bfc2bcd97eea566ad365c8`, all configured tags including `with_v2ray_api`, and the version linker flag. `/tmp/vpn-aio-managed-accounts-singbox-stamped-20261126/sing-box` is statically linked and stripped, reports version `1.12.14` and the expected tags/revision, and has SHA-256 `84b794b4bf2e2185c3657f88b08e672e52b2163624a1708011457ba4355782b0`. The real VLESS/stats/quota test passed again against this exact artifact in a private network namespace.
- Historical, superseded: at the initial managed-account verification stage, `backend/bin` and `corebundle/core` contained only `.gitkeep`, and the pinned submodules were not initialized. The capped amd64 bundle was later built successfully from cached pinned inputs; details are in the bug-report/runtime section below.
- Historical at the initial verification stage: runtime integration covered VLESS only, and packaged behavior/browser workflows had not yet been tested. Later protocol and release-preparation results are recorded below. The live host listener on port 12301 was left untouched; do not run tests in its network namespace.
- A full-suite rerun once failed in `TestSshServerTCPPath` with directional counters `up=0, down=18`; that test passed alone and the subsequent complete suite passed. An earlier full-suite attempt lacked the namespace DNS fixture and failed `TestCustomGeoValidateURL`; local dnsmasq plus `GODEBUG=netdns=go` resolved the fixture issue. The stale unsupported-policy test was corrected to treat inbound expiry and traffic reset as supported, with behavioral coverage.
- Resolved in this stage: backend save/runtime validation now requires integer `version: 3` for every ShadowTLS inbound, including an empty `users` list; the graphical form selects version 3 and blocks other values. This prevents later membership projection from producing a managed v1/v2 inbound that sing-box cannot enforce.
- Current second-pass fixes: deleting an account from one Xray inbound or deleting its home inbound now preserves the panel-wide quota/IP rows while another membership (including sing-box) remains, and re-homes the traffic row. Final membership removal cleans the rows and account mirror. Mixed Xray/sing-box bulk batches are atomic and fail closed. Manual traffic edits reject negative counters; manual/bulk traffic changes and reseller quota write-back refresh affected sing-box users. Account-mirror queries inside write transactions use reset GORM sessions so earlier query clauses cannot leak.
- New memberships are preflighted before client settings or reseller reservations are written: add-client checks all posted emails as a set on each requested inbound; update-client checks only memberships newly requested, excluding the existing set and anchor inbound. The membership transaction rechecks admission. If a later projection fails, add/update best-effort syncs the anchor account, reconciles saved/requested inbounds, returns an explicit partial-failure response, and retains any charge for the persisted client/quota change. Batch add continues attempting the remaining accounts and reports each projection failure.
- Client rename failures are explicit partial failures too. A reseller ledger rename failure stops before account projection. If account-row rename fails after the ledger moved, projection stops, saved inbounds are reconciled, and the ledger key is best-effort restored; any restoration error is included in the response. Regression tests cover account duplication prevention, ledger failure, and ledger restoration. This closes the last open review question (rename errors only logged after the primary write), so no code-review blocker remains in these paths.
- Reseller bulk write-back now updates `accounts.total_gb`/`expiry_time` and `client_traffics.total`/`expiry_time` atomically, in addition to Xray client settings. Native sing-box `users` remain credentials-only; the account policy update plus post-commit refresh is authoritative. A sing-box-only regression verifies a later `ProjectAccount` cannot restore stale policy.
- Direct-settings review found no other generic sing-box policy writer: Xray config generation skips sing-box, account projection/rename are core-aware, host writes only touch host-rule metadata, and VPN/peer/relay migrations and writers are protocol-scoped.
- Regression coverage now includes add/update admission-before-write, multi-account IKEv2 PSK batch refusal, post-write partial failures with retained reseller charges, rename failures/ownership compensation, and sing-box-only reseller quota/expiry write-back. At that stage the full `go test ./...`, `go vet ./...`, `go build ./...`, local Linux compile-only checks and opt-in real VLESS runtime test passed on the isolated source copy. `git diff --check` passes locally with existing LF/CRLF warnings.
- Historical at that stage: ShadowTLS v3 authentication and core-level Shadowsocks detour passed, while ARM64 packaging and packaged/browser workflows had not yet been tested. The panel still runs one inbound per process, so it does not manage a multi-inbound chain. The admission preflight and primary write are not one transaction; a concurrent capacity change may still become a truthful post-write partial failure. Latest smoke results follow below.

### Bug-report fixes (2026-11-26, not deployed)

Triaged `C:\Users\mef\Desktop\Bug.md` against this checkout; only reproduced issues were changed.

- Fixed BUG-06: database import/restore now backfills accounts and restarts **both** managed cores. `ServerService.ImportDB` runs `MigrationAccounts` + WireGuard reconcile after `MigrateDB`, then `RestartImportedServices` (attempts Xray and sing-box independently, `errors.Join` on failure). `ImportForeignDB` and the import controller use the same path, including a both-core retry when import fails after the DB swap. A regression imports an old-format DB containing a raw sing-box user, then asserts the account row and a running listener.
- Fixed BUG-07: saving a base config that contains `"inbounds"` now fails with an explicit message, and the proposed base is validated against every enabled inbound before storing. Legacy stored base configs with `inbounds` are still ignored during rendering so an upgrade cannot drop a running listener. `checkConfigText` also creates the sing-box directory, fixing the fresh-install save failure.
- Fixed BUG-08: node add/update binds a separate `nodeForm` that accepts `token` (and `basePath`/`syncMode`); an empty token is a 400 (`ErrNodeTokenRequired`). `model.Node.Token` remains `json:"-"`, so the secret is never returned. Update now persists the name, rejects an empty address, and bare IPv6 addresses are bracketed in the URL.
- Fixed BUG-09: API-token creation trims/splits/dedupes scopes and rejects anything outside `node-sync`/`node-admin` (`ErrInvalidTokenScope`); the controller returns 400, and the token form now has form tags. `HasScope` is nil-safe.
- Fixed BUG-10: settings updates load the stored settings and merge the submitted JSON/form body, so partial updates keep omitted fields and no longer fail `WebPort` validation.
- BUG-03/04/05 were already addressed in this checkout (sing-box traffic job; `version` subcommand for `sing-box`; `RefreshInbound` after committed inbound writes) and were not re-changed. BUG-01/02 are not exercised by the Xray-defaults code path for raw sing-box settings; the stamped-core TUIC and AnyTLS client/server tests now pass real loopback HTTP transfers.
- The report's unnumbered “Other” code claims are already covered in this checkout: fresh base save has `TestSingboxAuditFreshBaseSaveAndNullRejection`; sing-box share links have regressions for requested-user selection, WebSocket/REALITY, optional Hysteria2 obfs and credential escaping; manual release dispatch checks out `refs/tags/${inputs.tag}`. These were inspected and not re-changed.
- Final isolated Linux verification: after synchronizing the current 641-line runtime test file (SHA-256 `0e6c03d372ec4385cc1f94b17232101ce4397c8d2b73cbe4d4ce73314382476c`), full `CGO_ENABLED=1 go test -count=1 -timeout=10m ./...`, `CGO_ENABLED=1 go vet ./...`, and `CGO_ENABLED=1 go build ./...` all passed. The full suite ran in a private network namespace with stamped sing-box 1.12.14, namespace-local DNS for `example.com`, `GODEBUG=netdns=go`, and `XRAY_LOCATION_ASSET` set to the lean geo directory.
- Opt-in runtime coverage passed against the stamped core: VLESS stats/quota, TUIC/AnyTLS, Hysteria2/Shadowsocks/VMess/Trojan, ShadowTLS v3 listener startup, and ShadowTLS v3 authentication through a test-only Shadowsocks detour with a wrong-password negative control. The temporary config adds a second inbound only in the test; panel-managed multi-inbound chaining remains unverified. Frontend `singbox.test.js`, Linux compile-only service check and `gofmt` passed locally; `git diff --check` reports only the existing HANDOFF LF/CRLF warning.
- The capped amd64 full build on `sweden` completed successfully: `build/out/VPN-AIO-amd64` is 271,554,248 bytes, SHA-256 `407f2fd5067d5b55a7853ef0af1cef16467968844428ef3fa4882f485d586467`. Build output confirmed sing-box 1.12.14 with `with_v2ray_api` (revision `f56d9ab94569d46a48bfc2bcd97eea566ad365c8`), telemt 3.4.23, lean geo files, Xray, OpenVPN, strongSwan, ocserv and the other amd64 VPN bundles. The build used `GEO_LEAN=1` and Docker caps of 1 CPU/1.5 GiB memory/2.8 GiB memory+swap.

  An earlier fresh suite had a single fixture failure in `TestWgcXrayConfig`: the lean bundle keeps geo files in `corebundle/core/`, while the test's default lookup was beside the Xray binary. Setting `XRAY_LOCATION_ASSET=/home/ubuntu/vpn-aio-managed-accounts-20261125/corebundle/core` corrected it; the latest full suite passed including the new ShadowTLS test.

- Historical, superseded by the 2026-11-27 continuation above: panel-managed ShadowTLS multi-inbound chaining was unavailable in the one-process-per-inbound design, although core authentication/detour behavior passed in a temporary combined config. ARM64 packaging and NC/OPN decisions remain open. No commit, push, release, production database or live-service change was made as part of the local remediation; earlier audit-host provisioning is recorded above. Port 12301 was not touched by tests.

- Core remediation and source/runtime verification are complete for tested paths; the later browser continuation resolved the previously open UI issue. Preserve the dirty, uncommitted tree; no commit, push, release or production change is authorized. ARM64 packaging requires a runner with the cross-compiler and QEMU/binfmt setup; broader device/distro coverage and NC/OPN decisions remain follow-up items. The live port 12301 listener remains untouched.

### Historical status checkpoint — 2026-11-26 (release-preparation smoke; superseded by the final continuation below)

- Continuation added speed/IP/stream enforcement for sing-box through the shared `speedlimits.json` sidecar consumed by a patched bundled sing-box via `XRAY_SPEEDLIMIT_FILE`. Physical-device counting (`UserLimitOverride > 0`) is rejected; a separate `StreamLimit` caps concurrent routed streams/UDP associations.
- Added `StreamLimit` to `model.Account`, projection, migration, account list, sidecar generation, UI, and i18n.
- Patched sing-box 1.12.14 tree enforces sidecar speed/IP/stream limits in the v2rayapi stats tracker; patch exported to `build/backend/singbox-limits.patch`; `build/backend/build.sh` applies it and verifies the `vpn-aio-limits` marker.
- Patched sing-box was rebuilt in Docker on `sweden` from tag `v1.12.14` + patch. Final artifact `/tmp/vpn-aio-managed-accounts-singbox-limits-20261126/sing-box` is static, reports version 1.12.14, and has SHA-256 `6ea33f44f4d1bec1c640538e637378032786be0b9282618f851779a405adfc35`.
- Focused Linux verification passed on the isolated copy: policy publication, physical-device rejection, unsupported-policy validation, and the complete runtime sidecar test; `go vet ./web/service` and `go build ./...` also passed.
- The first runtime attempt exposed a real integration defect: returning a closed connection after admission rejection still allowed route processing to reach the outbound. The final patch returns explicit rejected TCP/UDP wrappers with limit errors. The final `TestSingboxAuditBundledRuntimeEnforcesSidecarSpeedIPAndStreams` passed in a private namespace: rate limiting, second-source-IP rejection, concurrent-stream rejection, and stream-slot release were all verified.
- Full Linux `CGO_ENABLED=1 go test -count=1 -timeout=10m ./...`, `CGO_ENABLED=1 go vet ./...`, and `CGO_ENABLED=1 go build ./...` passed after the final continuation edits. Network tests used a private namespace with loopback enabled, namespace-local dnsmasq for `example.com`, `GODEBUG=netdns=go`, and the lean geo asset path.
- The isolated amd64 candidate was rebuilt after copying the exact patched sing-box binary into `backend/bin/amd64/sing-box`. `build/out/VPN-AIO-amd64` is 271,605,816 bytes with SHA-256 `06a71ab045b94b17f31c03e95bf3ac9e7c373c747e875c32ad07a5d4309b5aec`; the embedded `vpn-aio-limits` marker was confirmed. This is not a release artifact.
- The final sidecar runtime test was rerun using the exact copied `backend/bin/amd64/sing-box` path from the isolated candidate and passed.
- Local `singbox.test.js` and `softnav.test.js` passed; `git diff --check` passed with existing LF/CRLF warnings only.
- Disposable package/lifecycle smoke passed **30/30** checks against the exact amd64 candidate SHA-256 `06a71ab045b94b17f31c03e95bf3ac9e7c373c747e875c32ad07a5d4309b5aec` in an Ubuntu 24.04.5 container. It covered fresh authenticated startup/API/SQLite, embedded Xray, native-core and XDRIVE/FinalMask/transport config checks, uninstall cleanup, preservation of unowned fixtures, private-container firewall/route cleanup, and port release. The test network was disconnected before execution; no host mounts were used. This is container-userland coverage, not systemd boot or kernel qualification.
- `test_unit/install-sh-check.py` passed all **8** contract checks from a temporary LF-normalized copy of the Windows-staged CRLF scripts. Curl was stubbed; no installer network action occurred.
- Browser smoke against the same candidate passed Persian RTL login, Dashboard → Inbounds → Nodes → Inbounds navigation, and the Add Inbound modal with no console errors. A loopback-only VLESS sing-box inbound and its default user were created in the disposable container. The user appeared in the managed Clients page and its account edit modal opened.
- The UI issue recorded by this smoke was resolved in the final 2026-11-27 continuation: `StreamLimit` rendered for a selected sing-box membership, policy wording directed edits to Clients, and the Clients link no longer doubled the panel path.
- A 384×838 CSS-pixel iframe preview of the Persian RTL Clients page had no horizontal overflow. This was a viewport simulation, not a physical mobile device/emulation, and the account modal was not tested at that size.
- Cleanup removed only the named test container, its private Docker network, the temporary test inbound with the container, the SSH tunnel and tunnel logs. The four earlier review/audit containers remained running. Post-cleanup, the live port 12301 listener still belonged to PID 724485.
- No product code or production/live-database/service, commit, push, or release action. The only database changes were confined to the disposable test container, which was removed. Live listener on port 12301 untouched.
- ARM64 packaging remains blocked by missing cross-compiler/QEMU. No systemd boot, kernel/distro matrix, or real-device mobile test was performed.

- User asked whether sing-box now has no remaining problems. Answer: no blanket guarantee. The local, uncommitted candidate passed the recorded source and runtime tests for exercised paths, but the published/installed 6.1.0 binary was not changed by this remediation. Known limits include panel-managed ShadowTLS multi-inbound chaining; speed and IP limits are now enforced via the shared sidecar, while physical-device counting remains unsupported (rejected).
- Historical: user considered browser/package follow-up and asked if it was necessary. The initial recommendation was to defer it; the user later requested the scoped smoke, which is now recorded above. A broad distro matrix is needed only for a broad distro-support claim; ARM64 build only if ARM64 is a release target.
- Earlier read-only preflight on `sweden` confirmed Docker CLI 29.1.3, an active Docker service, and 8.8 GiB free disk; it predates the final rebuilt candidate and is superseded for lifecycle/browser smoke by the actual results above.
- No product-code or production/live-database/service change, release, commit, or push was made. The temporary database/container were discarded. Port 12301 remains untouched; preserve the dirty worktree and unrelated changes.
- Historical next step after the UI fix: preserve the dirty candidate and decide separately whether broader qualification is required. The 13-distro container userland matrix is now complete; mobile/real-device, systemd/kernel, and ARM64 qualification remain separate follow-ups. Do not deploy or release without separate approval.

### Final continuation — amd64 rebuild and browser verification (2026-11-27)

- The local sing-box form/test files were synchronized to `/home/ubuntu/vpn-aio-managed-accounts-20261125`; local `singbox.test.js` and `softnav.test.js` both passed. The remote source copy has no Node runtime, so those frontend tests were not run remotely.
- Remote `CGO_ENABLED=1 go test -count=1 ./web -run '^TestTranslationKeyParity$'` passed. `bash ./build.sh --skip-submodules --geo-lean` completed with Go 1.27.4.
- Final exact candidate: `/home/ubuntu/vpn-aio-managed-accounts-20261125/build/out/VPN-AIO-amd64`, 271,609,888 bytes, SHA-256 `a079aeba5b2db399814fe5512cc83be8c4ee5dd066f4022104c791aa69601401`; embedded `vpn-aio-limits` marker confirmed. This remains an isolated, uncommitted verification candidate, not a release artifact.
- The candidate was copied into disposable `vpn-aio-ui-smoke-20261127`. Browser verification confirmed the sing-box Clients anchor resolved to `/panel/clients`, created a loopback VLESS sing-box inbound on port 34411, rendered the managed account `StreamLimit` field, accepted and posted `2`, and then deleted the temporary inbound. Final API lists contained zero inbounds and zero clients.
- Cleanup removed only the disposable UI container/network, SSH tunnel, and browser tab. The four pre-existing review/audit containers remained running. Port 12301 remained owned by PID 724485 and was untouched.
- The final browser console retained two HTTP 500 font loads for the referenced Vazirmatn/Nunito files and an Ant Design notification `TypeError` after the successful account save. These did not prevent the tested workflow or cleanup, but this run is not a zero-console-error result; no fix was made for those separate observations.

### Continuation — broader container matrix launch (2026-11-27)

- The first 13-distro `test_unit/container-matrix.py` attempt used the exact candidate SHA-256 `a079aeba5b2db399814fe5512cc83be8c4ee5dd066f4022104c791aa69601401` but failed at every image-pull stage because the harness invoked Docker without the required socket privileges. The result directory was `/home/ubuntu/vpn-aio-managed-accounts-20261125/test_unit/results/containers-20261126-213448`; no test container was started or left behind.
- The privileged rerun exposed a stale harness expectation: `container-lifecycle.py` defaults to `3.1.0`, while the exact candidate reports `6.1.0`. `test_unit/container-matrix.py` was corrected to accept `--expected-version` and default to the checkout's `config/version`, then pass `VPN_AIO_EXPECTED_VERSION` into each container. The patched script was synchronized to `sweden`; local compile-only validation and `git diff --check` passed.
- A one-distro validation passed 30/30 on `ubuntu:24.04`. The complete corrected rerun passed **13/13 distros**, each with **30/30** lifecycle checks: Ubuntu 24/26, Debian 12/13, Fedora 43/44, AlmaLinux 9/10, Rocky 9/10, CentOS Stream 9/10, and Arch. Results are at `/home/ubuntu/vpn-aio-managed-accounts-20261125/test_unit/results/containers-20261126-214514`.
- The result recorded the exact candidate SHA-256 `a079aeba5b2db399814fe5512cc83be8c4ee5dd066f4022104c791aa69601401` and size 271,609,888 bytes. Matrix containers were removed after each distro; the four pre-existing review/audit containers remained. Port 12301 remained owned by PID 724485 and untouched.
- The installer contract passed all 8 checks from temporary LF-normalized copies on `sweden`. A direct Windows invocation failed before the checks because WSL reported no installed Linux distribution; no installer/source behavior was changed.

### Continuation — exact candidate live UI harness rerun (2026-11-27)

- The exact final candidate `build/out/VPN-AIO-amd64` (271,609,888 bytes, SHA-256 `a079aeba5b2db399814fe5512cc83be8c4ee5dd066f4022104c791aa69601401`) was run in a fresh disposable container and reached only through a private SSH tunnel.
- The first live harness attempt produced four false failures because `test_unit/live/uitest.js` selected the first `.ant-btn` in an account row. The current row places Account Info before the overflow menu; the helper now targets `.ant-dropdown-trigger`.
- The corrected harness run passed **60/60** checks covering rendering, account add/edit/delete, multi-inbound membership changes, bulk operations, credentials, exports, protocol identity, Xray-native WireGuard assignment/configs, and Inbounds-page client isolation.
- The corrected run recorded no console errors. Direct requests to the two referenced font files returned HTTP 200 with `font/woff2` content. The earlier browser-session font HTTP 500s and Ant Design notification TypeError were not reproduced; no product-code fix was made for those historical observations.
- Cleanup removed the disposable panel container, SSH tunnel and local headless browser. The four pre-existing review/audit containers remained. Port 12301 remained owned by PID 724485 and untouched.
- This validates the live harness path only. Physical mobile, external mobile VPN clients, systemd/kernel, ARM64 packaging and panel-managed ShadowTLS multi-inbound chaining remain outside this result.

## Historical status before the independent review

- **Released VPN-AIO 6.1.0 (2026-11-25):** first lean release — both release assets are built with `GEO_LEAN=1` (~118MB smaller than 6.0.0: ~417MB amd64 / ~411MB arm64 instead of 535MB/529MB). Also carries the CI changelog fixes (`0d41f08` drop duplicate Full Changelog, `56874be` fetch tag before changelog, `75c65bb` tag-fetch failure now fails the step).
- **Lean release builds (2026-11-25):** the release workflow sets `GEO_LEAN=1` for both architecture builds

- **Released VPN-AIO 6.0.0 (2026-11-25):** tag `v6.0.0` pushed to `robin808far/VPN-AIO`; `vpn-aio-release.yml` builds both amd64 and arm64 bundles and publishes the release as **VPN-AIO 6.0.0** with an auto-generated changelog body (features/fixed/CI from commit messages). 6.0.0 highlights: soft navigation (shell persists, only the content area reloads), sing-box inbound core, Reality target scan, RTL/Persian inbound-form polish, protocol list on login, cached CI bundles.
- **Lean release builds (2026-11-25):** the release workflow sets `GEO_LEAN=1` for both architecture builds — only the base geo pair (geoip.dat + geosite.dat, ~28MB) is embedded; the four Iran/Russia country files (~118MB) are no longer in the binary. The panel downloads a country file the first time a routing rule names it (`EnsureGeofilesAuto` in `web/service/geofile.go`, wired at `web/service/xray.go:808` and on settings save at `web/service/xray_setting.go:41`), and the Geofiles page fetches one by hand. Fresh installs and updates are unaffected; expect each release asset ~118MB smaller.
- **Soft navigation implemented and verified (2026-11-24/25):** `web/assets/js/softnav.js` intercepts panel-link clicks, fetches the destination, swaps only the body and re-runs the page's scripts; the side rail and top bar are frozen as pixel-identical fixed clones (rebuilt after the body swap in the same tick) plus a content-area loader, so the shell never flashes and only the middle reloads. Key pitfalls (do not regress): run inline scripts via indirect `eval` inside try/catch (`appendChild` SyntaxErrors fire async and silently abort the chain); `declVar` rewrites top-level const/let (indent ≤ 4) to `var`; ALL top-level shell consts must be `var` in the HTML sources (`page.html` RESELLER/PERMS/basePath, `aSidebar.html` SIDEBAR_COLLAPSED_KEY, `prompt_modal.html`, `text_modal.html`, `aPersianDatepicker.html`); page Vue apps must re-run on EVERY navigation; never skip "already-run" scripts by hash (shared byte-identical mixins like ClientActionsMixin would be lost).
- **sing-box inbound live e2e verified (2026-11-24):** the panel binary (`/tmp/vpn-ui`, job `panel-preview`, DB `/tmp/xui-run/VPN-AIO.db`) was rebuilt with the `GetXrayConfig` core-fix and exercised end-to-end:
  - A `vless` inbound with `core="singbox"` was created via `POST /panel/api/inbounds/add`. Key semantics: a singbox inbound's `settings` must be a **raw sing-box inbound object** (`{"type":"vless","listen":"127.0.0.1","listen_port":4431,"users":[{"uuid":…}]}`), not the Xray-style `clients/decryption` blob; Xray-style settings produce a config with empty `type` and sing-box refuses it.
  - The singbox core shows `not_installed` on a fresh host until `POST /panel/core/provision {"cores":["singbox"]}` completes (installs `/tmp/bin/sing-box`). After `POST /panel/core/restart/singbox`, the config renders to `/etc/vpn-ui-singbox/server-<id>/config.json` and sing-box runs, listening on the inbound port.
  - Live connection test: sing-box client (vless outbound → panel inbound 4431, mixed inbound on 11080) proxied an HTTP request to a local server successfully (`hello-test-body` returned through `socks5h://127.0.0.1:11080`). Test inbound deleted afterwards; panel left running on port 3000.
  - `go build` + `go vet` clean; `go test ./web/service/ ./xray/ ./web/ -count=1` all ok on 2026-11-24.
- **RTL/Persian inbound-form fixes (2026-11-24, uncommitted):** the running panel (`/tmp/vpn-ui`, job `panel-preview`, DB `/tmp/xui-run`, webPort 3000 in the settings table — the public preview link only exposes port 3000) was rebuilt with these changes, all verified in the browser at 1280px in fa-IR:
  - `web/assets/css/components.css` RTL block (bottom of file): modal form items get vertical label-above-input rows with spacing (fixes Persian labels glued to inputs), the modal close X moves to the left, `ant-btn + ant-btn` gets 8px separation (footer buttons and toolbar pills were touching), `.bo-rtl-reverse` flips the none/TLS/Reality radio pills into Persian reading order, and `.ant-modal-wrap` z-index 1000 keeps modals above the security-alert banner.
  - `web/html/form/tls_settings.html`: the security radio group carries `:class="{ 'bo-rtl-reverse': … }"` for fa/ar.
  - Cause note: an earlier RTL fix pass was invisible because the running binary predated it — **always rebuild+restart `/tmp/vpn-ui` after touching embedded CSS/HTML**.
  - Port 3000 was re-captured twice by the managed static preview server (`preview.py serve --root redesign/`); if the panel "disappears" again, kill that python3 process and restart the `panel-preview` job.
- Full `go test ./...` green (no FAIL) on 2026-11-24 after these edits; `go build` + `go vet` clean.
- **Version is now `4.0.0`** (`config/version`), carrying the new multi-panel Nodes feature (below). Released as https://github.com/robin808far/VPN-AIO/releases/tag/v4.0.0 (Latest). Releases now extend to v5.0.0 (run 45240381545, amd64+arm64+SHA256SUMS, 2026-11-23).
- **Version-pinned install (2026-11-23):** new `install.sh` at the repo root, 3x-ui style: `bash <(curl -Ls https://raw.githubusercontent.com/robin808far/VPN-AIO/main/install.sh) v3.1.0` (optional tag, `v` optional, validated; bare run = latest). It downloads `deploy.sh` from `main` — not from the pinned tag, because tags older than v3.1.0 ship a deploy.sh without `VPN_AIO_VERSION` support — fetches it to a mktemp file before the root check (works under `bash <(curl …)` where `$0` is `bash`), and re-execs it with sudo + `VPN_AIO_VERSION` when not root. All 7 READMEs now show this one-liner (with a versioned example) instead of the old `deploy.sh | sudo bash` pipe.
- **`media/overview.png` replaced (2026-11-23):** now the panel's front (login) page, captured from a live v4.0.0 build at 1395x900 via the built-in browser; pushed to GitHub.
- The GitHub recovery for `robin808far/VPN-AIO` is complete, including its three public releases.
- Happ 3.1.0 is committed/pushed and publicly released: https://github.com/robin808far/VPN-AIO/releases/tag/v3.1.0.

## Nodes (multi-panel) — implemented in 4.0.0

Master–worker like 3X-UI's Nodes tab: this panel (master) registers other VPN-AIO panels (nodes) and manages/probes them; the node side exposes a bearer-token API for the master.

- Data model (`database/model/node.go`): `ApiToken` (SHA-256 hashed bearer token, scopes `node-sync`/`node-admin`, plaintext shown once) and `Node` (name, scheme http/https, address, port, base path, token of the remote, sync mode `all|selected`, enabled, status/version/inbounds/lastSeen). Both auto-migrated in `database/db.go`.
- Node-side API (`web/controller/node.go`, under `<base_path>/nodeapi/*`, Bearer auth with scope check): `GET status` (version, Xray running, inbound/client/traffic counts), `GET inbounds`, `GET traffic`.
- Master-side API (`/panel/nodes/*`, session + super admin): list/add/update/del, `probe/:id`, `inbounds/:id` (remote inbounds), plus token management `tokens`/`tokens/del/:id`.
- Services (`web/service/node_service.go`, `apitoken_service.go`): probe updates status/version/lastSeen (unreachable → `down`), heartbeat over all enabled nodes; add/update probe immediately; empty token on update keeps the stored secret.
- Heartbeat job (`web/job/node_heartbeat_job.go`) scheduled `@every 30s` in `web/web.go`.
- Frontend: new `web/html/nodes.html` (node cards with status tag, probe/edit/delete, remote-inbound table, API-token modal with one-time plaintext alert), sidebar entry (super admin only) in `web/html/component/aSidebar.html`, `pages.nodes.*` i18n keys added to ALL translate.*.toml locales (enforced by `TestTranslationKeyParity`).
- Tests: `web/service/node_service_test.go` (token create/verify/revoke/scope, URL+normalize defaults, add-probes-unreachable → down). All pass.
- Not yet implemented (next steps): inbound/client management on remote nodes and traffic sync pull (map of `node-admin` scope), mTLS/pinned-TLS node security options, sub-node trees.

## Completed work

- Happ 3.1.0 is committed/pushed and publicly released as Latest: https://github.com/robin808far/VPN-AIO/releases/tag/v3.1.0.
- The working copy is on `main` and tracks `origin/main`; this final documentation-only checkpoint is committed/pushed after publication.
- Feature request: add native Happ subscription management and set VPN-AIO version to 3.1.0.

## Completed work

- Confirmed releases `v2.0.0`, `v2.1.0`, and `v3.0.0` already existed on GitHub; did not recreate them.
- Verified all three releases are public (not drafts or prereleases) and their release pages return HTTP 200.
- Compared release asset counts, sizes, and SHA-256 digests against the local recovery backup; all matched.
- Recovery initially confirmed `v3.0.0` as Latest; it remains available and has now been superseded by `v3.1.0`.
- Implemented the 3.1.0 Happ subscription settings/UI and client-specific response headers; release files are drafted locally and not published.

## Release links

- `v2.0.0` — 2 assets: https://github.com/robin808far/VPN-AIO/releases/tag/v2.0.0
- `v2.1.0` — 4 assets: https://github.com/robin808far/VPN-AIO/releases/tag/v2.1.0
- `v3.0.0` — 4 assets: https://github.com/robin808far/VPN-AIO/releases/tag/v3.0.0
- `v3.1.0` — 4 verified assets, Latest: https://github.com/robin808far/VPN-AIO/releases/tag/v3.1.0

## Checks and caveats

- Implementation and release documentation are committed/pushed; final handoff records completed publication (2026-11-22).
- Release visibility, release metadata, asset counts/sizes/digests, and Latest selection passed verification.
- No sensitive credentials or tokens are recorded here.

## Documentation layout review

- Reorganized 34 root-level project documents into `docs/architecture/`, `docs/guides/`, `docs/history/`, `docs/plans/`, `docs/reference/`, and `docs/releases/` (including validation records). No documentation was deleted.
- Added `docs/README.md` as an index. Kept the translated README files and `HANDOFF.md` in the root.
- Updated affected links in English/Persian READMEs, release notes, API reference, validation records, plan notes, and code comments.
- Verification: local Markdown-link check passed; `git diff --check` passed. No test suite run (changes are documentation/path references and comments only).
- Documentation reorganization and the initial `HANDOFF.md` were pushed to GitHub in `6f8ad6d2`; later Happ work remains local.
- The version file reads `3.1.0`; GitHub Latest is now `v3.1.0`. Older recovered releases remain available.

## Happ subscription integration review

- Compared VPN-AIO with the local 3x-ui reference (`5297fd3`, read-only) and Happ's official app-management, Provider ID, and routing documentation.
- VPN-AIO already has a Happ routing toggle/rules field and Happ deep links in the subscription page. Its `SUBController.ApplyCommonHeaders` currently sends routing headers without checking client User-Agent; the server is configured at startup.
- The reference's native Happ integration adds User-Agent detection/opt-in and application settings for subscription banners/expiry, provider ID/failover, tunnel mode/type, route exclusions, ping, auto-connect, per-app proxy, local proxy auth, and related controls. Reference UI groups these into Routing, Appearance, Network, and Failover; VPN-AIO should implement equivalent controls in its existing Vue settings UI rather than copying the reference React frontend.
- Happ's official docs: https://www.happ.su/main/dev-docs/app-management, https://www.happ.su/main/dev-docs/provider-id, https://www.happ.su/main/dev-docs/routing. Advanced app controls require Provider ID; delivery uses documented HTTP response headers and some settings can also be subscription-body comments.
- Implementation notes: preserve current routing-header behavior unless compatibility is explicitly tested; gate newly added Happ-specific headers behind opt-in and Happ User-Agent detection. Add values to `entity.AllSetting`, the settings default map, Vue settings model/form, and subscription response config. Existing key/value settings persistence suggests no schema migration, but add defaults for old installations. Subscription server config is initialized on startup; account for restart/apply UX.
- Added settings for Happ opt-in detection, routing presets, banner/expiry notices, Provider ID, replacement/fallback URLs, TUN, excluded routes/APNs, ping, auto-connect, per-app proxy, local proxy auth, hide-settings and no-limit mode.
- The subscription server emits Happ configuration headers only when auto-detection is enabled and the User-Agent identifies Happ. Existing Routing headers remain unchanged for other clients. Header values strip CR/LF; settings validate enums and text lengths.
- Settings use the existing key/value store and defaults; no database migration is needed. The subscription server reads settings at startup, so save and restart the panel for changes to take effect.
- Verification: `go test -count=1 ./web/entity` passed; `go test -count=1 sub/happ.go sub/happ_header_test.go` executed successfully on Windows. All six Node scripts in `test_unit/export_test/*.test.js` passed, including the actual settings-page preset method.
- Linux/amd64 test binaries for `./sub`, `./web`, and `./web/service` compiled with CGO disabled. This is compile-only verification, not execution or a production build with SQLite enabled.
- All HTML template directories parsed and the Subscription/Happ Go templates rendered successfully; all 13 TOML files parsed; 69 Happ template labels resolved in English/Persian; local Markdown links and `git diff --check` passed. Other languages use the existing English fallback for new Happ labels.
- Follow-up regressions reproduced and fixed: uppercase/whitespace enum values were forwarded unnormalized; inactive per-app lists were sent; routing presets did not synchronize the routing switch. Added URL and theme validation (absolute HTTP(S), no embedded credentials, theme JSON object/resetcolors).
- Added a database reopen/persistence test under `web/service/happ_settings_test.go`; it is compiled but not executed here. Added `docs/guides/HAPP.md` with activation/restart, platform, cached-setting, literal URL, Provider ID/privacy, and client-versus-server enforcement notes.
- Linux verification on the user-authorized SSH host `sweden`: all tests in `./sub`, `./web`, and `./web/service` passed with CGO/SQLite enabled and no test-name filters. Tests ran in private mount/network namespaces with loopback and a copied public-DNS fixture; Xray used the verified bundled geodata directory.
- The first Linux runs found intentionally deferred Happ translation keys and a test-only geodata path issue. Recorded the 64 exact Happ keys in the existing `knownMissing` translation baseline (English/Persian shipped; other languages use English fallback), then corrected the runner's `XRAY_LOCATION_ASSET`. Re-ran entire packages successfully.
- Candidate built on `sweden` in `/home/ubuntu/vpn-aio-happ-3.1.0-20261122` using Go 1.27.4, GCC 13.3, and `bash build.sh --quick --skip-bundle --no-color`. Cached Xray/geodata/native-daemon inputs were verified against the previous release's SHA-256 inventory. Windows shell line endings were normalized only in the staged source copy.
- Candidate `build/out/VPN-AIO-amd64`: 354791696 bytes; SHA-256 `26c0eeb1928828f5378fe90bcd074e7c074a127a69512ea56bfd2affd30d7213`. It is an uncommitted-source verification candidate, not a published release artifact.
- `test_unit/happ-subscription-check.py` passed 53 HTTP checks against the exact candidate in a network-disabled disposable Docker container: version, fresh opt-in default, authenticated setting save/reload, restart application, raw/JSON/Clash Happ headers, unchanged quota/payloads, suppression for other clients, rendered settings page, and opt-out after restart. This simulates Happ User-Agents, not an actual Happ application.
- Removed only the named test container `vpn-aio-happ-check-20261122` after saving its logs. Linux test/build/HTTP logs and the candidate remain under `/home/ubuntu/vpn-aio-happ-3.1.0-20261122/build/out/` on `sweden`.
- Live host panel/binary/database have not been replaced or upgraded.
- Real-device validation: user authorized adding a separate test subscription to the already-open Windows Happ 4.8.3 (640). The app imported `VPN-AIO 3.1.0 TEST`, displayed its 1 GiB quota, 2026-11-29 expiry, 24-hour update interval, and the panel-generated information banner. Updating the disposable fixture banner and clicking that subscription's Refresh displayed the new text in Happ.
- Scope: real app requests were logged with User-Agent `Happ/4.8.3/Windows/2611171045601`. A private test relay allowed only subscription metadata/banner headers and stripped routing, TUN, auto-connect, proxy-auth, Provider ID and all other global controls to preserve the user's app settings. Global overrides, connections, Android/iOS behavior and Provider-ID-dependent functionality were not exercised.
- Cleanup: removed only the device-test Docker container/network and stopped its dedicated SSH tunnel. Logs remain in `build/out/happ-device-check.log` and `happ-device-panel.log` on `sweden`; window captures remain in the approved local temp directory. The imported test profile remains in Happ for the user to inspect; its temporary URL is now offline and it is not a real VPN service.
- Feature commit `272ab016f8a30fe8b590ecf18560df6525275faf` and documentation commit `07d75f88f02f1e4005865c77a2ffd454c20ca209` have been pushed. Annotated tag `v3.1.0` points to the documentation commit; its diff from the build source contains only three Markdown files.

## Historical next step (v3.1.0 era; superseded by the v7.0.0 status above)

Release finalization is complete. Await the next user-requested change or separately authorized server upgrade. Do not upgrade the live `sweden` panel or alter global Happ options without approval. Real Windows Happ import, quota/expiry/banner display and refresh are verified; broader global/platform-specific controls remain untested. The retained test profile's temporary URL is offline. Update this file after each significant milestone.

## Release finalization

- User authorization: commit + push + public v3.1.0 release, without live-server deployment.
- Extended Ubuntu CI to run the Happ preset test and isolated HTTP check. Lifecycle validation receives the version from `config/version`; standalone default is now 3.1.0.
- Local entity/header tests and all six Node regression scripts passed again before commit.
- Feature commit: `272ab016f8a30fe8b590ecf18560df6525275faf`; GitHub Ubuntu CI passed: https://github.com/robin808far/VPN-AIO/actions/runs/45009369333.
- Clean-source build completed in `/home/ubuntu/vpn-aio-release-272ab016` on `sweden`; pinned submodules and cached embedded assets verified, complete Linux Go suite passed, and the full SQLite-enabled binary built.
- Final release asset: `VPN-AIO-amd64`, 354619744 bytes, SHA-256 `907a09d473a74c76e58488d9b9dd9de2524556bbb27ab48850974c2ef0b5736d`. This replaces the earlier uncommitted candidate for publication.
- Exact asset passed 53/53 isolated Happ HTTP checks and 30/30 disposable Ubuntu startup/native-protocol/uninstall lifecycle checks. All test containers were removed after saving logs.
- Browser login, Subscription/Happ navigation, and its enable switch worked on the exact asset's disposable panel. Desktop browser disconnected before completing the tab interactions. The UI container/network/tunnel were removed; the browser test tab may still point to the now-offline fixture.
- Four assets retrieved and SHA-256/size verified locally in `C:\Users\mef\AppData\Local\Temp\opencode\vpn-aio-release-3.1.0-272ab016`: binary, manifest, checksums, embedded-input inventory. No secrets included.
- Uploaded all four assets as a draft and compared every uploaded name, size, SHA-256 digest and state with the verified local files; all matched.
- Published `v3.1.0` as a non-draft, non-prerelease Latest release. Unauthenticated latest API and release page succeeded; all four download URLs returned data, and the binary download begins with the ELF signature.
- Final outcome: https://github.com/robin808far/VPN-AIO/releases/tag/v3.1.0. No live-server deployment or global Happ setting change was performed.

## Nodes (multi-panel) research — 2026-11-23

Request: add a 3x-ui-style "Nodes" tab to VPN-AIO so one panel can manage other VPN-AIO panels (inbounds, clients, traffic) over the API. This section records the research; nothing was implemented yet.

### How 3x-ui Nodes works (upstream, available since v3.0.2)

- Master–Worker star topology: the master panel keeps users/subscriptions/settings and commands worker panels through a node API (`/panel/api/nodes/*`); client online state and traffic stats are synced back periodically.
- A node is another 3x-ui panel registered on the master with: unique name, scheme (http/https), address, port, base path, Bearer API token minted on the node, TLS verify mode (`verify` default, `skip`, `pin` with SHA-256 fingerprint, or `mtls`), inbound sync mode (`all` or `selected` by tag), and an optional `outbound_tag` bridging traffic to the node through a named outbound.
- The master probes reachability (`ensureReachable`) on create/update before persisting a node, then heartbeats every few seconds, keeping `online`/`offline` status and publishing `node.up`/`node.down` events (consumed by the Telegram/Discord bots).
- Nodes are identified by a stable per-panel GUID across restarts; a node can itself manage others (shown as read-only transitive sub-nodes); deleting a node does not auto-migrate its inbounds.
- Master-side UI: node list with online status, CPU/RAM/uptime, Xray version, per-node traffic this month; add/edit/pause/probe/delete; per-node metric history; remote panel self-updater trigger; mTLS CA exchange (`nodes/mtls/ca` + trusted-CA setting on the node). mTLS-only nodes need a `node-admin` scoped token for remote panel updates.
- Upstream code map: `internal/web/controller/node.go`, `internal/web/service/node*.go` (contract, mtls, tree, reset queue), `internal/web/job/node_heartbeat_job.go`, `node_traffic_sync_job.go`, `internal/crypto/nodetoken`, `internal/database/model/node_client_ip.go` / `node_client_traffic.go` / `node_pending_reset.go`, plus a React `NodesPage` frontend and docs at `docs/content/docs/{en,fa}/operations/multi-node.mdx` and `.../reference/api/nodes.mdx`.

### What VPN-AIO needs before this can be built

- API tokens: VPN-AIO's panel API is session-cookie auth only (docs/reference/api-reference.md section 1); 3x-ui added Bearer API tokens (Settings → Security → API Token) in v3.3.0 and Nodes depends on them. This is the first prerequisite.
- Node-side node-API endpoints on every VPN-AIO instance (accept master commands), plus master-side registration/probe/heartbeat/sync jobs in `web/job/`, a nodes controller/service in `web/controller/` and `web/service/`, and a Nodes tab in the Vue UI (`web/html`, `web/assets`).
- Mapping to this fork: "inbound sync" must cover the 19 protocols and the accounts/membership layer, not only Xray inbounds; `xray_traffic_job.go` is the pattern for the traffic-sync job; native protocols (Libreswan/StrongSwan/pppd/SSTP backends) need a decision on how per-node management maps onto them.
- Recommended phases: (1) API tokens with scopes (`node-sync`, `node-admin`); (2) node-side API; (3) master-side Nodes tab (list/add/probe/heartbeat/status); (4) inbound/client management on remote nodes + traffic sync; (5) mTLS and sub-node tree (optional parity extras).

Sources: https://github.com/MHSanaei/3x-ui (tree + raw files, fetched 2026-11-23), https://www.zoio.net/2026/08/3x-ui-multi-node.html, https://library.tf/providers/batonogov/threexui/latest/docs/resources/node. Upstream reference commit locally: `5297fd3` (read-only) predates the Nodes feature; upstream `main` was used instead.

## 2026-11-27 release v6.5.0
- Picker fix 359ee7f4 pushed to main. Candidate 6bdbeb42 passed installer contract 8/8, live UI harness 60/60, disposable detour runtime check 18/18 (select/clear/reselect/delete-target/self-detour). config/version bumped to 6.5.0 and tagged v6.5.0; CI release workflow builds amd64+arm64. VM/systemd/kernel and physical mobile checks were not run. Live listener 12301 untouched.

- Historical checkpoint 15:05 +0330: release run 45991545057 and validation run 45991539428 were in_progress. Both later completed successfully; public Latest assets, hashes, versions and embedded patched cores are now verified in Current status above. No production deployment was made.
