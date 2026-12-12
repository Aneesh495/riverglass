const assert = require("node:assert/strict");
const { readFile, writeFile } = require("node:fs/promises");
const { join } = require("node:path");
const { chromium } = require("playwright");

const [, , url, evidence] = process.argv;
const desktop = { width: 1366, height: 860 };
const mobile = { width: 390, height: 844 };
const roomPath = /^\/api\/rooms\/[a-f0-9]+$/;
const historyPath = /^\/api\/rooms\/[a-f0-9]+\/history\/0$/;
const errors = [];
const results = { profiles: [], scenarios: [] };

function action(page, label) {
  return page.locator("#actions").getByRole("button", { name: label, exact: typeof label === "string" });
}

async function response(page, button, route, status = 200, keyboard = false) {
  const method = route === historyPath ? "GET" : "POST";
  const [received] = await Promise.all([
    page.waitForResponse(r => route.test(new URL(r.url()).pathname) && r.request().method() === method),
    keyboard ? button.press("Enter") : button.click(),
  ]);
  const body = await received.json();
  assert.equal(received.status(), status, JSON.stringify(body.error ?? "") + " on " + route);
  return body;
}

function recordPageErrors(page) {
  page.setDefaultTimeout(5000);
  page.on("pageerror", error => errors.push(error.message));
}

async function renderedRoom(page, room) {
  await page.waitForFunction(count => document.querySelectorAll("#history li").length === count,
    Math.max(1, room.view.events.length));
  assert.equal(await page.locator("#game-name").textContent(), room.view.profile.name);
}

async function open(page, profile, mode, options = {}) {
  await page.getByRole("button", { name: "Table", exact: true }).click();
  if (!await page.locator("#lobby").isVisible()) await page.getByRole("button", { name: "New table" }).click();
  await page.locator("#game").selectOption(profile);
  await page.locator("#lobby [name=mode]").selectOption(mode);
  await page.locator("#lobby [name=seats]").fill(String(options.seats ?? 2));
  await page.locator("#lobby [name=seats]").press("Tab");
  if (mode === "play") await page.locator("#lobby [name=humans]").fill(String(options.humans ?? 1));
  if (mode === "editor") {
    await page.locator("#lobby [name=deckPrefix]").fill(options.deck ?? "");
    const advanced = page.locator("#editor-position");
    if (await advanced.getAttribute("open") === null) await advanced.locator("summary").click();
    await page.locator("[name=positionStacks]").fill(options.stacks ?? "");
    await page.locator("[name=positionStakes]").fill(options.stakes ?? "");
    await page.locator("[name=positionActions]").fill(options.prefix ?? "");
  }
  const result = await response(page, page.getByRole("button", { name: "Deal a hand" }),
    /^\/api\/rooms$/, options.error ? 422 : 200, options.keyboard);
  if (!options.error) await renderedRoom(page, result);
  return result;
}

async function finish(page, room) {
  for (let i = 0; i < 45 && room.view.phase !== "complete"; i++) {
    const moves = room.view.legal.moves;
    let button;
    if (moves.includes("discard")) {
      if (room.view.legal.minDiscard > 0) {
        await page.locator("#seats .actor button.card").first().click();
        button = action(page, "Discard 1");
      } else {
        button = action(page, "Stand pat");
      }
    } else {
      assert(moves.includes("check") || moves.includes("call"), "table must offer a passive action");
      button = action(page, /^(Check|Call \d+)$/);
    }
    room = await response(page, button, roomPath);
    await renderedRoom(page, room);
  }
  assert.equal(room.view.phase, "complete", room.view.profile.id);
  await page.locator("#stage").getByText("Hand complete").waitFor();
  return room;
}

async function openReplay(page) {
  await page.getByRole("button", { name: "Open replay" }).click();
  return response(page, page.getByRole("button", { name: "Open hand" }), historyPath);
}

async function compareBranch(page, prefix, customDraw = "") {
  await page.getByRole("button", { name: "Replay", exact: true }).click();
  await page.locator("#branch-form [name=prefix]").fill(String(prefix));
  await response(page, page.getByRole("button", { name: "Open branch" }), /^\/api\/replay$/);
  await page.getByRole("button", { name: "Analyze this position" }).click();
  assert.equal(await page.locator("#ev-position").evaluate(el => el === document.activeElement), true);
  await page.locator("#ev-form [name=samples]").fill("32");
  await page.locator("#ev-form [name=style]").selectOption("check-call");
  await page.locator("#ev-form [name=discardPositions]").fill(customDraw);
  const output = await response(page, page.getByRole("button", { name: "Compare actions" }), /^\/api\/replay\/ev$/);
  await page.locator("#ev-result").getByText(/32 paired samples/).waitFor();
  assert(output.actions.length > 0);
  return output;
}

async function profileMatrix(page, profiles) {
  for (const id of profiles) {
    for (const mode of ["editor", "play"]) {
      const room = await finish(page, await open(page, id, mode));
      assert.equal(room.view.profile.id, id);
      assert.equal(room.view.seats.reduce((sum, seat) => sum + seat.stack, 0), 160);
      if (mode === "play") {
        assert(room.view.events.some(e => e.kind === "action" && e.seat === 1), id + " bot never acted");
        assert((await page.locator("#room-controls p").textContent()).includes("/" + id + " "));
      }
      const replay = await openReplay(page);
      assert.deepEqual(replay.view.settlement, room.view.settlement);
      await page.locator("#replay-result").getByText(/Hand complete/).waitFor();
      results.profiles.push({ id, mode, decisions: replay.steps,
        comparedActions: mode === "editor" ? (await compareBranch(page, 0)).actions.length : 0 });
    }
    console.log("Verified", id);
  }
}

function equityFixture(name) {
  return readFile(join("examples", name + ".json"), "utf8").then(JSON.parse);
}

async function setEquity(page, example, method, samples = "256") {
  await page.getByRole("button", { name: "Equity", exact: true }).click();
  const form = page.locator("#equity-form");
  await form.locator("[name=profile]").selectOption(example.profile);
  await form.locator("[name=method]").selectOption(method);
  await form.locator("[name=board]").fill(example.board.join(" "));
  await form.locator("[name=dead]").fill(example.dead.join(" "));
  await form.locator("[name=draws]").fill(String(example.drawsRemaining ?? 0));
  await form.locator("[name=samples]").fill(samples);
  await form.locator("[name=ranges]").fill(example.seats.map(seat =>
    seat.range.map(hand => hand.cards.join(" ") + " @ " + hand.weight).join("; ")).join("\n"));
  await form.locator("[name=exposed]").fill(example.seats.map(seat => (seat.exposed ?? []).join(" ")).join("\n"));
}

async function screenshot(page, name) {
  await page.screenshot({ path: join(evidence, name + ".png"), fullPage: true });
}

async function manualAnalyzer(page) {
  const start = page.getByRole("button", { name: "Calculate equity" });
  assert.equal(await page.locator("#ev-result").textContent(), "", "a new position must clear old action values");
  await setEquity(page, await equityFixture("weighted-holdem"), "exact");
  await page.route("**/api/equity", route => route.fulfill({
    status: 502, contentType: "text/html", body: "<h1>Bad Gateway</h1>",
  }), { times: 1 });
  await start.click();
  await page.locator("#equity-result").getByText("Request failed (HTTP 502)", { exact: true }).waitFor();

  for (const [name, text] of [
    ["weighted-holdem", "Seat 1 · 90.9%"],
    ["stud-river", "Seat 1 · 100.0%"],
    ["omaha-split", "Seat 1 · 50.0%"],
  ]) {
    await setEquity(page, await equityFixture(name), "exact");
    const result = await response(page, start, /^\/api\/equity$/);
    await page.locator("#equity-result").getByText(text).waitFor();
    assert.equal(result.exact, true);
    if (name === "omaha-split") {
      assert.equal(result.seats[0].secondaryShare, .5);
      assert.equal(result.seats[1].primaryShare, .5);
      await screenshot(page, "omaha-split-analysis");
    }
    results.scenarios.push({ name, deals: result.deals, shares: result.seats.map(s => s.share.mean) });
  }
  const draw = await equityFixture("draw-stage");
  await setEquity(page, draw, "exact");
  await response(page, start, /^\/api\/equity$/, 422);
  await page.locator("#equity-result").getByText(/select sampled equity/).waitFor();
  await setEquity(page, draw, "sampled");
  const sampled = await response(page, start, /^\/api\/equity$/);
  await page.locator("#equity-result").getByText("Sampled · 256 deals").waitFor();
  assert.equal(sampled.deals, 256);
  results.scenarios.push({ name: "sampled-draw", deals: sampled.deals, exactRefused: true });

  const invalid = await open(page, "holdem-nl", "editor", { deck: "As As", error: true });
  assert.match(invalid.error, /duplicate card/);
  await page.locator("#notice").getByText(/duplicate card/).waitFor();
  const sidePot = await open(page, "holdem-nl", "editor", {
    seats: 3, stacks: "20 5 20", stakes: "2 4 0 1", prefix: "raise 20\ncall", keyboard: true,
    deck: "As Ks Qs Ad Kd Qd 2c 7d 8c 9c 3h Jc 4s 3c",
  });
  assert.equal(sidePot.view.legal.call, 16);
  const paid = await response(page, action(page, "Call 16"), roomPath, 200, true);
  assert.deepEqual(paid.view.settlement.paid, [0, 15, 30]);
  await page.locator("#settlement").getByText(/Side 1 · 30 chips · Seat 3/).waitFor();

  await page.setViewportSize(mobile);
  const drawing = await open(page, "27-triple-fl", "editor", { prefix: "call\ncheck\ndiscard 1 3" });
  await page.locator("#stage").getByText(/Draw 1 · Seat 1 to act/).waitFor();
  const selected = page.locator("#seats .actor button.card").nth(1);
  await selected.press("Space");
  assert.equal(await selected.getAttribute("aria-pressed"), "true");
  await action(page, "Discard 1").waitFor();
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await screenshot(page, "mobile-draw-editor");
  const custom = await compareBranch(page, drawing.editorRecord.decisions.length, "2 4");
  assert(custom.actions.some(row => JSON.stringify(row.action.indices) === "[1,3]"));
  await page.locator("#ev-result").getByText(/Discard cards 2, 4 ·/).waitFor();
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));

  const heavy = {
    profile: "omaha6-pl", board: [], dead: [], seats: [
      { range: [{ cards: "As Ks Qs Js Ts 9s".split(" "), weight: 1 }] },
      { range: [{ cards: "Ah Kh Qh Jh Th 9h".split(" "), weight: 1 }] },
    ],
  };
  await setEquity(page, heavy, "sampled", "100000");
  await Promise.all([page.waitForRequest(r => new URL(r.url()).pathname === "/api/equity"), start.click()]);
  await page.locator("#cancel-equity").click();
  await page.locator("#equity-result").getByText("Calculation canceled.").waitFor();
  await setEquity(page, await equityFixture("weighted-holdem"), "exact");
  await response(page, start, /^\/api\/equity$/);
  await page.locator("#equity-result").getByText("Seat 1 · 90.9%").waitFor();
  results.scenarios.push({ name: "manual-ui", sidePots: [15, 30], customDiscard: [2, 4], canceled: true, mobile });
  await page.setViewportSize(desktop);
}

async function leaveDuringAction(page) {
  const room = await open(page, "holdem-nl", "editor");
  const notice = await page.locator("#notice").textContent();
  let started, release;
  const intercepted = new Promise(resolve => { started = resolve; });
  const delayed = new Promise(resolve => { release = resolve; });
  const routePath = "**/api/rooms/" + room.id;
  await page.route(routePath, async route => {
    if (route.request().method() !== "POST") return route.continue();
    started();
    await delayed;
    await route.fulfill({ status: 502, json: { error: "Obsolete table action" } });
  }, { times: 1 });
  const oldResponse = page.waitForResponse(r =>
    new URL(r.url()).pathname === "/api/rooms/" + room.id && r.request().method() === "POST");
  await action(page, /^(Check|Call [0-9]+)$/).click();
  await intercepted;
  await page.getByRole("button", { name: "New table", exact: true }).click();
  await page.locator("#lobby").waitFor();
  release();
  await (await oldResponse).finished();
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  assert.equal(await page.locator("#notice").textContent(), notice, "old table response changed the new lobby");
  const replacement = await open(page, "holdem-nl", "editor");
  assert.notEqual(replacement.id, room.id);
  results.scenarios.push({ name: "leave-during-action", oldRoomResponseIgnored: true });
}

async function privateRoom(browser, host) {
  let room = await open(host, "holdem-nl", "play", { seats: 3, humans: 2 });
  assert.equal(room.view.viewer, 0);
  const invite = await host.getByLabel("Seat 2 invite").inputValue();
  const otherSession = await browser.newContext({ viewport: desktop });
  try {
    const guest = await otherSession.newPage();
    recordPageErrors(guest);
    await guest.goto(invite);
    await guest.locator("#seats").getByText("You · Seat 2").waitFor();
    assert.equal(new URL(guest.url()).hash, "");
    assert.equal(await guest.locator("#seats .back").count(), 4);
    assert.equal(await guest.getByRole("button", { name: "Pause", exact: true }).count(), 0);
    await guest.reload();
    await guest.locator("#seats").getByText("You · Seat 2").waitFor();
    assert.equal(await guest.locator("#seats .back").count(), 4);
    for (let i = 0; i < 30 && room.view.phase !== "complete"; i++) {
      assert([0, 1].includes(room.view.actor), "server failed to advance the learned bot");
      const page = room.view.actor === 0 ? host : guest;
      room = await response(page, action(page, /^(Check|Call \d+)$/), roomPath);
      await renderedRoom(page, room);
    }
    assert.equal(room.view.phase, "complete");
    assert(room.view.events.some(e => e.kind === "action" && e.seat === 2));
    await host.locator("#stage").getByText("Hand complete").waitFor();
    const replay = await openReplay(host);
    assert.deepEqual(replay.view.settlement, room.view.settlement);
    const [download] = await Promise.all([host.waitForEvent("download"), host.getByRole("button", { name: "Export JSON" }).click()]);
    assert.equal(download.suggestedFilename(), "riverglass-hand.json");
    const exported = JSON.parse(await readFile(await download.path(), "utf8"));
    assert.deepEqual(exported.view.settlement, room.view.settlement);
    assert.deepEqual(Object.keys(exported).sort(), ["prefix", "steps", "view"]);
    results.scenarios.push({ name: "private-room", humans: 2, bots: 1, decisions: replay.steps, exportedReplay: true });
  } finally {
    await otherSession.close();
  }
}

async function main() {
  const browser = await chromium.launch({ executablePath: process.env.RIVERGLASS_CHROMIUM || undefined });
  try {
    results.browser = browser.version();
    const context = await browser.newContext({ viewport: desktop, locale: "en-US" });
    const page = await context.newPage();
    recordPageErrors(page);
    await page.goto(url);
    const picker = page.locator("#equity-game option");
    await picker.first().waitFor({ state: "attached" });
    const profiles = await picker.evaluateAll(options => options.map(option => option.value));
    assert.equal(profiles.length, 27);
    await profileMatrix(page, profiles);
    await leaveDuringAction(page);
    await manualAnalyzer(page);
    await privateRoom(browser, page);
    assert.deepEqual(errors, []);
    await writeFile(join(evidence, "browser-smoke.json"), JSON.stringify(results, null, 2) + "\n");
    console.log("Browser passed 54 profile/mode hands, 54 replays, 27 replay analyses and two human seats with a learned bot.");
    console.log("Browser also passed manual equity, keyboard side pots, mobile discard, cancellation and replay export.");
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
