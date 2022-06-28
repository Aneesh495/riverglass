from collections import Counter
from itertools import combinations

RANKS = "23456789TJQKA"
SUITS = "cdhs"


def card_ok(card):
    return isinstance(card, str) and len(card) == 2 and card[0] in RANKS and card[1] in SUITS


def high_five(cards):
    counts = Counter(RANKS.index(card[0]) + 2 for card in cards)
    groups = sorted(((count, rank) for rank, count in counts.items()), reverse=True)
    ordered = tuple(sorted(counts, reverse=True))
    flush = len({card[1] for card in cards}) == 1
    straight = 0
    if len(ordered) == 5:
        if ordered[0] - ordered[-1] == 4:
            straight = ordered[0]
        elif ordered == (14, 5, 4, 3, 2):
            straight = 5
    shape = tuple(count for count, _ in groups)
    kickers = tuple(rank for _, rank in groups)
    if straight and flush:
        return (8, straight)
    if shape == (4, 1):
        return (7, *kickers)
    if shape == (3, 2):
        return (6, *kickers)
    if flush:
        return (5, *ordered)
    if straight:
        return (4, straight)
    return ({(3, 1, 1): 3, (2, 2, 1): 2, (2, 1, 1, 1): 1}.get(shape, 0), *kickers)


def low_five(cards):
    ranks = {1 if card[0] == "A" else RANKS.index(card[0]) + 2 for card in cards}
    return tuple(sorted(ranks, reverse=True)) if len(ranks) == 5 and max(ranks) <= 8 else ()


def omaha_hilo(hole, board):
    selections = [left + right for left in combinations(hole, 2) for right in combinations(board, 3)]
    low = [value for hand in selections if (value := low_five(hand))]
    return max(map(high_five, selections)), min(low, default=())


def payout(stock, winners, amount, button):
    order = sorted(winners, key=lambda seat: (seat - button - 1) % len(stock))
    for position, seat in enumerate(order):
        stock[seat] += amount // len(order) + int(position < amount % len(order))


def audit_side_pot(view, stacks):
    if view["profile"]["id"] != "omaha4-hilo-fl" or len(view["board"]) != 5:
        raise ValueError("split walkthrough has the wrong profile or board")
    seats = view["seats"]
    if len(seats) != 3 or any(seat["folded"] or len(seat["hole"]) != 4 for seat in seats):
        raise ValueError("wrong Omaha hole-card count or eligibility")
    board = view["board"]
    cards = board + [card for seat in seats for card in seat["hole"]]
    if any(not card_ok(card) for card in cards) or len(cards) != len(set(cards)):
        raise ValueError("invalid or duplicate cards")
    values = [omaha_hilo(seat["hole"], board) for seat in seats]
    committed = [seat["committed"] for seat in seats]
    if any(type(n) is not int or n < 0 or n > min(10_000, stack)
           for n, stack in zip(committed, stacks, strict=True)):
        raise ValueError("out-of-bounds split-pot contribution")
    expected = {"pots": [], "paid": [0] * 3, "refund": [0] * 3}
    for chip in range(1, max(committed) + 1):
        tier = [i for i, count in enumerate(committed) if count >= chip]
        if len(tier) == 1:
            expected["refund"][tier[0]] += 1
        elif expected["pots"] and expected["pots"][-1]["eligible"] == tier:
            expected["pots"][-1]["amount"] += len(tier)
        else:
            expected["pots"].append({"eligible": tier, "amount": len(tier), "awards": [0] * 3})
    for pot in expected["pots"]:
        eligible = pot["eligible"]
        best_high = max(values[i][0] for i in eligible)
        lows = [values[i][1] for i in eligible if values[i][1]]
        best_low = min(lows, default=())
        pot["primaryWinners"] = [i for i in eligible if values[i][0] == best_high]
        pot["splitWinners"] = [i for i in eligible if best_low and values[i][1] == best_low]
        low_total = pot["amount"] // 2 if pot["splitWinners"] else 0
        if low_total:
            payout(pot["awards"], pot["splitWinners"], low_total, view["button"])
        payout(pot["awards"], pot["primaryWinners"], pot["amount"] - low_total, view["button"])
        for i, chips in enumerate(pot["awards"]):
            expected["paid"][i] += chips
    if len(expected["pots"]) < 2 or any(not pot["splitWinners"] for pot in expected["pots"]):
        raise ValueError("walkthrough lacks a split main and side pot")
    saved = view["settlement"]
    if any(a["primaryWinners"] != b["primaryWinners"] or a["splitWinners"] != b["splitWinners"]
           for a, b in zip(saved["pots"], expected["pots"])):
        raise ValueError("incorrect Omaha high/low rankings")
    if expected != saved:
        raise ValueError("incorrect chip awards or side-pot partition")
    after = [before - spent + returned + won for before, spent, returned, won
             in zip(stacks, committed, expected["refund"], expected["paid"], strict=True)]
    if after != [s["stack"] for s in seats]:
        raise ValueError("chip stock changed across the side-pot hand")
