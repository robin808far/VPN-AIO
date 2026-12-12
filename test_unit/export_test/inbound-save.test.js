"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const {test} = require("node:test");

const root = path.resolve(__dirname, "../..");
const read = name => fs.readFileSync(path.join(root, name), "utf8");
const page = read("web/html/inbounds.html");
const modal = read("web/html/modals/inbound_modal.html");
const context = vm.createContext({
    console, FormData, URLSearchParams,
    window: {location: {hostname: "panel.example", protocol: "https:"}, crypto: require("node:crypto").webcrypto},
    document: {addEventListener() {}},
    Vue: function (options) { return options; },
    MediaQueryMixin: {}, ClientActionsMixin: {}, themeSwitcher: {}, persianDatepicker: {},
    RESELLER: {}, localStorage: {getItem() { return null; }},
    Utils: {debounce(fn) { return fn; }}, inModal: {},
});
for (const name of ["util/index.js", "model/reality_targets.js", "model/inbound.js", "model/dbinbound.js"]) {
    vm.runInContext(read("web/assets/js/" + name), context, {filename: name});
}
for (const match of page.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/gi)) {
    const script = match[1]
        .replace(/\{\{\s*if \.legacyInboundForm\s*\}\}true\{\{\s*else\s*\}\}false\{\{\s*end\s*\}\}/g, "false")
        .replace(/\{\{[\s\S]*?\}\}/g, "translated");
    if (script.trim()) vm.runInContext(script, context, {filename: "inbounds.html"});
}
// The page script imports the modal template in production. Its Vue constructor
// is stubbed here so we can exercise the shared FormData construction directly.
for (const match of modal.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/gi)) {
    const script = match[1].replace(/\{\{[\s\S]*?\}\}/g, "translated");
    if (script.trim()) vm.runInContext(script, context, {filename: "inbound_modal.html"});
}
const pageMethods = context.app.methods;

function fixture(nodeId = null) {
    const row = new context.DBInbound({
        id: 17, nodeId, port: 443, protocol: "vless", enable: false,
        settings: JSON.stringify({clients: [], decryption: "none"}),
        streamSettings: JSON.stringify({network: "tcp", security: "none"}), sniffing: "{}",
        total: 1024, trafficMultiplier: 3, speedLimitDown: 128, ipLimit: 2,
    });
    const requests = [];
    const app = Object.assign({}, pageMethods, {
        dbInbounds: [row],
        async submit(url, data) { requests.push({url, data}); },
        $message: {error(message) { throw new Error(message); }},
    });
    context.app = app;
    return {row, app, requests};
}

test("Edit/Save omits a local null nodeId instead of posting the string null", async () => {
    const {row, app, requests} = fixture();
    await app.updateInbound(row.toInbound(), row);
    assert.equal(requests.length, 1);
    const {url, data} = requests[0];
    assert.equal(url, "/panel/api/inbounds/update/17");
    assert.ok(data instanceof FormData);
    assert.equal(data.has("nodeId"), false, 'local nodeId must not become "null"');
    assert.equal(data.get("trafficMultiplier"), "3");
    assert.equal(data.get("total"), "1024");
    assert.equal(data.get("enable"), "false");
    assert.equal(data.get("listen"), "");
    assert.equal(JSON.parse(data.get("settings")).decryption, "none");
});

test("Edit/Save preserves a remote node ID and explicit zero/false/empty values", async () => {
    const {row, app, requests} = fixture(9);
    Object.assign(row, {total: 0, speedLimitDown: 0, ipLimit: 0, remark: ""});
    await app.updateInbound(row.toInbound(), row);
    const data = requests[0].data;
    assert.equal(data.get("nodeId"), "9");
    for (const key of ["total", "speedLimitDown", "ipLimit"]) assert.equal(data.get(key), "0");
    assert.equal(data.get("enable"), "false");
    assert.equal(data.get("remark"), "");
});

test("unset numeric controls stay omitted on Edit/Save and enable toggle", async () => {
    const {row, app, requests} = fixture();
    Object.assign(row, {trafficMultiplier: null, speedLimitDown: null, speedLimitUp: undefined});
    await app.updateInbound(row.toInbound(), row);
    app.switchEnable(row.id, false);
    assert.equal(requests.length, 2);
    for (const {data} of requests) {
        for (const key of ["trafficMultiplier", "speedLimitDown", "speedLimitUp"]) {
            assert.equal(data.has(key), false, `${key} must retain the stored value when unset`);
        }
        assert.equal(data.get("enable"), "false");
    }
});

test("modal's pre-export save omits unset nullable numeric fields", async () => {
    const {row, app, requests} = fixture();
    Object.assign(row, {total: null, trafficMultiplier: null, speedLimitDown: null, ipLimit: null});
    const inbound = row.toInbound();
    inbound.id = row.id;
    context.inModal.inbound = inbound;
    context.inModal.dbInbound = row;
    context.inModal.loading = () => {};
    context.app.getDBInbounds = () => {};
    context.basePath = "";
    context.window.open = () => {};

    const originalPost = context.HttpUtil.post;
    context.HttpUtil.post = async (url, data) => {
        requests.push({url, data});
        return {success: true};
    };
    try {
        await context.inboundModalVueInstance.methods.downloadOvpn.call(
            context.inboundModalVueInstance, "tcp",
        );
    } finally {
        context.HttpUtil.post = originalPost;
    }

    assert.equal(requests.length, 1);
    assert.equal(requests[0].url, "/panel/api/inbounds/update/17");
    for (const key of ["total", "trafficMultiplier", "speedLimitDown", "ipLimit"]) {
        assert.equal(requests[0].data.has(key), false, `${key} must remain omitted when unset`);
    }
    assert.equal(requests[0].data.get("enable"), "false");
});

test("Add keeps the selected Node and invalid ports never submit", async () => {
    const {row, app, requests} = fixture(9);
    await app.addInbound(row.toInbound(), row);
    assert.equal(requests[0].data.nodeId, 9);
    const inbound = row.toInbound();
    inbound.port = null;
    await assert.rejects(() => app.updateInbound(inbound, row), /Invalid port/);
    assert.equal(requests.length, 1);
});
