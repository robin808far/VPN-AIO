"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const assert = require("node:assert/strict");
const root = path.resolve(__dirname, "../..");
for (const model of ["inbound", "outbound"]) {
    const context = vm.createContext({
        console,
        window: {location: {hostname: "localhost"}, crypto: require("crypto").webcrypto},
        document: {addEventListener() {}},
    });
    const source = fs.readFileSync(path.join(root, "web/assets/js/util/index.js"), "utf8") + "\n" +
        fs.readFileSync(path.join(root, `web/assets/js/model/${model}.js`), "utf8");
    vm.runInContext(source + "\nglobalThis.Stream = StreamSettings;", context);
    const input = {network: "xdrive", xdriveSettings: {
        service: "s3", remoteFolder: "folder", secrets: ["access", "secret"],
        s3: {endpoint: "https://s3.example", bucket: "vpn", region: "eu", pathStyle: false},
        segmentBytes: 65536, pollIntervalMs: 10, xmux: {maxConnections: 1},
    }};
    const stream = context.Stream.fromJson(input);
    const quicInput = {
        congestion: 'bbr', bbrProfile: 'aggressive',
        initStreamReceiveWindow: 32768, maxStreamReceiveWindow: 65536,
        initConnectionReceiveWindow: 131072, maxConnectionReceiveWindow: 262144,
        maxIdleTimeout: 45, keepAlivePeriod: 10, maxIncomingStreams: 32,
        disablePathMTUDiscovery: true, disableChromeParrot: true,
        disableGSO: true, disableStatelessReset: true,
        brutalDisableLossCompensation: true,
    };
    const quicStream = context.Stream.fromJson({network: 'xhttp', finalmask: {quicParams: quicInput}});
    for (const [key, value] of Object.entries(quicInput)) {
        assert.equal(quicStream.toJson().finalmask.quicParams[key], value, `${model} lost QUIC ${key}`);
    }
    quicStream.finalmask.quicParams.disableGSO = false;
    assert.notEqual(quicStream.toJson().finalmask.quicParams.disableGSO, true);
    stream.xdrive.pollIntervalMs = 20;
    const expected = structuredClone(input.xdriveSettings);
    expected.pollIntervalMs = 20;
    assert.deepEqual(JSON.parse(JSON.stringify(stream.toJson().xdriveSettings)), expected);
    assert.equal(context.Stream.fromJson({network: "tcp"}).toJson().xdriveSettings, undefined);
    const fresh = context.Stream.fromJson({network: "xdrive"});
    assert.equal(fresh.xdrive.s3.pathStyle, true);
    fresh.xdrive.service = "s3";
    fresh.xdrive.s3.bucket = "new-bucket";
    assert.equal(fresh.toJson().xdriveSettings.s3.bucket, "new-bucket");

    // Fields the form does not edit still belong to the saved Xray object.
    // This pins forward-compatible TLS, certificate, socket and transport
    // settings alongside the structured values the controls do own.
    const transportInput = {
        network: 'xhttp', security: 'tls',
        futureStreamOption: {enabled: true},
        tlsSettings: {
            serverName: 'inbound.example.test', alpn: ['h2'],
            allowInsecure: true,
            curvePreferences: ['X25519'], masterKeyLog: '/tmp/tls.keys',
            useSystemCA: true,
            certificates: [{certificateFile: '/etc/test/fullchain.pem', keyFile: '/etc/test/key.pem', ocspStapling: 3600}],
            settings: {fingerprint: 'chrome', echConfigList: 'ECH-config', futureTlsSetting: 'keep'},
        },
        xhttpSettings: {path: '/x', mode: 'stream-one', futureXhttpOption: {value: 9}},
        sockopt: {
            mark: 7, tcpFastOpen: true, tcpCongestion: 'cubic',
            customSockopt: [{system: 'linux', network: 'tcp', level: 1, opt: 2, value: 1}],
            happyEyeballs: {prioritizeIpv6: true, tryDelayMs: 25},
        },
    };
    const transportModel = context.Stream.fromJson(transportInput);
    transportModel.tls[model === 'inbound' ? 'sni' : 'serverName'] = 'edited.example.test';
    const transportJson = JSON.parse(JSON.stringify(transportModel.toJson()));
    assert.equal(transportJson.futureStreamOption.enabled, true, `${model} lost an unmodeled stream option`);
    assert.equal(transportJson.tlsSettings.serverName, 'edited.example.test');
    assert.equal(transportJson.tlsSettings.allowInsecure, undefined, 'obsolete insecure TLS option was retained');
    assert.deepEqual(JSON.parse(JSON.stringify(transportJson.tlsSettings.curvePreferences)), ['X25519']);
    assert.equal(transportJson.tlsSettings.masterKeyLog, '/tmp/tls.keys');
    assert.equal(transportJson.tlsSettings.useSystemCA, true);
    assert.equal(transportJson.tlsSettings.certificates[0].ocspStapling, 3600);
    assert.equal(transportJson.tlsSettings.settings.futureTlsSetting, 'keep');
    assert.equal(transportJson.xhttpSettings.futureXhttpOption.value, 9);
    assert.deepEqual(JSON.parse(JSON.stringify(transportJson.sockopt.customSockopt)), transportInput.sockopt.customSockopt);
    assert.deepEqual(JSON.parse(JSON.stringify(transportJson.sockopt.happyEyeballs)), transportInput.sockopt.happyEyeballs);
    assert.equal(transportJson.sockopt[model === 'inbound' ? 'tcpcongestion' : 'tcpCongestion'], 'cubic');
    if (model === 'inbound') {
        const canonicalSocket = context.Stream.fromJson({network:'tcp',sockopt:{tcpCongestion:'reno',v6only:true}}).toJson().sockopt;
        assert.equal(canonicalSocket.tcpcongestion, 'reno');
        assert.equal(canonicalSocket.tcpCongestion, undefined);
        assert.equal(canonicalSocket.V6Only, true);
        assert.equal(canonicalSocket.v6only, undefined);
        for (const sessions of [
            {sessionPlacement: 'header', sessionKey: 'X-Session'},
            {sessionIDPlacement: 'header', sessionIDKey: 'X-Session'},
        ]) {
            const sessionStream = context.Stream.fromJson({network:'xhttp',xhttpSettings:sessions});
            assert.equal(sessionStream.xhttp.sessionPlacement, 'header');
            sessionStream.xhttp.sessionKey = 'X-Edited-Session';
            const saved = sessionStream.toJson().xhttpSettings;
            assert.equal(saved.sessionIDPlacement, 'header');
            assert.equal(saved.sessionIDKey, 'X-Edited-Session');
            assert.equal(saved.sessionPlacement, undefined);
            assert.equal(saved.sessionKey, undefined);
        }
    }
    const protoInput = JSON.parse('{"network":"xhttp","__proto__":{"polluted":true},"tlsSettings":{"__proto__":{"polluted":true}}}');
    const safeStream = context.Stream.fromJson(protoInput);
    assert.equal(safeStream.extra.polluted, undefined);
    assert.equal(safeStream.toJson().polluted, undefined);
    assert.equal(safeStream.tls.toJson().polluted, undefined);

    const realityInput = model === 'inbound'
        ? {network:'xhttp', security:'reality', realitySettings:{dest:'127.0.0.1:443', serverNames:['localhost'], privateKey:'test-key', shortIds:['aabbccdd'],maxTimeDiff:30000, masterKeyLog:'/tmp/reality.keys', limitFallbackUpload:{afterBytes:1024,bytesPerSec:20}, settings:{publicKey:'test-pub',fingerprint:'chrome',serverName:'localhost',futureRealitySetting:'keep'}}}
        : {network:'xhttp', security:'reality', realitySettings:{publicKey:'test-pub',fingerprint:'chrome',serverName:'localhost',shortId:'aabbccdd',spiderX:'/',mldsa65Verify:'verify-data',futureRealitySetting:'keep'}};
    const realityModel = context.Stream.fromJson(realityInput);
    const realityJson = JSON.parse(JSON.stringify(realityModel.toJson())).realitySettings;
    if (model === 'inbound') {
        assert.equal(realityJson.target, '127.0.0.1:443', 'inbound REALITY dest alias was lost');
        assert.equal(realityJson.masterKeyLog, '/tmp/reality.keys');
        assert.equal(realityJson.maxTimediff, 30000);
        assert.equal(realityJson.maxTimeDiff, undefined);
        assert.equal(realityJson.limitFallbackUpload.bytesPerSec, 20);
        assert.equal(realityJson.settings.futureRealitySetting, 'keep');
    } else {
        assert.equal(realityJson.futureRealitySetting, 'keep');
    }
    if (model === "inbound") {
        vm.runInContext("globalThis.Awg = Inbound.AwgSettings;", context);
        const awg = context.Awg.fromJson({s3: 12, s4: 24, randomTrailers:true, headerProtectionKey:'abc', clients: []});
        assert.equal(awg.toJson().s3, 12);
        assert.equal(awg.toJson().s4, 24);
        awg.awg31.randomTrailers=true; awg.awg31.headerProtectionKey='abc';
        assert.equal(awg.toJson().awg31.randomTrailers, true);
        assert.equal(awg.toJson().awg31.headerProtectionKey, 'abc');
        vm.runInContext("globalThis.Masque = Inbound.MasqueSettings;", context);
        const masque = context.Masque.fromJson({address:['198.18.70.1/24'], mtu:1280, clients:[{email:'alice',password:'secret',enable:true}]});
        assert.deepEqual(JSON.parse(JSON.stringify(masque.toJson().address)), ['198.18.70.1/24']);
        assert.equal(masque.toJson().clients[0].password, 'secret');
        const newMasque = new context.Masque('masque');
        assert.deepEqual(JSON.parse(JSON.stringify(newMasque.toJson().address)), ['10.14.0.1/24', 'fd14::1/64']);
        vm.runInContext('globalThis.MasqueInbound = Inbound;', context);
        const inbound = context.MasqueInbound.fromJson({protocol:'masque', settings:{address:['10.14.0.1/24'],clients:[]}, streamSettings:{network:'masque',security:'tls',masqueSettings:{path:'/connect'},tlsSettings:{alpn:['h2']}}});
        const restored = JSON.parse(JSON.stringify(inbound.toJson()));
        assert.equal(restored.streamSettings.network, 'masque');
        assert.equal(restored.streamSettings.masqueSettings.path, '/connect');
        assert.deepEqual(restored.streamSettings.tlsSettings.alpn, ['h2']);
        const maskInbound = context.MasqueInbound.fromJson({protocol:'hysteria',settings:{clients:[]},streamSettings:{network:'hysteria',security:'tls',hysteriaSettings:{version:2},tlsSettings:{alpn:['h3']},finalmask:{tcp:[{type:'fragment',settings:{length:'100-200',delay:'5-10'}},{type:'header-custom',settings:{clients:[],servers:[],errors:[[{type:'str',packet:'fallback'}]]}}],udp:[{type:'mkcp-aes128gcm',settings:{password:'legacy-key'}},{type:'xdns',settings:{domains:['example.test:a'],resolvers:['example.test:a+udp://1.1.1.1:53']}}]}}});
        const maskJson = JSON.parse(JSON.stringify(maskInbound.toJson().streamSettings.finalmask));
        assert.deepEqual(maskJson.tcp[0].settings.lengths, ['100-200']);
        assert.deepEqual(maskJson.tcp[0].settings.delays, ['5-10']);
        assert.equal(maskJson.tcp[1].settings.errors[0][0].packet, 'fallback');
        assert.equal(maskJson.udp[0].type, 'mkcp-legacy');
        assert.equal(maskJson.udp[0].settings.value, 'legacy-key');
        assert.deepEqual(maskJson.udp[1].settings.domains[0].types, [1]);
        assert.deepEqual(maskJson.udp[1].settings.resolvers[0].addrs, ['udp://1.1.1.1:53']);
        const custom = context.MasqueInbound.fromJson({protocol:'vmess',settings:{clients:[]},streamSettings:{network:'tcp',finalmask:{tcp:[{type:'header-custom',settings:{clients:[[{capture:'head',type:'str',packet:'GET '}]],servers:[],errors:[]}}]}}});
        const item = custom.stream.finalmask.tcp[0].settings.clients[0][0];
        item.kind='transform';
        item.transformText=JSON.stringify({op:'concat',args:[{type:'str',bytes:'OK '},{reuse:'head'}]});
        const customJson = JSON.parse(JSON.stringify(custom.toJson().streamSettings.finalmask.tcp[0].settings.clients[0][0]));
        assert.deepEqual(customJson.transform, {op:'concat',args:[{type:'str',bytes:'OK '},{reuse:'head'}]});
        assert.equal(customJson.transformText, undefined);
        vm.runInContext('globalThis.In = Inbound;', context);
        const sessionShare = context.In.collectXhttpShareFields(context.Stream.fromJson({
            network:'xhttp',xhttpSettings:{sessionPlacement:'query',sessionKey:'sid'},
        }).xhttp);
        assert.equal(sessionShare.sessionIDPlacement, 'query');
        assert.equal(sessionShare.sessionIDKey, 'sid');
        assert.equal(sessionShare.sessionPlacement, undefined);
        const sniffInput = {protocol:'vless', port:443, settings:{clients:[],decryption:'none'}, streamSettings:{network:'xhttp',security:'tls'}, sniffing:{enabled:true,destOverride:['tls'],futureSniffOption:'keep'}};
        const sniffJson = JSON.parse(JSON.stringify(context.In.fromJson(sniffInput).toJson()));
        assert.equal(sniffJson.sniffing.futureSniffOption, 'keep');
        assert.deepEqual(JSON.parse(JSON.stringify(sniffJson.sniffing.destOverride)), ['tls']);
    }
    if (model === "outbound") {
        vm.runInContext("globalThis.Out = Outbound; globalThis.P = Protocols;", context);
        const out = new context.Out();
        out.protocol = context.P.Masque;
        out.settings.address = 'proxy.example';
        out.stream.masque.user = 'alice';
        out.stream.masque.pass = 'test-password';
        const serialized = JSON.parse(JSON.stringify(out.toJson()));
        assert.equal(serialized.streamSettings.network, 'masque');
        assert.equal(serialized.streamSettings.security, 'tls');
        assert.equal(serialized.streamSettings.masqueSettings.user, 'alice');
        assert.equal(serialized.settings.address, 'proxy.example');
        const restored = context.Out.fromJson(serialized);
        assert.equal(restored.stream.masque.pass, 'test-password');
        assert.equal(restored.canEnableTls(), true);
        assert.equal(restored.hasAddressPort(), true);
        const warp = context.Out.fromJson(serialized);
        warp.stream.masque.user = 'must-not-be-sent';
        warp.stream.masque.pass = 'must-not-be-sent';
        warp.stream.setMasqueWarp(true);
        warp.stream.masque.warp.privateKey = 'warp-private';
        const warpJson = JSON.parse(JSON.stringify(warp.toJson()));
        assert.equal(warpJson.streamSettings.masqueSettings.user, undefined);
        assert.equal(warpJson.streamSettings.masqueSettings.pass, undefined);
        assert.equal(warpJson.streamSettings.masqueSettings.warp.privateKey, 'warp-private');
        assert.equal(warpJson.mux, undefined, 'generic Xray Mux must not wrap MASQUE');
        const warpRestored = context.Out.fromJson(warpJson);
        assert.equal(warpRestored.stream.masque.warp.privateKey, 'warp-private');
        assert.equal(warpRestored.stream.masque.user, '');
        const custom = context.Stream.fromJson({network:'tcp',finalmask:{tcp:[{type:'header-custom',settings:{clients:[[{capture:'head',type:'str',packet:'GET '}]],servers:[],errors:[]}}]}});
        const item = custom.finalmask.tcp[0].settings.clients[0][0];
        item.kind='transform';
        item.transformText=JSON.stringify({op:'concat',args:[{type:'str',bytes:'OK '},{reuse:'head'}]});
        const customJson = JSON.parse(JSON.stringify(custom.toJson().finalmask.tcp[0].settings.clients[0][0]));
        assert.deepEqual(customJson.transform, {op:'concat',args:[{type:'str',bytes:'OK '},{reuse:'head'}]});
        assert.equal(customJson.transformText, undefined);
        const badLegacyMux = {...serialized, mux: {enabled:true, concurrency:8}};
        assert.equal(context.Out.fromJson(badLegacyMux).toJson().mux, undefined);
        const masks = context.Stream.fromJson({network:'hysteria',finalmask:{tcp:[{type:'xmc',settings:{hostname:'mc.example',profiles:[{username:'Alex',uuid:'069a79f4-44e9-4726-a5be-fca90e38aaf5',texturesValue:'v',texturesSignature:'s'}],password:'secret'}},{type:'header-custom',settings:{clients:[],servers:[],errors:[[{type:'str',packet:'fallback'}]]}}],udp:[{type:'mkcp-original'},{type:'realm',settings:{url:'realm://token@host:443/id',stunServers:['stun.example:3478']}},{type:'udphop',settings:{mode:'intervalRemote',interval:'5-10',remoteIPs:['192.0.2.1'],remotePorts:'20000-30000'}}]}});
        const maskJson = JSON.parse(JSON.stringify(masks.toJson().finalmask));
        assert.equal(maskJson.tcp[0].settings.profiles[0].texturesSignature, 's');
        assert.equal(maskJson.tcp[1].settings.errors[0][0].packet, 'fallback');
        assert.equal(maskJson.udp[0].type, 'mkcp-legacy');
        assert.equal(maskJson.udp[1].settings.portMapping, undefined);
        assert.equal(maskJson.udp[2].settings.remotePorts, '20000-30000');
        const scripted = context.Stream.fromJson({network:'hysteria',finalmask:{udp:[{type:'noise',settings:{script:'return "noise"',noise:[{rand:'1-3',type:'array',packet:[1]}]}}]}});
        assert.equal(JSON.parse(JSON.stringify(scripted.toJson().finalmask.udp[0].settings)).noise, undefined);
    }
    console.log(`PASS ${model}: XDRIVE settings survive edits without losing S3/XMUX`);
}

async function checkCorePage() {
    // Parse the entire page script before stubbing Vue: a syntax error anywhere,
    // even in an unopened editor, prevents the page from mounting at all.
    const html = fs.readFileSync(path.join(root, "web/html/core.html"), "utf8");
    const scripts = [...html.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/gi)]
        .map((match) => match[1]).filter((source) => source.trim());
    assert.ok(scripts.length, "Core Settings must contain its page script");
    for (const source of scripts) new vm.Script(source, {filename: "core.html"});
    const requests = [];
    const timers = [];
    const cleared = [];
    const context = vm.createContext({
        Vue: function (options) { return options; },
        MediaQueryMixin: {}, themeSwitcher: {},
        RandomUtil: {randomSeq: (length) => "x".repeat(length)},
        HttpUtil: {async get(url) {
            requests.push(url);
            return {success: true, obj: {cores: [{name: "singbox", detail: ""}], provisioned: false}};
        }},
        setInterval(callback, delay) { timers.push({callback, delay}); return 1; },
        clearInterval(id) { cleared.push(id); },
        clearTimeout() {},
    });
    for (const source of scripts) vm.runInContext(source, context);
    const options = context.app;
    assert.ok(options && options.mounted, "Core Settings must register its Vue app");
    const page = Object.assign({}, options.data);
    for (const [name, method] of Object.entries(options.methods)) page[name] = method.bind(page);
    const pending = [];
    for (const name of ["loadStatus", "loadCatalog"]) {
        page[name] = (...args) => {
            const result = options.methods[name].apply(page, args);
            pending.push(result);
            return result;
        };
    }
    options.mounted.call(page);
    assert.equal(page.spinning, true);
    await Promise.all(pending);
    assert.deepEqual(requests, ["/panel/core/status", "/panel/core/catalog"]);
    assert.equal(page.loaded, true);
    assert.equal(page.spinning, false);
    assert.equal(page.cores[0].name, "singbox");
    assert.equal(page.catalog[0].name, "singbox");
    assert.equal(timers.length, 1);
    assert.equal(timers[0].delay, 5000);
    options.beforeDestroy.call(page);
    assert.deepEqual(cleared, [1]);

    const existing = {type: "openvpn-server", tag: "existing"};
    page.baseCfgText = JSON.stringify({endpoints: [existing]});
    page.$nextTick = () => {};
    page.addOpenvpnServerEndpoint();
    const endpoints = JSON.parse(page.baseCfgText).endpoints;
    assert.deepEqual(endpoints[0], existing);
    assert.equal(endpoints.length, 2);
    assert.equal(endpoints[1].tag, "openvpn-server-2");
    assert.equal(endpoints[1].users[0].username, "user1");
    assert.equal(endpoints[1].users[0].password.length, 16);
    assert.equal(page.baseCfgTab, "json");
    console.log("PASS Core Settings: page parses, loads status/catalog and opens the OpenVPN template");
}

checkCorePage().catch((error) => {
    console.error(error);
    process.exitCode = 1;
});
