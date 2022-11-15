export type Card = string;
export type Move = "fold" | "check" | "call" | "raise" | "discard";
export interface Action { move: Move; to?: number; indices?: number[] }
export interface Profile {
  id: string; name: string; family: "community" | "stud" | "draw"; limit: string;
  source: string; maxSeats: number; forced: string; initialCards: number;
  preflopBoard?: number; secondary?: string; lastStreet: number;
}
export interface Rotation { id: string; name: string; maxSeats: number; legs: string[]; handsPerLeg: number }
export interface Registry { profiles: Profile[]; rotations: Rotation[] }
export interface Legal {
  moves: Move[]; call: number; minTo: number; maxTo: number; altTo?: number;
  minDiscard?: number; maxDiscard?: number;
}
export interface Seat {
  stack: number; committed: number; round: number; folded: boolean; hole: Card[];
  holeCount: number; exposed: Card[]; drawCount: number[]; discarded?: Card[];
}
export interface Pot {
  amount: number; eligible: number[]; primaryWinners: number[]; splitWinners: number[]; awards: number[];
}
export interface EventRow {
  kind: string; seat: number; street: number; move?: Move; amount?: number;
  count?: number; cards?: Card[];
}
export interface Stakes { small: number; big: number; ante: number; bring: number }
export interface EditorPosition { stacks?: number[]; button?: number; stakes?: Stakes; actions?: Action[] }
export interface View {
  profile: Profile; phase: "betting" | "drawing" | "complete"; street: number; actor: number;
  viewer: number; button: number; pot: number; board: Card[]; seats: Seat[]; legal: Legal;
  events: EventRow[]; stakes: Stakes;
  settlement?: { pots: Pot[]; refund: number[]; paid: number[] };
}
export interface Replay {
  revision: string; seed: string; setup: { profile: string; stacks: number[]; button: number; deckPrefix?: Card[]; rulesRevision?: string };
  decisions: { seat: number; action: Action }[];
}
export interface Invitation { seat: number; token: string }
export interface Room {
  id: string; game: string; mode: "play" | "editor"; version: number; paused: boolean;
  view: View; humanSeats: number; handNumber: number; rotation: string[]; leg: number;
  legOffset: number; handsPerLeg: number; botPolicy: string;
  history: { number: number; profile: string; decisions: number }[];
  invites?: Invitation[]; editorRecord?: Replay;
  clock?: { seconds: number; remainingMillis: number }; lastTimeout?: { seat: number; action: Move };
}
export interface Interval { mean: number; low: number; high: number }
export interface Equity {
  exact: boolean; deals: number; attempts: number; policy: string; effectiveSampleSize: number;
  seats: { share: Interval; primaryShare: number; secondaryShare: number; scoop: number; quarter: number; tie: number }[];
}
export interface ActionEV {
  samples: number; continuation: string; belief: string; payoutRule?: string;
  actions: { action: Action; incrementalChips: Interval; versusFold?: Interval; payout?: Interval; payoutVsFold?: Interval }[];
}
