"use strict";
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = path.resolve(__dirname, "../..");
const read = name => fs.readFileSync(path.join(root, name), "utf8");
const context = vm.createContext({
    console,
    window: {location: {hostname: "panel.example", protocol: "https:"}, crypto: require("node:crypto").webcrypto},
    document: {addEventListener() {}},
    Vue: function (options) { return options; },
    themeSwitcher: {}, persianDatepicker: {}, RESELLER: {},
    app: {defaultCert: "", defaultKey: "", sslCertificates: [], dbInbounds: []},
    basePath: "",
});
for (const name of ["util/index.js", "model/reality_targets.js", "model/inbound.js", "model/dbinbound.js"]) {
    vm.runInContext(read("web/assets/js/" + name), context, {filename: name});
}
const modalScript = read("web/html/modals/inbound_modal.html")
    .match(/<script>([\s\S]*?)<\/script>/i)[1]
    .replace(/\{\{[\s\S]*?\}\}/g, token => {
        const scannerLabel = token.match(/^\{\{\s*i18n\s+"(pages\.inbounds\.realityScanner\.[^"]+)"\s*\}\}$/);
        return scannerLabel ? scannerLabel[1] : "translated";
    });
vm.runInContext(modalScript, context, {filename: "inbound_modal.html"});

function realityInbound(serverNames = ["old.example"]) {
    return context.Inbound.fromJson({
        protocol: "vless",
        port: 443,
        settings: {clients: [], decryption: "none"},
        streamSettings: {
            network: "tcp", security: "reality",
            realitySettings: {target: "old.example:443", serverNames},
        },
    });
}

module.exports = {context, modal: context.inboundModalVueInstance, read, realityInbound};
