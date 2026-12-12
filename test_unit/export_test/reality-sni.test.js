"use strict";
const assert = require("node:assert/strict");
const {test} = require("node:test");
const vm = require("node:vm");
const {context, modal, read, realityInbound} = require("./reality-test-helpers");
const modalLoading = context.inModal.loading;
const realHttp = context.HttpUtil;
const scannerLabel = key => "pages.inbounds.realityScanner." + key;

function bindRealityComputed(state) {
    Object.defineProperty(state, "realityServerNames", {
        get() { return modal.computed.realityServerNames.get.call(state); },
        set(names) { modal.computed.realityServerNames.set.call(state, names); },
    });
    return state;
}

test("REALITY SNI tags round-trip, follow scan results, and send selected SNI to the probe", async () => {
    assert.match(read("web/html/form/reality_settings.html"), /mode=["']tags["']/);
    assert.match(read("web/html/form/reality_settings.html"), /token-separators="\[',']"/);

    const inbound = realityInbound(["old.example"]);
    context.inModal.inbound = inbound;
    const names = modal.computed.realityServerNames.get.call({inbound});
    assert.deepEqual(JSON.parse(JSON.stringify(names)), ["old.example"]);

    const state = bindRealityComputed({inbound});
    modal.computed.realityServerNames.set.call(state, ["one.example", "two.example", "one.example"]);
    assert.equal(inbound.stream.reality.serverNames, "one.example,two.example");
    assert.deepEqual(
        JSON.parse(JSON.stringify(inbound.stream.toJson().realitySettings.serverNames)),
        ["one.example", "two.example"],
    );

    modal.computed.realityServerNames.set.call(state, [" ", ""]);
    assert.equal(inbound.stream.reality.serverNames, "");
    assert.deepEqual(
        JSON.parse(JSON.stringify(inbound.stream.toJson().realitySettings.serverNames)),
        [],
        "empty SNI selection must serialize as an empty list",
    );

    modal.methods.useRealityFinderRow.call(state, {
        target: "new.example:443",
        sni: "new.example",
        serverNames: [" new.example ", "cdn.example", "new.example"],
    });
    assert.equal(inbound.stream.reality.target, "new.example:443");
    assert.equal(inbound.stream.reality.serverNames, "new.example,cdn.example");

    modal.methods.useRealityFinderRow.call(state, {target: "ip.example:443", serverNames: []});
    assert.equal(inbound.stream.reality.target, "ip.example:443");
    assert.equal(inbound.stream.reality.serverNames, "", "a target without SANs must not retain stale SNI");

    const choicesState = {
        realityServerNames: ["current.example"],
        realityScanResult: {serverNames: ["current.example", "scan.example"]},
        realityFinderRows: [{sni: "target.example", serverNames: ["target.example", "alt.example"]}],
    };
    assert.deepEqual(JSON.parse(JSON.stringify(modal.computed.realitySniChoices.call(choicesState))), [
        "current.example", "scan.example", "target.example", "alt.example",
    ]);

    const calls = [];
    context.HttpUtil = {
        async get(path, params) {
            calls.push({path, params});
            return {success: true, obj: {feasible: true, sni: "first.example", serverNames: ["first.example"]}};
        },
    };
    context.inModal.loading = modalLoading;
    context.inModal.visible = true;
    const scanInbound = realityInbound(["first.example", "second.example"]);
    const scanState = bindRealityComputed({
        inbound: scanInbound,
        realityScanResult: null,
        $message: {warn(message) { throw new Error(message); }},
    });
    context.inModal.inbound = scanInbound;
    await modal.methods.scanRealityTarget.call(scanState);

    assert.equal(calls.length, 1);
    assert.equal(calls[0].path, "/panel/api/server/scanRealityTarget");
    assert.equal(calls[0].params.target, "old.example:443");
    assert.equal(calls[0].params.sni, "first.example");
    assert.equal(scanState.realityScanResult.sni, "first.example");
    assert.equal(scanInbound.stream.reality.serverNames, "first.example,second.example");
});

test("Finder puts the successfully tested SNI first and preserves every certificate alternative", () => {
    const inbound = realityInbound(["stale.example"]);
    context.inModal.inbound = inbound;
    const state = bindRealityComputed({inbound, realityFinderOpen: true});
    const row = {
        target: "93.184.215.14:443", feasible: true,
        sni: " tested.example ", sniTested: true,
        sniCandidates: ["first.example", "tested.example", "new.example"],
        serverNames: ["first.example", "other.example", "tested.example"],
    };

    modal.methods.useRealityFinderRow.call(state, row);

    assert.equal(inbound.stream.reality.target, row.target);
    assert.equal(inbound.stream.reality.serverNames,
        "tested.example,first.example,new.example,other.example",
        "a certificate SAN must not displace the SNI that actually succeeded");
    assert.equal(state.realityScanResult, row);
    assert.equal(state.realityFinderOpen, false);
    assert.deepEqual(JSON.parse(JSON.stringify(inbound.stream.toJson().realitySettings.serverNames)),
        ["tested.example", "first.example", "new.example", "other.example"]);
});

test("scan results and Finder render tested SNI only for a strict successful evidence flag", () => {
    const testedColumn = modal.data.realityFinderColumns.find(column => column.dataIndex === "sni");
    assert.ok(testedColumn, "Finder needs a separate Tested SNI column");
    assert.equal(testedColumn.title, scannerLabel("testedSni"));
    const cases = [
        {flag: true, sni: " tested.example ", expected: "tested.example"},
        {flag: false, sni: "candidate.example", expected: scannerLabel("notTested")},
        {flag: undefined, sni: "legacy.example", expected: scannerLabel("notTested")},
        {flag: "true", sni: "candidate.example", expected: scannerLabel("notTested")},
        {flag: 1, sni: "candidate.example", expected: scannerLabel("notTested")},
        {flag: true, sni: "  ", expected: scannerLabel("notTested")},
        {flag: false, sni: "failed.example", error: "TLS handshake failed", expected: scannerLabel("notTested")},
        {flag: true, sni: "failed.example", error: "TLS handshake failed", expected: scannerLabel("notTested")},
    ];
    for (const {flag, sni, error, expected} of cases) {
        const row = {sni, sniTested: flag, error, feasible: !error};
        assert.equal(testedColumn.customRender(sni, row), expected);
        assert.equal(modal.computed.realityScanTestedSni.call({realityScanResult: row}), expected);
    }
    assert.equal(modal.computed.realityScanTestedSni.call({realityScanResult: null}), scannerLabel("notTested"));
});

test("certificate alternatives are explicitly untested and do not inherit tested evidence", () => {
    const candidateColumn = modal.data.realityFinderColumns.find(column => column.dataIndex === "sniCandidates");
    assert.ok(candidateColumn, "certificate candidates need their own column");
    assert.equal(candidateColumn.title, scannerLabel("candidateSni"));
    const row = {
        feasible: true, sni: "tested.example", sniTested: true,
        sniCandidates: ["tested.example", " next.example ", "next.example"],
        serverNames: ["last.example", "TESTED.example"],
    };
    const original = JSON.stringify(row);
    assert.equal(candidateColumn.customRender(row.sniCandidates, row), "next.example, last.example");
    assert.equal(modal.computed.realityScanSniCandidates.call({realityScanResult: row}),
        "next.example, last.example");
    assert.equal(JSON.stringify(row), original, "display formatting must not mutate probe evidence");

    const failed = {feasible: false, sni: "failed.example", sniTested: false,
        sniCandidates: ["failed.example", "alt.example"], error: "TLS handshake failed"};
    assert.equal(candidateColumn.customRender(failed.sniCandidates, failed), "failed.example, alt.example");
    assert.equal(modal.computed.realityScanTestedSni.call({realityScanResult: failed}), scannerLabel("notTested"));
    assert.equal(modal.computed.realityScanTitleText.call({realityScanResult: failed}), scannerLabel("capabilityFailed"));
    assert.equal(modal.computed.realityScanTitleText.call({realityScanResult: row}), scannerLabel("capabilityChecked"));
});

test("legacy and no-SNI Finder rows remain usable without promoting certificate candidates", () => {
    const inbound = realityInbound(["stale.example"]);
    context.inModal.inbound = inbound;
    const state = bindRealityComputed({inbound});
    for (const flag of [undefined, false, "true"]) {
        const row = {target: "93.184.215.14:443", feasible: true,
            sni: "attempted.example", sniTested: flag,
            sniCandidates: ["first.example", "second.example"], serverNames: ["third.example"]};
        modal.methods.useRealityFinderRow.call(state, row);
        assert.equal(inbound.stream.reality.serverNames, "first.example,second.example,third.example");
        assert.equal(modal.computed.realityScanTestedSni.call(state), scannerLabel("notTested"));
    }

    const noSni = {target: "93.184.215.14:443", feasible: true, sni: "", sniTested: false,
        sniCandidates: [], serverNames: []};
    modal.methods.useRealityFinderRow.call(state, noSni);
    assert.equal(inbound.stream.reality.serverNames, "");
    assert.equal(modal.computed.realityScanTestedSni.call(state), scannerLabel("notTested"));
    assert.equal(modal.computed.realityScanTitleText.call(state), scannerLabel("capabilityChecked"));
});

test("all SAN candidates stay available in multi-SNI choices without replacing current selections", () => {
    const state = {
        realityServerNames: ["current.example"],
        realityScanResult: {sni: "tested.example", sniTested: true,
            sniCandidates: ["scan.example"], serverNames: ["scan-legacy.example"]},
        realityFinderRows: [{sni: "unconfirmed.example", sniTested: false,
            sniCandidates: ["finder.example"], serverNames: ["finder-legacy.example"]}],
    };
    const choices = JSON.parse(JSON.stringify(modal.computed.realitySniChoices.call(state)));
    assert.deepEqual(choices, ["current.example", "tested.example", "scan.example", "scan-legacy.example",
        "finder.example", "finder-legacy.example"]);
});

test("scan markup explains public scope, TLS capability, and the untested candidate list", () => {
    const form = read("web/html/form/reality_settings.html");
    assert.doesNotMatch(form, /SNI used/i);
    assert.match(form, /i18n "pages\.inbounds\.realityScanner\.testedSni"[\s\S]*?\[\[ realityScanTestedSni \]\]/);
    assert.match(form, /i18n "pages\.inbounds\.realityScanner\.candidateSni"[\s\S]*?\[\[ realityScanSniCandidates \]\]/);
    assert.match(form, /i18n "pages\.inbounds\.realityScanner\.publicOnly"/);
    assert.match(form, /i18n "pages\.inbounds\.realityScanner\.trustUnchecked"/);
    assert.match(form, /i18n "pages\.inbounds\.realityScanner\.finderNotice"/);
    assert.match(form, /record\.feasible \? realityFinderFeasibleText/);
    assert.equal(modal.data.realityFinderFeasibleText, scannerLabel("tlsFeasible"));
    assert.match(form, /<a-button\b[^>]*v-if="record.feasible"[^>]*@click="useRealityFinderRow\(record\)"/);
});

test("Finder keeps its GET contract and releases loading state on a rejected request", async () => {
    const calls = [];
    const errors = [];
    context.HttpUtil = {
        async get(path, params) {
            calls.push({path, params});
            return {success: false, msg: "Public destinations only"};
        },
    };
    context.inModal.visible = true;
    const state = {inbound: context.inModal.inbound, realityFinderOpen: true,
        realityFinderBusy: false, realityFinderQuery: " 93.184.215.0/24 ",
        realityFinderRows: [], $message: {error(message) { errors.push(message); }}};
    await modal.methods.runRealityFinder.call(state);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].path, "/panel/api/server/findRealityTargets");
    assert.equal(calls[0].params.query, "93.184.215.0/24");
    assert.equal(state.realityFinderBusy, false);
    assert.deepEqual(errors, ["Public destinations only"]);
    assert.deepEqual(state.realityFinderRows, []);
});

test("the scan card names its historical probed destination rather than the edited Target input", () => {
    const form = read("web/html/form/reality_settings.html");
    const destination = form.match(/i18n "pages\.inbounds\.realityScanner\.probedDestination"\s*\}\}:\s*<b><bdi>\s*\[\[([^\]]+)\]\]\s*<\/bdi><\/b>/);
    assert.ok(destination, "the result card needs an escaped text binding for Probed destination");
    const realityScanResult = {target: "93.184.215.14:443", feasible: true};
    const inbound = realityInbound([]);
    inbound.stream.reality.target = "edited.example:8443";
    const display = () => vm.runInNewContext(destination[1], {realityScanResult, inbound});
    assert.equal(display(), realityScanResult.target);
    inbound.stream.reality.target = "another.example:443";
    assert.equal(display(), "93.184.215.14:443", "historical evidence must keep its own destination");
    assert.doesNotMatch(destination[1], /inbound|v-html/);
});

function deferredRealityScan(t, names = ["first.example", "second.example"]) {
    const owner = context.inModal;
    const previous = {http: context.HttpUtil, inbound: owner.inbound, loading: owner.loading,
        visible: owner.visible, confirmLoading: owner.confirmLoading, loadingToken: owner.loadingToken,
        scanRequest: owner.realityScanRequest};
    t.after(() => {
        context.inModal = owner;
        context.HttpUtil = previous.http;
        owner.inbound = previous.inbound;
        owner.loading = previous.loading;
        owner.visible = previous.visible;
        owner.confirmLoading = previous.confirmLoading;
        owner.loadingToken = previous.loadingToken;
        owner.realityScanRequest = previous.scanRequest;
    });
    const inbound = realityInbound(names);
    owner.inbound = inbound;
    owner.visible = true;
    owner.loading = modalLoading;
    owner.loadingToken = null;
    owner.realityScanRequest = null;
    let resolve, reject;
    const response = new Promise((done, fail) => { resolve = done; reject = fail; });
    const calls = [];
    context.HttpUtil = {get(path, params) { calls.push({path, params}); return response; }};
    const state = bindRealityComputed({
        get inbound() { return context.inModal.inbound; },
        realityScanResult: null,
        _isDestroyed: false,
        _isBeingDestroyed: false,
        $message: {warn(message) { throw new Error(message); }},
    });
    const result = {target: inbound.stream.reality.target, feasible: true,
        sni: "first.example", sniTested: true, serverNames: ["first.example", "second.example"]};
    const pending = modal.methods.scanRealityTarget.call(state);
    assert.equal(calls.length, 1, "the request must start before the form is changed");
    assert.equal(calls[0].path, "/panel/api/server/scanRealityTarget");
    assert.equal(calls[0].params.target, "old.example:443");
    assert.equal(calls[0].params.sni, names[0] || "");
    assert.equal(owner.confirmLoading, true, "the pending request must acquire its modal's loading state");
    return {owner, inbound, state, pending, result,
        succeed() { resolve({success: true, obj: result}); }, reject};
}

test("a deferred scan cannot publish or auto-fill SNI after the Target changes", async t => {
    const scan = deferredRealityScan(t, []);
    scan.inbound.stream.reality.target = "changed.example:443";
    scan.succeed();
    await scan.pending;
    assert.equal(scan.inbound.stream.reality.serverNames, "", "a stale probe must not fill the changed form's SNI");
    assert.equal(scan.state.realityScanResult, null, "a changed destination must not receive the old probe result");
    assert.equal(scan.owner.confirmLoading, false);
});

for (const names of [["first.example", "new-second.example"], ["second.example", "first.example"], []]) {
    test("a deferred scan ignores changed SNI selections: " + JSON.stringify(names), async t => {
        const scan = deferredRealityScan(t);
        scan.state.realityServerNames = names;
        scan.succeed();
        await scan.pending;
        assert.equal(scan.inbound.stream.reality.serverNames, names.join(","), "late auto-fill must preserve current selections");
        assert.equal(scan.state.realityScanResult, null, "all selected names and their order belong to the request snapshot");
        assert.equal(scan.owner.confirmLoading, false);
    });
}

test("a deferred scan cannot apply to a replacement inbound with identical Target and SNI", async t => {
    const scan = deferredRealityScan(t, []);
    const replacement = realityInbound([]);
    context.inModal.inbound = replacement;
    const currentResult = {target: "current.example:443", feasible: false};
    scan.state.realityScanResult = currentResult;
    scan.succeed();
    await scan.pending;
    assert.equal(replacement.stream.reality.serverNames, "", "the previous inbound's scan must not fill a replacement");
    assert.equal(scan.inbound.stream.reality.serverNames, "");
    assert.equal(scan.state.realityScanResult, currentResult, "the current form's evidence must survive a late response");
    assert.equal(scan.owner.confirmLoading, false);
});

for (const flag of ["_isBeingDestroyed", "_isDestroyed"]) {
    test("a deferred scan ignores a Vue instance with " + flag, async t => {
        const scan = deferredRealityScan(t, []);
        scan.state[flag] = true;
        scan.succeed();
        await scan.pending;
        assert.equal(scan.inbound.stream.reality.serverNames, "", "a dead Vue instance must not fill SNI");
        assert.equal(scan.state.realityScanResult, null, "a dead Vue instance must not publish scan evidence");
        assert.equal(scan.owner.confirmLoading, false);
    });
}

test("a deferred scan releases its original loading owner after soft navigation", async t => {
    const scan = deferredRealityScan(t, []);
    const replacement = realityInbound([]);
    const replacementLoading = [];
    context.inModal = {inbound: replacement, loading(value) { replacementLoading.push(value); }};
    scan.state._isDestroyed = true;
    scan.succeed();
    await scan.pending;
    assert.equal(scan.owner.confirmLoading, false, "the request must release the modal that started it");
    assert.deepEqual(replacementLoading, [], "a late request must not alter the new modal's loading state");
    assert.equal(replacement.stream.reality.serverNames, "");
    assert.equal(scan.state.realityScanResult, null);
});

test("a deferred scan still publishes and fills an unchanged empty SNI selection", async t => {
    const scan = deferredRealityScan(t, []);
    scan.succeed();
    await scan.pending;
    assert.equal(scan.state.realityScanResult, scan.result);
    assert.equal(scan.inbound.stream.reality.serverNames, "first.example");
    assert.equal(scan.owner.confirmLoading, false);
});

test("a failed deferred request still releases loading without mutating scan evidence", async t => {
    const scan = deferredRealityScan(t, []);
    const failed = new Error("Network unavailable");
    const assertion = assert.rejects(scan.pending, error => error === failed);
    scan.reject(failed);
    await assertion;
    assert.equal(scan.state.realityScanResult, null);
    assert.equal(scan.inbound.stream.reality.serverNames, "");
    assert.equal(scan.owner.confirmLoading, false);
});

function loadingRequests(t) {
    const owner = context.inModal;
    const originalOwner = Object.getOwnPropertyDescriptors(owner);
    const previous = {http: context.HttpUtil, vue: context.inboundModalVueInstance};
    const requests = [];
    const pending = [];
    const errors = [];
    owner.inbound = realityInbound([]);
    owner.visible = true;
    owner.confirmLoading = false;
    owner.loading = modalLoading;
    owner.loadingToken = null;
    owner.realityScanRequest = null;
    owner.realityKeyRequests = [];
    const state = bindRealityComputed({
        inModal: owner,
        get inbound() { return context.inModal.inbound; },
        realityScanResult: null, realityFinderOpen: true, realityFinderBusy: false,
        realityFinderRows: [], realityFinderQuery: "93.184.215.0/24",
        _isDestroyed: false, _isBeingDestroyed: false,
        $message: {error(message) { errors.push(message); }, warn(message) { throw new Error(message); }},
        $nextTick() {},
    });
    for (const [name, method] of Object.entries(modal.methods)) state[name] = method.bind(state);
    state.loadNodes = () => {};
    state.loadNodeCertOptions = () => {};
    context.inboundModalVueInstance = state;
    context.HttpUtil = {
        get(path, params) {
            let resolve, reject;
            const response = new Promise((done, fail) => { resolve = done; reject = fail; });
            requests.push({path, params, resolve, reject,
                succeed(obj) { resolve({success: true, obj}); },
                fail() { resolve({success: false, msg: "Request canceled"}); },
            });
            return response;
        },
    };
    t.after(async () => {
        requests.forEach(request => request.fail());
        await Promise.allSettled(pending);
        context.inModal = owner;
        context.inboundModalVueInstance = previous.vue;
        context.HttpUtil = previous.http;
        for (const name of Object.keys(owner)) delete owner[name];
        Object.defineProperties(owner, originalOwner);
    });
    return {owner, state, requests, errors,
        start(method = "scanRealityTarget") {
            const response = typeof method === "function" ? method() : state[method]();
            response.catch(() => {});
            pending.push(response);
            return response;
        },
        closeFinder() {
            state.realityFinderOpen = false;
            if (modal.watch.realityFinderOpen) modal.watch.realityFinderOpen.call(state, false);
        },
        closeViaModel() {
            owner.visible = false;
            modal.watch["inModal.visible"].call(state, false);
        },
        reopen() { owner.show({inbound: owner.inbound}); },
    };
}

const scanEvidence = marker => ({target: "old.example:443", feasible: true,
    sni: marker + ".example", sniTested: true, serverNames: [marker + ".example"]});

for (const finish of ["success", "failure", "cancellation"]) {
    test("REALITY loading ownership: an older scan " + finish + " cannot unlock a newer scan", async t => {
        const fixture = loadingRequests(t);
        const old = fixture.start();
        const current = fixture.start();
        assert.equal(fixture.requests.length, 2);
        if (finish === "success") fixture.requests[0].succeed(scanEvidence("old"));
        else if (finish === "failure") fixture.requests[0].fail();
        else fixture.requests[0].reject(Object.assign(new Error("canceled"), {code: "ERR_CANCELED"}));
        await Promise.allSettled([old]);
        assert.equal(fixture.owner.confirmLoading, true, "an older finally must not release a newer scan's loading");
        assert.equal(fixture.state.realityScanResult, null, "an older response must not publish over a pending scan");
        const result = scanEvidence("current");
        fixture.requests[1].succeed(result);
        await current;
        assert.equal(fixture.owner.confirmLoading, false);
        assert.equal(fixture.state.realityScanResult, result);
    });
}

test("REALITY loading ownership: the newest scan evidence survives a later older response", async t => {
    const fixture = loadingRequests(t);
    const old = fixture.start();
    const current = fixture.start();
    // Keep SNI unchanged so only request ownership can reject the older response.
    const result = {...scanEvidence("current"), sni: "", serverNames: []};
    fixture.requests[1].succeed(result);
    await current;
    fixture.requests[0].succeed(scanEvidence("old"));
    await old;
    assert.equal(fixture.state.realityScanResult, result, "late old evidence must not replace a completed newer scan");
    assert.equal(fixture.owner.inbound.stream.reality.serverNames, "");
    assert.equal(fixture.owner.confirmLoading, false);
});

test("REALITY loading ownership: a scan cannot release loading acquired by another modal operation", async t => {
    const fixture = loadingRequests(t);
    const old = fixture.start();
    fixture.owner.loading(true);
    fixture.requests[0].succeed(scanEvidence("old"));
    await old;
    assert.equal(fixture.owner.confirmLoading, true, "the later modal operation owns confirmLoading");
    fixture.owner.loading(false);
    assert.equal(fixture.owner.confirmLoading, false);
});

for (const close of ["close", "v-model"]) {
    test("REALITY loading ownership: " + close + " then reopen protects the new form's pending scan", async t => {
        const fixture = loadingRequests(t);
        const old = fixture.start();
        if (close === "close") fixture.owner.close();
        else fixture.closeViaModel();
        fixture.reopen();
        const currentInbound = fixture.owner.inbound;
        const current = fixture.start();
        fixture.requests[0].succeed(scanEvidence("old"));
        await old;
        assert.equal(fixture.owner.confirmLoading, true, "a closed form's finally must not unlock the reopened form");
        assert.equal(currentInbound.stream.reality.serverNames, "");
        assert.equal(fixture.state.realityScanResult, null);
        fixture.requests[1].succeed(scanEvidence("current"));
        await current;
        assert.equal(currentInbound.stream.reality.serverNames, "current.example");
        assert.equal(fixture.owner.confirmLoading, false);
    });
}

test("REALITY loading ownership: a closed form cannot receive pending scan evidence", async t => {
    const fixture = loadingRequests(t);
    const old = fixture.start();
    fixture.closeViaModel();
    fixture.requests[0].succeed(scanEvidence("old"));
    await old;
    assert.equal(fixture.state.realityScanResult, null, "closing through v-model invalidates pending scan evidence");
    assert.equal(fixture.owner.inbound.stream.reality.serverNames, "");
    assert.equal(fixture.owner.confirmLoading, false);
});

for (const invalidate of ["target", "SNI", "inbound", "closed", "destroyed"]) {
    for (const finish of ["failure", "cancellation"]) {
        test("REALITY loading ownership: current scan " + finish + " releases after " + invalidate + " changes", async t => {
            const fixture = loadingRequests(t);
            const response = fixture.start();
            if (invalidate === "target") fixture.owner.inbound.stream.reality.target = "changed.example:443";
            if (invalidate === "SNI") fixture.state.realityServerNames = ["changed.example"];
            if (invalidate === "inbound") fixture.owner.inbound = realityInbound([]);
            if (invalidate === "closed") fixture.closeViaModel();
            if (invalidate === "destroyed") fixture.state._isDestroyed = true;
            if (finish === "failure") {
                fixture.requests[0].fail();
                await response;
            } else {
                const canceled = Object.assign(new Error("canceled"), {code: "ERR_CANCELED"});
                fixture.requests[0].reject(canceled);
                await assert.rejects(response, error => error === canceled);
            }
            assert.equal(fixture.owner.confirmLoading, false, "only ownership, not snapshot validity, gates loading cleanup");
            assert.equal(fixture.state.realityScanResult, null);
        });
    }
}

test("REALITY loading ownership: Finder ignores a duplicate start while its request is current", async t => {
    const fixture = loadingRequests(t);
    const pending = fixture.start("runRealityFinder");
    await fixture.start("runRealityFinder");
    assert.equal(fixture.requests.length, 1);
    assert.equal(fixture.state.realityFinderBusy, true);
    const rows = [scanEvidence("current")];
    fixture.requests[0].succeed(rows);
    await pending;
    assert.equal(fixture.state.realityFinderRows, rows);
    assert.equal(fixture.state.realityFinderBusy, false);
});

for (const finish of ["success", "failure", "cancellation"]) {
    test("REALITY loading ownership: an older Finder " + finish + " cannot unlock or populate a reopened Finder", async t => {
        const fixture = loadingRequests(t);
        const old = fixture.start("runRealityFinder");
        fixture.closeFinder();
        assert.equal(fixture.state.realityFinderBusy, false, "closing Finder releases its current busy state");
        fixture.state.realityFinderOpen = true;
        fixture.state.realityFinderQuery = "new.example";
        const current = fixture.start("runRealityFinder");
        assert.equal(fixture.requests.length, 2, "a reopened Finder can start a fresh request");
        if (finish === "success") fixture.requests[0].succeed([scanEvidence("old")]);
        else if (finish === "failure") fixture.requests[0].fail();
        else fixture.requests[0].reject(Object.assign(new Error("canceled"), {code: "ERR_CANCELED"}));
        await Promise.allSettled([old]);
        assert.equal(fixture.state.realityFinderBusy, true, "an old Finder finally must not release a newer request");
        assert.equal(fixture.state.realityFinderRows.length, 0);
        assert.deepEqual(fixture.errors, [], "an invalidated Finder must not publish a late error");
        const rows = [scanEvidence("current")];
        fixture.requests[1].succeed(rows);
        await current;
        assert.equal(fixture.state.realityFinderRows, rows);
        assert.equal(fixture.state.realityFinderBusy, false);
    });
}

for (const invalidate of ["query", "inbound", "closed", "destroyed", "soft navigation"]) {
    test("REALITY loading ownership: Finder discards late rows after " + invalidate, async t => {
        const fixture = loadingRequests(t);
        const response = fixture.start("runRealityFinder");
        if (invalidate === "query") fixture.state.realityFinderQuery = "new.example";
        if (invalidate === "inbound") fixture.reopen();
        if (invalidate === "closed") fixture.closeViaModel();
        if (invalidate === "destroyed") fixture.state._isDestroyed = true;
        if (invalidate === "soft navigation") {
            context.inModal = {inbound: realityInbound([]), visible: true, confirmLoading: true};
        }
        fixture.requests[0].succeed([scanEvidence("old")]);
        await response;
        assert.equal(fixture.state.realityFinderRows.length, 0, "invalidated Finder rows must not enter the current form");
        assert.equal(fixture.state.realityFinderBusy, false);
        if (invalidate === "soft navigation") assert.equal(context.inModal.confirmLoading, true);
    });
}

for (const finish of ["failure", "cancellation"]) {
    test("REALITY loading ownership: current Finder " + finish + " releases busy after query changes", async t => {
        const fixture = loadingRequests(t);
        const response = fixture.start("runRealityFinder");
        fixture.state.realityFinderQuery = "new.example";
        if (finish === "failure") {
            fixture.requests[0].fail();
            await response;
        } else {
            const canceled = Object.assign(new Error("canceled"), {code: "ERR_CANCELED"});
            fixture.requests[0].reject(canceled);
            await assert.rejects(response, error => error === canceled);
        }
        assert.equal(fixture.state.realityFinderBusy, false);
        assert.equal(fixture.state.realityFinderRows.length, 0);
        assert.deepEqual(fixture.errors, [], "an invalidated query must not show a stale error");
    });
}

function realHttpRequests(t) {
    const previous = {axios: context.axios, console: context.console,
        message: context.Vue.prototype.$message, formData: context.FormData, open: context.window.open};
    const fixture = loadingRequests(t);
    const globalMessages = [];
    const consoleErrors = [];
    const confirmations = [];
    context.HttpUtil = realHttp;
    context.Vue.prototype.$message = {
        error(message) { globalMessages.push({type: "error", message}); },
        success(message) { globalMessages.push({type: "success", message}); },
    };
    context.console = {...console, error(...args) { consoleErrors.push(args); }};
    context.FormData = FormData;
    context.window.open = () => {};
    fixture.state.$confirm = options => { confirmations.push(options); };
    fixture.owner.inbound.settings.selectedAuth = "chosen";
    fixture.owner.inbound.id = 1;
    const request = (path, config, method) => {
        let resolve, reject;
        const response = new Promise((done, fail) => { resolve = done; reject = fail; });
        fixture.requests.push({path, config, method, resolve, reject,
            succeed(obj, msg = "") { resolve({data: {success: true, msg, obj}}); },
            fail(msg = "Request failed") { resolve({data: {success: false, msg}}); },
        });
        return response;
    };
    context.axios = {
        get(path, config) { return request(path, config, "GET"); },
        post(path, data, config) { return request(path, config, "POST"); },
    };
    t.after(() => {
        context.axios = previous.axios;
        context.console = previous.console;
        context.Vue.prototype.$message = previous.message;
        context.FormData = previous.formData;
        context.window.open = previous.open;
    });
    return {...fixture, globalMessages, consoleErrors,
        startOperation(name) {
            return fixture.start(() => {
                if (name === "generateSstpCert" || name === "generateIkev2Cert") {
                    fixture.state[name]();
                    return confirmations.pop().onOk();
                }
                return fixture.state[name]("tcp");
            });
        },
    };
}

const generatedKeys = {privateKey: "new-private", publicKey: "new-public", seed: "new-seed", verify: "new-verify",
    echServerKeys: "new-ech-keys", echConfigList: "new-ech-config", caCert: "new-ca", caKey: "new-ca-key",
    serverCert: "new-server", serverKey: "new-server-key", tlsCrypt: "new-crypt", certificate: "new-cert", key: "new-key",
    auths: [{label: "chosen", decryption: "new-decryption", encryption: "new-encryption"}]};

for (const operation of ["getNewX25519Cert", "getNewmldsa65", "getNewVlessEnc", "getNewEchCert",
    "generateOpenVpnCerts", "generateOcservCert", "generateSstpCert", "generateIkev2Cert", "downloadOvpn"]) {
    for (const startFirst of ["operation", "scan"]) {
        for (const finishFirst of ["operation", "scan"]) {
            test("REALITY actual HTTP: " + operation + ", start " + startFirst + ", finish " + finishFirst, async t => {
                const fixture = realHttpRequests(t);
                const pending = {}, requests = {};
                for (const name of [startFirst, startFirst === "scan" ? "operation" : "scan"]) {
                    pending[name] = name === "scan" ? fixture.start() : fixture.startOperation(operation);
                    requests[name] = fixture.requests.at(-1);
                }
                assert.equal(fixture.requests.length, 2, "both real modal methods must reach the real HttpUtil and Axios");
                assert.equal(requests.scan.path, "/panel/api/server/scanRealityTarget");
                const evidence = scanEvidence("current");
                const finish = async name => {
                    requests[name].succeed(name === "scan" ? evidence : generatedKeys);
                    await pending[name];
                };
                await finish(finishFirst);
                assert.equal(fixture.owner.confirmLoading, true, "one actual HTTP operation is still pending");
                await finish(finishFirst === "scan" ? "operation" : "scan");
                assert.equal(fixture.state.realityScanResult, evidence, "another operation must not invalidate current scan evidence");
                assert.equal(fixture.owner.confirmLoading, false, "every completed operation releases its own loading");
                assert.deepEqual(fixture.globalMessages, []);
            });
        }
    }
}

for (const method of ["scanRealityTarget", "runRealityFinder"]) {
    const changes = method === "scanRealityTarget"
        ? ["closed", "reopened", "target", "SNI", "destroyed", "new request", "soft navigation"]
        : ["closed", "reopened", "query", "destroyed", "new request", "soft navigation"];
    for (const change of changes) {
        for (const finish of ["failure", "exception", "cancellation"]) {
            test("REALITY actual HTTP: " + method + " suppresses stale " + finish + " after " + change, async t => {
                const fixture = realHttpRequests(t);
                const pending = fixture.start(method);
                const oldRequest = fixture.requests[0];
                if (change === "closed") fixture.closeViaModel();
                if (change === "reopened") { fixture.closeViaModel(); fixture.reopen(); }
                if (change === "target") fixture.owner.inbound.stream.reality.target = "changed.example:443";
                if (change === "SNI") fixture.state.realityServerNames = ["changed.example"];
                if (change === "query") fixture.state.realityFinderQuery = "changed.example";
                if (change === "destroyed") fixture.state._isDestroyed = true;
                if (change === "soft navigation") {
                    context.inModal = {inbound: realityInbound([]), visible: true, confirmLoading: true};
                }
                if (change === "new request") {
                    if (method === "runRealityFinder") {
                        fixture.closeFinder();
                        fixture.state.realityFinderOpen = true;
                    }
                    fixture.start(method);
                }
                if (finish === "failure") oldRequest.fail("stale failure");
                else oldRequest.reject(Object.assign(new Error("stale " + finish),
                    finish === "cancellation" ? {code: "ERR_CANCELED", __CANCEL__: true} : {}));
                await pending;
                assert.deepEqual(fixture.globalMessages, [], "real HttpUtil must not publish a stale global notification");
                assert.deepEqual(fixture.errors, [], "local notification must also obey the request snapshot");
                assert.equal(fixture.state.realityScanResult, null);
                assert.equal(fixture.state.realityFinderRows.length, 0);
                if (change === "new request") {
                    if (method === "scanRealityTarget") assert.equal(fixture.owner.confirmLoading, true);
                    else assert.equal(fixture.state.realityFinderBusy, true);
                }
            });
        }
    }
    for (const finish of ["failure", "exception", "cancellation"]) {
        test("REALITY actual HTTP: " + method + " reports its current " + finish + " exactly once locally", async t => {
            const fixture = realHttpRequests(t);
            const pending = fixture.start(method);
            if (finish === "failure") fixture.requests[0].fail("current failure");
            else fixture.requests[0].reject(Object.assign(new Error("current " + finish),
                finish === "cancellation" ? {code: "ERR_CANCELED", __CANCEL__: true} : {}));
            await pending;
            assert.deepEqual(fixture.globalMessages, [], "scanner requests opt out of automatic notifications");
            assert.deepEqual(fixture.errors, ["current " + finish], "the current form reports a failure once");
            assert.equal(fixture.owner.confirmLoading, false);
            assert.equal(fixture.state.realityFinderBusy, false);
        });
    }
}

for (const finish of ["success", "failure", "exception"]) {
    test("REALITY actual HTTP: ordinary GET retains its default notification for " + finish, async t => {
        const fixture = realHttpRequests(t);
        const pending = realHttp.get("/panel/ordinary", {id: 1}, {timeout: 42});
        if (finish === "exception") fixture.requests[0].reject(new Error("ordinary exception"));
        else if (finish === "failure") fixture.requests[0].fail("ordinary failure");
        else fixture.requests[0].succeed({value: 1}, "ordinary success");
        const message = await pending;
        assert.deepEqual(fixture.globalMessages, [{type: finish === "success" ? "success" : "error",
            message: "ordinary " + finish}]);
        assert.equal(message.msg, "ordinary " + finish);
        assert.equal(fixture.requests[0].config.timeout, 42);
        assert.equal(fixture.requests[0].config.params.id, 1);
    });
}

test("REALITY actual HTTP: silent GET preserves Axios options and its error message", async t => {
    const fixture = realHttpRequests(t);
    const options = {notify: false, timeout: 42, headers: {"X-Test": "present"}};
    const pending = realHttp.get("/panel/quiet", {id: 1}, options);
    fixture.requests[0].fail("quiet failure");
    const message = await pending;
    assert.deepEqual(fixture.globalMessages, [], "notify:false must suppress the real HttpUtil side effect");
    assert.equal(message.msg, "quiet failure", "caller-owned errors must retain their message");
    assert.equal(fixture.requests[0].config.notify, undefined, "notify is a helper option, not an Axios option");
    assert.equal(fixture.requests[0].config.timeout, 42);
    assert.equal(fixture.requests[0].config.headers, options.headers);
    assert.equal(options.notify, false, "options must not be mutated");
});

for (const operation of ["getNewX25519Cert", "getNewmldsa65"]) {
    for (const startFirst of ["keys", "save"]) {
        for (const finishFirst of ["keys", "save"]) {
            test("REALITY key loading ownership: " + operation + ", start " + startFirst + ", finish " + finishFirst, async t => {
                const fixture = realHttpRequests(t);
                const pending = {}, requests = {};
                for (const name of [startFirst, startFirst === "keys" ? "save" : "keys"]) {
                    pending[name] = name === "keys" ? fixture.startOperation(operation)
                        : fixture.start(() => realHttp.postWithModal("/panel/api/inbounds/update/1", {}, fixture.owner));
                    requests[name] = fixture.requests.at(-1);
                }
                assert.equal(fixture.requests.length, 2, "key generation and Save must both reach real HttpUtil");
                const finish = async name => {
                    // A failed Save keeps the form open while the other operation completes.
                    if (name === "save") requests[name].fail("");
                    else requests[name].succeed(generatedKeys);
                    await pending[name];
                };
                await finish(finishFirst);
                assert.equal(fixture.owner.confirmLoading, true, "the unfinished operation must retain loading");
                await finish(finishFirst === "keys" ? "save" : "keys");
                assert.equal(fixture.owner.confirmLoading, false, "both completed operations release loading");
            });
        }
    }
}

for (const finishFirst of [0, 1]) {
    test("REALITY key loading ownership: overlapping key requests finish " + finishFirst + " first", async t => {
        const fixture = realHttpRequests(t);
        const pending = [fixture.startOperation("getNewX25519Cert"), fixture.startOperation("getNewmldsa65")];
        fixture.requests[finishFirst].succeed(generatedKeys);
        await pending[finishFirst];
        assert.equal(fixture.owner.confirmLoading, true, "the other REALITY key request is still pending");
        fixture.requests[1 - finishFirst].succeed(generatedKeys);
        await pending[1 - finishFirst];
        assert.equal(fixture.owner.confirmLoading, false);
    });
}

for (const operation of ["getNewX25519Cert", "getNewmldsa65"]) {
    test("REALITY key loading ownership: a closed " + operation + " cannot unlock a reopened Save", async t => {
        const fixture = realHttpRequests(t);
        const old = fixture.startOperation(operation);
        fixture.closeViaModel();
        fixture.reopen();
        const replacement = fixture.owner.inbound;
        const before = JSON.stringify(replacement.toJson());
        const save = fixture.start(() => realHttp.postWithModal("/panel/api/inbounds/update/1", {}, fixture.owner));
        fixture.requests[0].succeed(generatedKeys);
        await old;
        assert.equal(fixture.owner.confirmLoading, true, "a closed form's key response must not release current Save");
        assert.equal(JSON.stringify(replacement.toJson()), before, "a closed form's keys must not enter the reopened form");
        fixture.requests[1].fail("");
        await save;
        assert.equal(fixture.owner.confirmLoading, false);
    });

    test("REALITY key loading ownership: " + operation + " releases loading when HTTP throws", async t => {
        const fixture = loadingRequests(t);
        const pending = fixture.start(operation);
        const error = new Error("Network unavailable");
        fixture.requests[0].reject(error);
        await assert.rejects(pending, failure => failure === error);
        assert.equal(fixture.owner.confirmLoading, false);
        assert.equal(fixture.owner.realityKeyRequests.length, 0, "failed keys must release their ownership");
    });

    test("REALITY key loading ownership: " + operation + " releases only its owner after soft navigation", async t => {
        const fixture = realHttpRequests(t);
        const inbound = fixture.owner.inbound;
        const before = JSON.stringify(inbound.toJson());
        const pending = fixture.startOperation(operation);
        fixture.state._isDestroyed = true;
        const replacement = {inbound: realityInbound([]), visible: true, confirmLoading: true};
        context.inModal = replacement;
        fixture.requests[0].succeed(generatedKeys);
        await pending;
        assert.equal(fixture.owner.confirmLoading, false, "the destroyed modal releases its own request");
        assert.equal(replacement.confirmLoading, true, "a late request cannot unlock the new page's modal");
        assert.equal(JSON.stringify(inbound.toJson()), before, "destroyed forms must not receive late keys");
    });
}
