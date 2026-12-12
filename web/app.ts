import type { Action, ActionEV, EditorPosition, Equity, EventRow, Move, Registry, Replay, Room, View } from "./contracts.js";

function element<T extends HTMLElement = HTMLElement>(id: string): T {
  const result = document.getElementById(id);
  if (!result) throw new Error("Missing interface element " + id);
  return result as T;
}

function make<K extends keyof HTMLElementTagNameMap>(tag: K, text = "", className = ""): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}

function actionButton(label: string, callback: () => void, appearance = "quiet"): HTMLButtonElement {
  const node = make("button", label, appearance);
  node.type = "button";
  node.addEventListener("click", callback);
  return node;
}

interface Credential { id: string; token: string }
let room: Room | undefined;
let credential: Credential | undefined;
let registry: Registry | undefined;
let exportData: unknown;
let analysisReplay: Replay | undefined;
let activeRequest: AbortController | undefined;
let activeEV: AbortController | undefined;
let busy = false;
let receivedRoomAt = 0;
let noticeTimer: number | undefined;
let selected = new Set<number>();
const table = element<HTMLFormElement>("lobby");

function notice(message: string, error = false): void {
  const node = element("notice");
  node.textContent = message;
  node.hidden = false;
  node.dataset.error = String(error);
  window.clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => { node.hidden = true; }, error ? 11000 : 4900);
}

function failure(error: unknown): void {
  if (error instanceof DOMException && error.name === "AbortError") return;
  notice(error instanceof Error ? error.message : String(error), true);
}

async function request<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers = new Headers();
  if (body !== undefined) headers.set("Content-Type", "application/json");
  if (credential && path.startsWith("/api/rooms/" + credential.id)) {
    headers.set("Authorization", "Bearer " + credential.token);
  }
  const response = await fetch(path, { method: body === undefined ? "GET" : "POST", headers,
    body: body === undefined ? undefined : JSON.stringify(body), signal });
  const httpError = `Request failed (HTTP ${response.status})`;
  let value: unknown;
  try {
    value = await response.json();
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    throw new Error(response.ok ? "Unexpected response from the server" : httpError);
  }
  if (!response.ok) {
    const message = value && typeof value === "object" && "error" in value ? value.error : undefined;
    throw new Error(typeof message === "string" && message.trim() ? message : httpError);
  }
  return value as T;
}

function bindTab(id: string): void {
  for (const tab of ["table", "equity", "review"]) element(tab).hidden = tab !== id;
  for (const button of document.querySelectorAll<HTMLButtonElement>("[data-tab]")) {
    if (button.dataset.tab === id) button.setAttribute("aria-current", "page");
    else button.removeAttribute("aria-current");
  }
}

function pasteOptions(select: HTMLSelectElement, options: { id: string; name: string }[]): void {
  select.replaceChildren(...options.map(item => new Option(item.name, item.id)));
}

function setupFields(): void {
  const data = new FormData(table);
  const game = [...(registry?.profiles ?? []), ...(registry?.rotations ?? [])].find(entry => entry.id === data.get("game"));
  const seats = table.elements.namedItem("seats") as HTMLInputElement;
  const humans = table.elements.namedItem("humans") as HTMLInputElement;
  const editing = data.get("mode") === "editor";
  seats.max = String(game?.maxSeats ?? 10);
  seats.value = String(Math.min(Number(seats.value), Number(seats.max)));
  humans.max = editing ? "1" : seats.value;
  humans.value = String(Math.min(Number(humans.value), Number(humans.max)));
  humans.disabled = editing;
  element("play-clock").hidden = editing;
  element("editor-seed").hidden = !editing;
  element("editor-deck").hidden = !editing;
  element("editor-position").hidden = !editing;
  const button = table.elements.namedItem("positionButton") as HTMLInputElement;
  button.disabled = !editing;
  button.max = seats.value;
}

function deactivate(): void {
  if (element<HTMLSelectElement>("ev-position").value === "table") clearActionComparison();
  localStorage.removeItem("riverglass-room-v1");
  credential = undefined;
  room = undefined;
  selected.clear();
  table.hidden = false;
  element("room-controls").hidden = true;
  element("settlement").hidden = true;
  element("seats").replaceChildren();
  element("actions").replaceChildren();
  element("game-name").textContent = "Set up a game";
  element("game-detail").textContent = "Choose a variant and take a seat.";
  element("room-id").textContent = "";
  element("pot").textContent = "0";
  element("stage").textContent = "Waiting for a deal";
  renderClock();
  element("last-timeout").hidden = true;
  element("rotation").textContent = "";
  element("board").replaceChildren(...Array.from({ length: 5 }, () => card("", undefined, true)));
  element("history").replaceChildren(make("li", "No actions yet"));
  element("hand-select").replaceChildren();
}

function saveCredential(next: Credential): void {
  credential = next;
  localStorage.setItem("riverglass-room-v1", JSON.stringify(next));
}

function incomingCredential(): Credential | undefined {
  const value = new URLSearchParams(location.hash.slice(1));
  const id = value.get("room"), token = value.get("seat");
  if (id && token && /^[a-f0-9]{24}$/.test(id) && /^[a-f0-9]{48}$/.test(token)) {
    history.replaceState(null, "", location.pathname);
    return { id, token };
  }
  try {
    const local = JSON.parse(localStorage.getItem("riverglass-room-v1") ?? "null") as Credential | null;
    if (local && /^[a-f0-9]{24}$/.test(local.id) && /^[a-f0-9]{48}$/.test(local.token)) return local;
  } catch { localStorage.removeItem("riverglass-room-v1"); }
  return undefined;
}

function card(value: string, index?: number, placeholder = false): HTMLElement {
  const glyphs: Record<string, string> = { c: "♣", d: "♦", h: "♥", s: "♠" };
  const suitNames: Record<string, string> = { c: "clubs", d: "diamonds", h: "hearts", s: "spades" };
  if (!value) {
    const node = make("span", placeholder ? "•" : "◆", "card " + (placeholder ? "placeholder" : "back"));
    node.setAttribute("aria-label", placeholder ? "Undealt" : "Face down");
    return node;
  }
  const suit = value.at(-1) ?? "";
  const rank = value.slice(0, -1).replace("T", "10");
  const node = index === undefined ? make("span") : make("button");
  node.className = "card" + ("hd".includes(suit) ? " red" : "");
  node.append(make("span", rank), make("span", glyphs[suit] ?? suit));
  node.setAttribute("aria-label", rank + " of " + (suitNames[suit] ?? suit));
  if (node instanceof HTMLButtonElement && index !== undefined) {
    node.type = "button";
    node.setAttribute("aria-pressed", String(selected.has(index)));
    node.classList.toggle("selected", selected.has(index));
    node.addEventListener("click", () => {
      if (selected.has(index)) selected.delete(index);
      else if (selected.size < (room?.view.legal.maxDiscard ?? 0)) selected.add(index);
      node.classList.toggle("selected", selected.has(index));
      node.setAttribute("aria-pressed", String(selected.has(index)));
      renderActions();
    });
  }
  return node;
}

function street(v: View): string {
  if (v.phase === "complete") return "Hand complete";
  if (v.phase === "drawing") return v.profile.family === "community" ? "Choose one card to discard" : "Draw " + (v.street + 1);
  if (v.profile.family === "draw") return v.street ? "After draw " + v.street : "Before the first draw";
  if (v.profile.family === "stud") return "Street " + (v.street + v.profile.initialCards);
  return ["Preflop", "Flop", "Turn", "River"][v.street] ?? "Betting";
}

function eventText(e: EventRow): string {
  const seat = e.seat >= 0 ? "Seat " + (e.seat + 1) + " · " : "";
  if (e.kind === "action" && e.move === "discard") return seat + (e.count ? "drew " + e.count : "stood pat");
  if (e.kind === "action") return seat + e.move + (e.amount ? " " + e.amount : "");
  const label = e.kind.replaceAll("-", " ");
  return seat + label + (e.cards?.length ? " " + e.cards.join(" ") : e.amount ? " " + e.amount : "");
}

function moveLabel(action: Action): string {
  if (action.move === "discard") {
    const indices = action.indices ?? [];
    return indices.length ? "Discard cards " + indices.map(i => i + 1).join(", ") : "Stand pat";
  }
  return action.move[0].toUpperCase() + action.move.slice(1) + (action.to === undefined ? "" : " to " + action.to);
}

function renderSettlements(v: View, target: HTMLElement): void {
  target.replaceChildren(make("h2", "Pot awards"));
  if (!v.settlement) return;
  const seats = (numbers: number[]) => numbers.map(n => "Seat " + (n + 1)).join(", ");
  for (const [i, pot] of v.settlement.pots.entries()) {
    const low = pot.splitWinners?.length ? " · Second half " + seats(pot.splitWinners) : "";
    target.append(make("p", (i === 0 ? "Main" : "Side " + i) + " · " + pot.amount + " chips · " + seats(pot.primaryWinners) + low));
    target.append(make("p", "Eligible " + seats(pot.eligible) + " · Paid " + pot.awards.map((gain, j) => gain ? "S" + (j + 1) + " " + gain : "").filter(Boolean).join(", "), "muted"));
  }
  for (const [i, chips] of v.settlement.refund.entries()) {
    if (chips > 0) target.append(make("p", "Seat " + (i + 1) + " refunded " + chips));
  }
}

function renderClock(): void {
  const node = element("turn-clock");
  const clock = room?.clock;
  node.hidden = !clock;
  if (!clock) return;
  const elapsed = room?.paused ? 0 : performance.now() - receivedRoomAt;
  const seconds = Math.max(0, Math.ceil((clock.remainingMillis - elapsed) / 1000));
  const display = seconds > 0 ? seconds + " s left" : "Time expired";
  if (node.textContent !== display) node.textContent = display;
}

function renderTable(focus = false): void {
  if (!room) return;
  if (element<HTMLSelectElement>("ev-position").value === "table") clearActionComparison();
  const r = room, v = r.view;
  receivedRoomAt = performance.now();
  renderClock();
  const timeout = element("last-timeout");
  timeout.hidden = !r.lastTimeout;
  timeout.textContent = r.lastTimeout ? "Seat " + (r.lastTimeout.seat + 1) + " timed out · " + r.lastTimeout.action : "";
  element("game-name").textContent = v.profile.name;
  element("game-detail").textContent = (v.profile.secondary ? "Split pot · " : "") + v.profile.limit.replaceAll("-", " ") + " · Hand " + (r.handNumber + 1);
  element("room-id").textContent = r.mode === "editor" ? "Editor" : r.id.slice(0, 7);
  element("rotation").textContent = r.rotation.length ? "Leg " + (r.leg + 1) + " of " + r.rotation.length + " · Hand " + (r.legOffset + 1) + " / " + r.handsPerLeg : "";
  element("pot").textContent = String(v.pot);
  element("stage").textContent = (r.paused ? "Paused · " : "") + street(v) + (v.actor >= 0 ? " · Seat " + (v.actor + 1) + " to act" : "");
  element("board").replaceChildren(...v.board.map(value => card(value)));
  if (v.profile.family === "community" && v.board.length < 5) {
    element("board").append(...Array.from({ length: 5 - v.board.length }, () => card("", undefined, true)));
  }
  element("seats").replaceChildren(...v.seats.map((seat, i) => {
    const node = make("div", "", "seat" + (v.actor === i ? " actor" : "") + (seat.folded ? " folded" : ""));
    const top = make("div", "", "seat-top");
    top.append(make("strong", i === v.viewer ? "You · Seat " + (i + 1) : (i < r.humanSeats || r.mode === "editor" ? "Seat " : "Bot ") + (i + 1)),
      make("span", String(seat.stack) + (v.button === i ? " · D" : "")));
    const cards = make("div", "", "cards");
    for (let j = 0; j < seat.holeCount; j++) {
      const pick = v.actor === i && i === v.viewer && v.phase === "drawing" && !r.paused;
      cards.append(card(seat.hole[j] ?? "", pick ? j : undefined));
    }
    for (const value of seat.exposed) cards.append(card(value));
    const details = seat.folded ? "Folded" : seat.round ? seat.round + " this round" : seat.committed ? seat.committed + " committed" : "In hand";
    node.append(top, cards, make("p", details + (seat.drawCount.length ? " · Draw " + seat.drawCount.join("/") : "")));
    return node;
  }));
  element("history").replaceChildren(...v.events.slice().reverse().map(row => make("li", eventText(row))));
  if (!v.events.length) element("history").append(make("li", "No actions yet"));
  element("settlement").hidden = !v.settlement;
  if (v.settlement) renderSettlements(v, element("settlement"));
  table.hidden = true;
  renderControls();
  renderActions();
  renderReviewOptions();
  if (focus && v.viewer === v.actor) element("actions").querySelector<HTMLButtonElement>("button")?.focus();
}

function renderActions(): void {
  const area = element("actions");
  area.replaceChildren();
  if (!room) return;
  const v = room.view, l = v.legal;
  if (room.paused) { area.append(make("span", "Resume to continue.", "muted")); return; }
  if (!l.moves.length) {
    if (v.phase === "complete" && (v.viewer === 0 || room.mode === "editor")) {
      area.append(actionButton("Next hand", () => void mutate("next"), "primary"));
    } else {
      area.append(make("span", v.phase === "complete" ? "Waiting for the host" : "Waiting for seat " + (v.actor + 1), "muted"));
    }
    return;
  }
  for (const move of l.moves) {
    if (move === "discard") {
      const label = selected.size ? "Discard " + selected.size : "Stand pat";
      const button = actionButton(label, () => void mutate("act", { move, indices: [...selected].sort((a, b) => a - b) }), "primary");
      button.disabled = selected.size < (l.minDiscard ?? 0);
      area.append(button, make("span", "Select " + (l.minDiscard ?? 0) + "–" + l.maxDiscard + " cards", "muted"));
    } else if (move === "raise") {
      const label = v.seats[v.viewer].round === 0 && !l.call ? "Bet" : "Raise";
      if (l.minTo === l.maxTo || l.altTo) {
        for (const to of l.altTo ? [l.minTo, l.altTo] : [l.minTo]) area.append(actionButton(label + " to " + to, () => void mutate("act", { move, to }), "primary"));
      } else {
        const input = make("input");
        input.type = "number";
        input.min = String(l.minTo); input.max = String(l.maxTo); input.value = input.min;
        const sizing = make("label", label + " to · " + l.minTo + "–" + l.maxTo);
        sizing.append(input);
        area.append(sizing, actionButton(label, () => {
          if (input.reportValidity()) void mutate("act", { move, to: input.valueAsNumber });
        }, "primary"));
      }
    } else {
      const label = moveLabel({ move }) + (move === "call" ? " " + l.call : "");
      area.append(actionButton(label, () => void mutate("act", { move }), move === "fold" ? "quiet" : "primary"));
    }
  }
}

function renderControls(): void {
  if (!room) return;
  const r = room;
  const area = element("room-controls");
  area.hidden = false;
  area.replaceChildren(make("p", r.mode === "editor" ? "You control the acting seat." : r.botPolicy));
  if (r.view.viewer === 0 || r.mode === "editor") {
    area.append(actionButton(r.paused ? "Resume" : "Pause", () => void mutate(r.paused ? "resume" : "pause")));
  }
  for (const invite of r.invites ?? []) {
    if (invite.seat === 0) continue;
    const url = new URL(location.href);
    url.hash = new URLSearchParams({ room: r.id, seat: invite.token }).toString();
    const label = make("label", "Seat " + (invite.seat + 1) + " invite");
    const input = make("input");
    input.value = url.toString(); input.readOnly = true;
    input.addEventListener("focus", () => input.select());
    label.append(input);
    area.append(label);
  }
  if (r.editorRecord) {
    const editor = element<HTMLFormElement>("branch-form");
    (editor.elements.namedItem("record") as HTMLTextAreaElement).value = JSON.stringify(r.editorRecord, null, 2);
  }
}

async function mutate(command: string, action?: Action): Promise<void> {
  if (!room || busy) return;
  const target = room;
  busy = true;
  try {
    const next = await request<Room>("/api/rooms/" + target.id, { version: target.version, command, action: action ?? { move: "" } });
    if (room?.id !== target.id) return;
    selected = new Set();
    next.invites = room.invites;
    room = next;
    renderTable(true);
  } catch (error) {
    if (room?.id === target.id) failure(error);
  }
  finally { busy = false; }
}

async function poll(): Promise<void> {
  if (!credential || busy || !room || room.humanSeats === 1 && !room.clock) return;
  try {
    const next = await request<Room>("/api/rooms/" + credential.id);
    if (!busy && room && next.id === room.id && next.version > room.version) {
      next.invites = room.invites;
      room = next;
      selected.clear();
      renderTable();
    }
  } catch { return; }
}

function renderReviewOptions(): void {
  if (!room) return;
  const options = room.history.map(x => ({ id: String(x.number), name: "Hand " + (x.number + 1) + " · " + x.profile }));
  if (room.view.phase === "complete") options.push({ id: String(room.handNumber), name: "Hand " + (room.handNumber + 1) + " · " + room.view.profile.name });
  const select = element<HTMLSelectElement>("hand-select");
  const prior = select.value;
  pasteOptions(select, options);
  select.value = options.some(x => x.id === prior) ? prior : (options.at(-1)?.id ?? "");
}

function renderReplay(v: View, extra: string): void {
  const target = element("replay-result");
  target.replaceChildren(make("p", v.profile.name + " · " + street(v) + " · " + extra));
  const board = make("div", "", "cards");
  board.append(...v.board.map(value => card(value)));
  target.append(board);
  for (const [i, seat] of v.seats.entries()) {
    target.append(make("p", "Seat " + (i + 1) + " · " + seat.stack + " chips" + (seat.exposed.length ? " · Exposed " + seat.exposed.join(" ") : "")
      + (seat.hole.length ? " · View " + seat.hole.join(" ") : "")));
  }
  if (v.legal.moves.length) target.append(make("p", "Legal " + v.legal.moves.join(", "), "muted"));
  if (v.settlement) {
    const settlement = make("div");
    renderSettlements(v, settlement);
    target.append(settlement);
  }
  const history = make("ol");
  history.append(...v.events.map(event => make("li", eventText(event))));
  target.append(history);
  element<HTMLButtonElement>("export-review").disabled = false;
}

function cards(value: string): string[] {
  return value.trim().split(/[ ,]+/).filter(Boolean);
}

function pct(value: number): string { return (value * 100).toFixed(1) + "%"; }

function numbers(value: string, field: string): number[] {
  return cards(value).map(token => {
    const result = Number(token);
    if (!/^\d+$/.test(token) || !Number.isSafeInteger(result)) throw new Error(field + " requires whole numbers");
    return result;
  });
}

function editorPosition(data: FormData): EditorPosition | undefined {
  const stacks = numbers(String(data.get("positionStacks") ?? ""), "Starting stacks");
  const button = String(data.get("positionButton") ?? "");
  const stakes = numbers(String(data.get("positionStakes") ?? ""), "Custom stakes");
  if (stakes.length && stakes.length !== 4) throw new Error("Enter four numbers for custom stakes");
  const actions = String(data.get("positionActions") ?? "").split(/\r?\n/).map(x => x.trim()).filter(Boolean)
    .map((row, i): Action => {
      const [move, ...args] = cards(row.toLowerCase());
      if (!args.length && (move === "call" || move === "fold" || move === "check")) return { move };
      if (move === "raise" && args.length === 1) return { move, to: numbers(args[0], "Raise amount")[0] };
      if (move === "discard") {
        return { move, indices: numbers(args.join(" "), "Discard positions").map(n => n - 1) };
      }
      throw new Error("Read decision " + (i + 1) + " as fold, check, call, raise, or discard");
    });
  if (!stacks.length && !button && !stakes.length && !actions.length) return undefined;
  return {
    stacks: stacks.length ? stacks : undefined,
    button: button ? Number(button) - 1 : undefined,
    stakes: stakes.length ? { small: stakes[0], big: stakes[1], ante: stakes[2], bring: stakes[3] } : undefined,
    actions: actions.length ? actions : undefined,
  };
}

table.addEventListener("change", setupFields);
table.addEventListener("submit", async event => {
  event.preventDefault();
  if (busy) return;
  busy = true;
  const data = new FormData(table);
  const mode = String(data.get("mode"));
  try {
    const position = mode === "editor" ? editorPosition(data) : undefined;
    const created = await request<Room>("/api/rooms", { game: String(data.get("game")), mode,
      seats: Number(data.get("seats")), humans: mode === "editor" ? 1 : Number(data.get("humans")),
      stack: Number(data.get("stack")), turnSeconds: mode === "play" ? Number(data.get("turnSeconds")) : 0, seed: mode === "editor" ? String(data.get("seed") || "0") : "0",
      position, deckPrefix: mode === "editor" && data.get("deckPrefix") ? cards(String(data.get("deckPrefix"))) : undefined });
    const host = created.invites?.find(invite => invite.seat === 0);
    if (!host) throw new Error("Table opened without a host credential");
    saveCredential({ id: created.id, token: host.token });
    room = created;
    renderTable(true);
  } catch (error) { failure(error); }
  finally { busy = false; }
});

element("new-table").addEventListener("click", () => {
  deactivate();
  element<HTMLSelectElement>("game").focus();
});

for (const nav of document.querySelectorAll<HTMLButtonElement>("[data-tab]")) {
  nav.addEventListener("click", () => bindTab(nav.dataset.tab ?? "table"));
}
element("open-review").addEventListener("click", () => bindTab("review"));

element<HTMLFormElement>("equity-form").addEventListener("submit", async event => {
  event.preventDefault();
  activeRequest?.abort();
  const controller = new AbortController();
  activeRequest = controller;
  const data = new FormData(event.currentTarget as HTMLFormElement);
  const exposed = String(data.get("exposed")).split("\n");
  const ranges = String(data.get("ranges")).trim().split("\n").map((row, i) => ({
    exposed: cards(exposed[i] ?? ""),
    range: row.split(";").filter(x => x.trim()).map(value => {
      const [hand, weight] = value.split("@");
      return { cards: cards(hand), weight: weight === undefined ? 1 : Number(weight) };
    })
  }));
  const scenario = { profile: data.get("profile"), seats: ranges, dead: cards(String(data.get("dead"))),
    board: cards(String(data.get("board"))), drawsRemaining: Number(data.get("draws")), sharedRiver: data.has("shared") };
  const target = element("equity-result");
  element("cancel-equity").hidden = false;
  target.replaceChildren(make("p", "Calculating…"));
  try {
    const samples = data.get("method") === "exact" ? 0 : Number(data.get("samples"));
    const r = await request<Equity>("/api/equity", { scenario, options: { samples, budget: Math.max(250000, 10 * samples), seed: "539" } }, controller.signal);
    if (activeRequest !== controller) return;
    target.replaceChildren(make("p", (r.exact ? "Exact" : "Sampled") + " · " + r.deals.toLocaleString() + " deals"));
    target.append(make("p", r.policy + " · " + r.attempts.toLocaleString() + " attempts", "muted"));
    const metrics = make("div", "", "metrics");
    for (const [i, seat] of r.seats.entries()) {
      const panel = make("div", "", "metric");
      const share = seat.share;
      panel.append(make("strong", "Seat " + (i + 1) + " · " + pct(share.mean)));
      const meter = make("meter");
      meter.value = share.mean; meter.max = 1; meter.setAttribute("aria-label", "Seat " + (i + 1) + " share");
      panel.append(meter, make("p", "Primary " + pct(seat.primaryShare) + " · Second " + pct(seat.secondaryShare)
        + " · Tied " + pct(seat.tie) + " · Scoop " + pct(seat.scoop) + " · Quarter " + pct(seat.quarter)));
      if (!r.exact) panel.append(make("p", "95% interval " + pct(share.low) + " to " + pct(share.high)));
      metrics.append(panel);
    }
    target.append(metrics);
  } catch (error) {
    if (activeRequest === controller) target.replaceChildren(make("p", controller.signal.aborted ? "Calculation canceled." : String((error as Error).message), "muted"));
  } finally {
    if (activeRequest === controller) {
      activeRequest = undefined;
      element("cancel-equity").hidden = true;
    }
  }
});

element("cancel-equity").addEventListener("click", () => activeRequest?.abort());
function clearActionComparison(): void {
  activeEV?.abort();
  activeEV = undefined;
  element("cancel-ev").hidden = true;
  element("ev-result").replaceChildren();
}

function prepareReplayAnalysis(replay?: Replay): void {
  const position = element<HTMLSelectElement>("ev-position");
  if (position.value === "replay" && analysisReplay !== replay) clearActionComparison();
  analysisReplay = replay;
  position.options[1].disabled = !replay;
  if (!replay && position.value === "replay") position.value = "table";
  element("analyze-replay").hidden = !replay;
}

element("analyze-replay").addEventListener("click", () => {
  if (!analysisReplay) return;
  bindTab("equity");
  const position = element<HTMLSelectElement>("ev-position");
  if (position.value !== "replay") clearActionComparison();
  position.value = "replay";
  position.focus();
});

element("ev-position").addEventListener("change", clearActionComparison);
element("cancel-ev").addEventListener("click", () => activeEV?.abort());
element<HTMLFormElement>("ev-form").addEventListener("submit", async event => {
  event.preventDefault();
  const target = element("ev-result");
  clearActionComparison();
  const fields = new FormData(event.currentTarget as HTMLFormElement);
  const fromReplay = fields.get("position") === "replay";
  if (fromReplay ? !analysisReplay : !room) {
    target.replaceChildren(make("p", fromReplay ? "Open an editor position first." : "Open a table and choose an acting seat."));
    return;
  }
  const rawPrizes = String(fields.get("prizes") || "").trim();
  const prizes = rawPrizes ? rawPrizes.split(/[\s,]+/).map(Number) : [];
  if (prizes.some(p => !Number.isFinite(p) || p < 0)) {
    target.replaceChildren(make("p", "Enter finite, nonnegative prizes, largest first."));
    return;
  }
  const extraActions: Action[] = [];
  const amount = fields.get("raiseTo");
  if (amount) extraActions.push({ move: "raise", to: Number(amount) });
  const discard = String(fields.get("discardPositions") ?? "").trim();
  if (discard) {
    try {
      const indices = numbers(discard, "Extra draw choice").map(n => n - 1).sort((a, b) => a - b);
      extraActions.push({ move: "discard", indices });
    } catch (error) {
      target.replaceChildren(make("p", (error as Error).message, "muted"));
      return;
    }
  }
  const controller = new AbortController();
  activeEV = controller;
  const options = { samples: Number(fields.get("samples")), seed: "71031", style: fields.get("style"), actions: [], prizes, extraActions };
  const replay = fromReplay ? analysisReplay : undefined;
  const liveId = room?.id;
  const liveVersion = room?.version;
  element("cancel-ev").hidden = false;
  target.replaceChildren(make("p", "Comparing…"));
  try {
    const result = replay
      ? await request<ActionEV>("/api/replay/ev", { replay, prefix: replay.decisions.length, options }, controller.signal)
      : await request<ActionEV>("/api/rooms/" + liveId + "/ev", options, controller.signal);
    if (activeEV !== controller) return;
    if (replay ? analysisReplay !== replay : room?.id !== liveId || room?.version !== liveVersion) {
      target.replaceChildren(make("p", "Position changed during analysis. Run the comparison again.", "muted"));
      return;
    }
    target.replaceChildren(make("p", result.samples + " paired samples · " + result.continuation),
      make("p", result.belief, "muted"));
    if (result.payoutRule) target.append(make("p", result.payoutRule, "muted"));
    for (const value of result.actions) {
      const row = make("div", "", "metric");
      const iv = value.incrementalChips;
      row.append(make("strong", moveLabel(value.action) + " · " + iv.mean.toFixed(2) + " chips"),
        make("p", "Interval " + iv.low.toFixed(2) + " to " + iv.high.toFixed(2) + " chips"));
      if (value.versusFold) row.append(make("p", "Compared with fold " + value.versusFold.mean.toFixed(2) + " chips"));
      if (value.payout) {
        const p = value.payout;
        row.append(make("p", "Expected prize " + p.mean.toFixed(2) + " · interval " +
          p.low.toFixed(2) + " to " + p.high.toFixed(2)));
      }
      if (value.payoutVsFold) {
        row.append(make("p", "Prize change vs. fold " + value.payoutVsFold.mean.toFixed(2)));
      }
      target.append(row);
    }
  } catch (error) {
    if (activeEV === controller) {
      const reason = controller.signal.aborted ? "Comparison canceled." : (error as Error).message;
      target.replaceChildren(make("p", reason, "muted"));
    }
  } finally {
    if (activeEV === controller) {
      activeEV = undefined;
      element("cancel-ev").hidden = true;
    }
  }
});

element<HTMLFormElement>("history-form").addEventListener("submit", async event => {
  event.preventDefault();
  const body = new FormData(event.currentTarget as HTMLFormElement);
  if (!room || body.get("hand") === null) { notice("Complete a hand to view its replay.", true); return; }
  const hand = String(body.get("hand")), prefix = String(body.get("prefix") ?? "");
  try {
    const result = await request<{ view: View; steps: number; prefix: number }>("/api/rooms/" + room.id + "/history/" + hand + (prefix ? "?prefix=" + encodeURIComponent(prefix) : ""));
    exportData = result;
    prepareReplayAnalysis();
    renderReplay(result.view, result.prefix + " of " + result.steps + " decisions");
  } catch (error) { failure(error); }
});

element<HTMLFormElement>("branch-form").addEventListener("submit", async event => {
  event.preventDefault();
  const body = new FormData(event.currentTarget as HTMLFormElement);
  try {
    const replay = JSON.parse(String(body.get("record"))) as Replay;
    const action = String(body.get("branch")).trim();
    const result = await request<{ view: View; replay: Replay }>("/api/replay", {
      replay, prefix: Number(body.get("prefix")), branch: action ? JSON.parse(action) : undefined });
    exportData = result.replay;
    prepareReplayAnalysis(result.view.actor >= 0 ? result.replay : undefined);
    renderReplay(result.view, result.replay.decisions.length + " decisions");
  } catch (error) { failure(error); }
});

element("export-review").addEventListener("click", () => {
  if (exportData === undefined) return;
  const url = URL.createObjectURL(new Blob([JSON.stringify(exportData, null, 2)], { type: "application/json" }));
  const a = make("a");
  a.href = url; a.download = "riverglass-hand.json";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
});

async function start(): Promise<void> {
  deactivateVisuals();
  registry = await request<Registry>("/api/registry");
  pasteOptions(element("game"), [...registry.profiles, ...registry.rotations]);
  pasteOptions(element("equity-game"), registry.profiles);
  setupFields();
  const previous = incomingCredential();
  if (previous) {
    saveCredential(previous);
    try {
      room = await request<Room>("/api/rooms/" + previous.id);
      renderTable();
    } catch (error) { deactivate(); failure(error); }
  }
  window.setInterval(() => void poll(), 1800);
  window.setInterval(renderClock, 250);
}

function deactivateVisuals(): void {
  element("board").replaceChildren(...Array.from({ length: 5 }, () => card("", undefined, true)));
  element("history").replaceChildren(make("li", "No actions yet"));
}
void start().catch(failure);
