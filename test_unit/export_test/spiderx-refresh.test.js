"use strict";
const assert = require("node:assert/strict");
const {test} = require("node:test");
const {context, modal, read, realityInbound} = require("./reality-test-helpers");

test("SpiderX refresh is exposed accessibly and generates a slash plus 15 random characters", () => {
    const form = read("web/html/form/reality_settings.html");
    assert.match(form, /aria-label="Refresh SpiderX"/);
    assert.match(form, /@click="randomizeRealitySpiderX"/);

    const inbound = realityInbound();
    context.inModal.inbound = inbound;
    const originalRandomSeq = context.RandomUtil.randomSeq;
    context.RandomUtil.randomSeq = length => {
        assert.equal(length, 15);
        return "abcdefghijklmno";
    };
    try {
        modal.methods.randomizeRealitySpiderX.call({inbound});
        assert.equal(inbound.stream.reality.settings.spiderX, "/abcdefghijklmno");
    } finally {
        context.RandomUtil.randomSeq = originalRandomSeq;
    }
});
