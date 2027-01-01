/* eslint-disable */
/*
 * ---------------------------------------------------------------
 * ## THIS FILE WAS GENERATED FROM JSON SCHEMAS                  ##
 * ## DO NOT MODIFY BY HAND — edit shared/schemas/*.json instead ##
 * ---------------------------------------------------------------
 */

import { z } from './zod'

// ---- Shared types (defs/) -------------------------------------------------

export const achievementDefinitionSchema = z.object({ "key": z.string().min(1), "name_key": z.string().min(1), "description_key": z.string().optional(), "game_id": z.string(), "type": z.enum(["flat","tiered"]), "tiers": z.array(z.object({ "threshold": z.number().int().gte(1), "name_key": z.string().min(1), "description_key": z.string().min(1) })).min(1) })
export type AchievementDefinition = z.infer<typeof achievementDefinitionSchema>

export const allowedEmailSchema = z.object({ "email": z.string(), "role": z.enum(["player","manager","owner"]), "note": z.string().optional(), "invited_by": z.string().optional(), "expires_at": z.string().datetime({ offset: true }).optional(), "created_at": z.string().datetime({ offset: true }) })
export type AllowedEmail = z.infer<typeof allowedEmailSchema>

export const auditLogSchema = z.object({ "id": z.string(), "actor_id": z.string(), "action": z.string(), "target_type": z.string(), "target_id": z.string(), "reason": z.string().describe("The admin's stated reason: required for bans, unbans, role changes and session force-closes, the resolution note of a report review. Absent for actions that take none.").optional(), "details": z.record(z.string(), z.any()).optional(), "service": z.enum(["user-service","game-server","chat-service"]), "created_at": z.string().datetime({ offset: true }), "last_page_read_at": z.string().datetime({ offset: true }).describe("dm_read only: the latest page the owner read in this access, when more than one page was read. created_at is the first page.").optional() })
export type AuditLog = z.infer<typeof auditLogSchema>

export const avatarSpecSchema = z.object({ "version": z.literal(1), "style": z.literal("lorelei"), "options": z.object({ "head": z.enum(["variant01","variant02","variant03","variant04"]), "hair": z.enum(["variant01","variant02","variant03","variant04","variant05","variant06","variant07","variant08","variant09","variant10","variant11","variant12","variant13","variant14","variant15","variant16","variant17","variant18","variant19","variant20","variant21","variant22","variant23","variant24","variant25","variant26","variant27","variant28","variant29","variant30","variant31","variant32","variant33","variant34","variant35","variant36","variant37","variant38","variant39","variant40","variant41","variant42","variant43","variant44","variant45","variant46","variant47","variant48"]), "hairColor": z.enum(["000000","2c1b18","4a312c","724133","a55728","b58143","d6b370","e8e1e1","c93305","ec6a8f","5b7fd6","5aa36b"]), "eyes": z.enum(["variant01","variant02","variant03","variant04","variant05","variant06","variant07","variant08","variant09","variant10","variant11","variant12","variant13","variant14","variant15","variant16","variant17","variant18","variant19","variant20","variant21","variant22","variant23","variant24"]), "eyebrows": z.enum(["variant01","variant02","variant03","variant04","variant05","variant06","variant07","variant08","variant09","variant10","variant11","variant12","variant13"]), "mouth": z.enum(["happy01","happy02","happy03","happy04","happy05","happy06","happy07","happy08","happy09","happy10","happy11","happy12","happy13","happy14","happy15","happy16","happy17","happy18","sad01","sad02","sad03","sad04","sad05","sad06","sad07","sad08","sad09"]), "nose": z.enum(["variant01","variant02","variant03","variant04","variant05","variant06"]), "skinColor": z.enum(["ffffff","fde7d6","f8d2b4","efbf98","d9a066","b5794a","8d5524","5f3920"]), "freckles": z.enum(["none","variant01"]), "beard": z.enum(["none","variant01","variant02"]), "glasses": z.enum(["none","variant01","variant02","variant03","variant04","variant05"]), "glassesColor": z.enum(["000000","5a3e2b","b58143","c0c0c0","c93305","5b7fd6","5aa36b","8e5bd6"]), "earrings": z.enum(["none","variant01","variant02","variant03"]), "earringsColor": z.enum(["000000","5a3e2b","b58143","c0c0c0","c93305","5b7fd6","5aa36b","8e5bd6"]), "hairAccessories": z.enum(["none","flowers"]), "hairAccessoriesColor": z.enum(["000000","5a3e2b","b58143","c0c0c0","c93305","5b7fd6","5aa36b","8e5bd6"]), "backgroundColor": z.enum(["transparent","f3e3c3","f6d3c5","dfe8d0","d3e2f2","e6daf2","f2e6a8","d9d9d9"]) }).strict() }).strict().describe("Versioned avatar spec, rendered client-side as SVG with the DiceBear Lorelei style. Every option is an enum, so no free-form string reaches the renderer. Optional parts use \"none\". Colors are 6-digit hex without \"#\".")
export type AvatarSpec = z.infer<typeof avatarSpecSchema>

export const banSchema = z.object({ "id": z.string(), "player_id": z.string(), "banned_by": z.string(), "reason": z.string().optional(), "expires_at": z.string().datetime({ offset: true }).optional(), "lifted_at": z.string().datetime({ offset: true }).optional(), "lifted_by": z.string().optional(), "created_at": z.string().datetime({ offset: true }) })
export type Ban = z.infer<typeof banSchema>

export const bannerColorSchema = z.enum(["interactive","interactive-dim","success","danger","warning","card-back","sheet-tint-blue","sheet-tint-green"]).describe("Profile banner color, named after a theme palette token (--color-<value>) so it follows the active theme.")
export type BannerColor = z.infer<typeof bannerColorSchema>

export const borderwatchStateSchema = z.object({ "players": z.array(z.string()), "mode": z.enum(["base","orders"]), "hand_limit": z.number().int().gte(6).lte(7), "phase": z.enum(["claim","draw","scout_draw","scout_return","game_over"]).describe("Step of the current player's turn: claim (start of turn: claim, then play or pass), draw (pick a deck), scout_draw, scout_return."), "turn": z.number().int().gte(1), "seq": z.number().int().gte(0).optional(), "posts": z.array(z.object({ "owner": z.string().describe("Player who secured the post; empty while contested."), "blizzard": z.boolean(), "trench": z.boolean(), "capacity": z.number().int().gte(3).lte(4), "sides": z.record(z.string(), z.object({ "cards": z.array(z.string()).describe("Cards on this side in play order: troop ids like CRIMSON_5 or wild order ids."), "filled_at": z.number().int().gte(0).describe("Play sequence number when the side became full; 0 while not full. Lower wins full ties."), "complete": z.boolean(), "formation": z.object({ "tier": z.enum(["","sum","run","color","same_value","color_run"]).describe("Best formation tier the side can still reach from public cards (its actual tier once complete). Empty when no completion exists."), "sum": z.number().int().gte(0) }) })).describe("Each player's side, keyed by player id."), "claimable_by": z.string().describe("Player who may claim this post right now (server-computed from public information); empty if nobody.") })).min(9).max(9).describe("Border Posts 1 to 9 in order; payloads use 0-based indices."), "hands": z.record(z.string(), z.array(z.string())).describe("Card ids per player. Only the viewer's own hand is filled; other hands are empty arrays."), "hand_counts": z.record(z.string(), z.number().int().gte(0)), "hand_orders": z.record(z.string(), z.number().int().gte(0)).describe("Order cards in each hand. Public: every draw names its deck."), "decks": z.object({ "troop": z.array(z.string()), "order": z.array(z.string()) }).describe("Always empty for clients; use troop_count and order_count.").optional(), "troop_count": z.number().int().gte(0), "order_count": z.number().int().gte(0), "discard": z.array(z.string()).describe("Face-up discard pile, oldest first."), "orders_played": z.record(z.string(), z.number().int().gte(0)), "champion_played": z.record(z.string(), z.boolean()), "scout_left": z.number().int().gte(0).describe("Scout Report draws still to take."), "scout_drawn": z.array(z.string()).describe("Cards the current player drew with a Scout Report this turn; empty for everyone else."), "known_top": z.record(z.string(), z.object({ "troop": z.array(z.string()), "order": z.array(z.string()) })).describe("Deck tops the viewer put back with a Scout Report, top first. Empty for other players."), "passes": z.number().int().gte(0).optional(), "last_action": z.union([z.null(), z.object({ "player_id": z.string(), "action": z.enum(["claim","play","pass","draw","scout_draw","scout_return","timeout"]), "card": z.string().optional(), "post": z.number().int().optional(), "target": z.string().optional(), "to_post": z.number().int().describe("-1 when Redeploy discarded the card.").optional(), "deck": z.enum(["troop","order"]).optional(), "decks": z.array(z.enum(["troop","order"])).describe("Decks that received the cards a Scout Report put back.").optional(), "penalty": z.string().optional() })]).optional(), "winner_id": z.string().describe("Empty while playing, and after a drawn stalemate."), "win_reason": z.enum(["","line","majority","stalemate","forfeit"]) }).describe("Filtered view of Borderwatch engine state sent to clients. The opponent's hand, both deck orders, the opponent's Scout Report draws and deck knowledge are server-filtered; counts stay visible.")
export type BorderwatchState = z.infer<typeof borderwatchStateSchema>

export const botProfileSchema = z.object({ "name": z.string(), "iterations": z.number().int(), "determinizations": z.number().int(), "exploration_c": z.number(), "aggressiveness": z.number(), "risk_aversion": z.number(), "max_think_ms": z.number().int().gte(1).describe("Cap on one search, in milliseconds. A UX limit: strength comes from iterations and determinizations.").optional(), "strength": z.record(z.string(), z.object({ "rating": z.number(), "low": z.number(), "high": z.number() }).describe("Rating on an Elo-like scale with the random-move bot at 0, and its 95% interval.")).describe("Measured strength per game ID, from the latest committed bot benchmark. Games the profile was not measured in are absent.").optional() })
export type BotProfile = z.infer<typeof botProfileSchema>

export const bureaucracyStateSchema = z.object({ "players": z.array(z.string()).describe("Players still in the game, in seat order."), "withdrawn": z.array(z.string()).describe("Players who left, in the order they left."), "phase": z.enum(["offer","respond","pass_on","over"]), "hands": z.record(z.string(), z.array(z.object({ "id": z.number().int().gte(0).lte(63), "type": z.enum(["tax_audit","zoning_citation","noise_complaint","health_violation","subpoena","permit_freeze","bribery_probe","asset_seizure"]) }))), "hand_counts": z.record(z.string(), z.number().int().gte(0)), "trays": z.record(z.string(), z.array(z.object({ "id": z.number().int().gte(0).lte(63), "type": z.enum(["tax_audit","zoning_citation","noise_complaint","health_violation","subpoena","permit_freeze","bribery_probe","asset_seizure"]) }))).describe("Each player's Liability Tray, face up, oldest first."), "removed": z.array(z.object({ "id": z.number().int().gte(0).lte(63), "type": z.enum(["tax_audit","zoning_citation","noise_complaint","health_violation","subpoena","permit_freeze","bribery_probe","asset_seizure"]) })).describe("Always empty for clients."), "removed_count": z.number().int().gte(0).describe("Cards out of play unseen: the 2-player removal and the hands of players who left."), "round": z.union([z.null(), z.object({ "number": z.number().int().gte(1), "starter": z.string(), "sender": z.string().describe("Who passed the card to the receiver; takes it on a correct verdict."), "receiver": z.string(), "declared": z.string(), "card": z.union([z.null(), z.object({ "id": z.number().int().gte(0).lte(63), "type": z.enum(["tax_audit","zoning_citation","noise_complaint","health_violation","subpoena","permit_freeze","bribery_probe","asset_seizure"]) })]).describe("The card in play, only for the players in seen_by."), "involved": z.array(z.string()), "seen_by": z.array(z.string()), "chain": z.array(z.object({ "from": z.string(), "to": z.string(), "declared": z.string() })) }).describe("The round in progress.")]), "last_round": z.union([z.null(), z.object({ "number": z.number().int(), "card": z.object({ "id": z.number().int().gte(0).lte(63), "type": z.enum(["tax_audit","zoning_citation","noise_complaint","health_violation","subpoena","permit_freeze","bribery_probe","asset_seizure"]) }), "declared": z.string(), "sender": z.string(), "judge": z.string(), "verdict": z.enum(["true","false"]), "correct": z.boolean(), "taker": z.string(), "chain": z.array(z.object({ "from": z.string(), "to": z.string(), "declared": z.string() })) }).describe("How the last round ended; its card was revealed.")]), "rounds_played": z.number().int().gte(0), "loser_id": z.string().describe("The one loser; empty until the game ends, and when it ends with one player left."), "winner_id": z.string().describe("Set only when a single player is left besides the loser, or alone."), "end_reason": z.enum(["","sanction","empty_hand","last_player"]), "sanction_type": z.string().describe("The type of the four cards that ended the game; empty otherwise.") }).describe("Filtered view of Bureaucracy engine state sent to clients. Every hand but the viewer's is empty (hand_counts keeps the sizes), removed is always empty (removed_count keeps the size), and round.card is null unless the viewer chose the card or looked at it.")
export type BureaucracyState = z.infer<typeof bureaucracyStateSchema>

export const centralyardStateSchema = z.object({ "players": z.array(z.string()), "mode": z.enum(["standard","quick"]), "seals_to_win": z.number().int().gte(1), "seals": z.record(z.string(), z.number().int().gte(0)), "round": z.number().int().gte(1), "phase": z.enum(["playing","game_over"]), "round_starter": z.string(), "round_turns": z.number().int().gte(0).describe("Turns played in the current round; 0 right after a round is dealt.").optional(), "no_progress_turns": z.number().int().gte(0).describe("Consecutive turns, by either player, with no Supply Deck draw and no sale. The 20th such turn ends the round (reason no_progress) and the next round starts at 0.").optional(), "hands": z.record(z.string(), z.array(z.string())).describe("Card names per player. Only the viewer's own hand is filled; other hands are empty arrays."), "hand_counts": z.record(z.string(), z.number().int().gte(0)), "favors": z.record(z.string(), z.number().int().gte(0)).describe("UTIL_GUARD cards in each player's face-up bribed guards zone."), "market": z.array(z.string()).describe("The 5 market slots in order. An empty string marks a slot the deck could not refill."), "deck": z.array(z.string()).describe("Always empty for clients; use deck_count.").optional(), "deck_count": z.number().int().gte(0), "discard": z.array(z.string()), "goods_tokens": z.record(z.string(), z.array(z.number().int())).describe("Remaining Goods Token values per goods type, top of the stack first."), "bonus_stacks": z.record(z.string(), z.array(z.number().int())).describe("Always empty arrays for clients; use bonus_counts.").optional(), "bonus_counts": z.record(z.string(), z.number().int().gte(0)), "earned": z.record(z.string(), z.object({ "goods": z.array(z.object({ "good": z.string(), "value": z.number().int() })), "bonus": z.array(z.object({ "tier": z.string(), "value": z.union([z.number().int(), z.null()]) })) })).describe("Tokens each player earned this round. Bonus values are null until the match is over; finished rounds are revealed in last_round."), "known_cards": z.record(z.string(), z.array(z.string())).describe("Cards each player is publicly known to hold: taken from the Market and not yet sold or given back."), "last_action": z.union([z.null(), z.object({ "player_id": z.string(), "action": z.enum(["take_good","exchange","take_guards","sell","timeout"]), "slots": z.array(z.number().int()).optional(), "taken": z.array(z.string()).optional(), "given": z.array(z.string()).optional(), "good": z.string().optional(), "count": z.number().int().optional(), "tokens": z.array(z.number().int()).optional(), "bonus_tier": z.string().optional(), "refilled": z.array(z.number().int()).optional(), "penalty": z.string().optional() })]).optional(), "last_round": z.union([z.null(), z.object({ "round": z.number().int(), "winner_id": z.string().describe("Empty when the round stayed tied after both tie-breakers."), "decided_by": z.enum(["points","bonus_tokens","goods_tokens","tie"]), "reason": z.enum(["stacks_empty","deck_exhausted","no_progress"]), "yard_control_holder": z.string(), "scores": z.record(z.string(), z.object({ "goods": z.number().int(), "bonus": z.number().int(), "yard_control": z.number().int(), "total": z.number().int(), "goods_tokens": z.number().int(), "bonus_tokens": z.number().int(), "favors": z.number().int() })), "earned": z.record(z.string(), z.object({ "goods": z.array(z.object({ "good": z.string(), "value": z.number().int() })), "bonus": z.array(z.object({ "tier": z.string(), "value": z.union([z.number().int(), z.null()]) })) })), "seals": z.record(z.string(), z.number().int()) }).describe("Summary of the most recently finished round, with every Bonus Token revealed.")]), "rounds": z.array(z.record(z.string(), z.any())).optional(), "winner_id": z.string(), "forfeit": z.string().optional() }).describe("Filtered view of Central Yard engine state sent to clients. The opponent's hand, the deck order and unrevealed Bonus Token values are server-filtered; counts stay visible.")
export type CentralyardState = z.infer<typeof centralyardStateSchema>

export const containmentprotocolStateSchema = z.object({ "players": z.array(z.string()), "variant": z.enum(["base","advanced"]), "colors": z.array(z.enum(["RED","BLUE","GREEN","YELLOW","WHITE","MULTI"])).describe("Cable colors in play, in stack order."), "hands": z.record(z.string(), z.array(z.object({ "id": z.number().int().gte(0), "color": z.string().describe("Empty when the viewer cannot see the card."), "value": z.number().int().gte(0).lte(5).describe("0 when the viewer cannot see the card."), "knowledge": z.object({ "colors": z.array(z.string()).describe("Colors still possible."), "values": z.array(z.number().int()).describe("Values still possible."), "color_clues": z.array(z.string()).describe("Colors named by clues that pointed at the card."), "value_clue": z.number().int().gte(0).lte(5).describe("Value named by a clue that pointed at the card; 0 if none."), "touched": z.boolean() }).describe("What the clues given so far say about the card. Public.") }))).describe("Each player's hand, oldest card first."), "deck": z.array(z.record(z.string(), z.any())).describe("Always empty for clients; use deck_count.").optional(), "deck_count": z.number().int().gte(0), "stacks": z.record(z.string(), z.number().int().gte(0).lte(5)).describe("Height of each system stack."), "discard": z.array(z.object({ "id": z.number().int(), "color": z.string(), "value": z.number().int() })), "clues": z.number().int().gte(0).lte(8), "max_clues": z.number().int(), "faults": z.number().int().gte(0).lte(3), "max_faults": z.number().int(), "turn": z.number().int().gte(0), "final_round": z.boolean(), "final_turns_left": z.number().int().gte(0).describe("Turns left in the final round; 0 before it starts."), "phase": z.enum(["playing","game_over"]), "outcome": z.enum(["","victory","defeat","completed"]), "end_reason": z.enum(["","all_stacks_complete","third_fault","deck_exhausted","abandoned"]), "score": z.number().int().gte(0), "max_score": z.number().int(), "clue_log": z.array(z.object({ "turn": z.number().int(), "giver": z.string(), "target": z.string(), "kind": z.enum(["color","value"]), "color": z.string(), "value": z.number().int(), "touched": z.array(z.number().int()), "newly_touched": z.array(z.number().int()), "chop": z.number().int().describe("Target's oldest untouched card before the clue; -1 if none."), "stacks": z.record(z.string(), z.number().int()) })).describe("Every clue given, oldest first."), "last_action": z.any().superRefine((x, ctx) => {
    const schemas = [z.null(), z.object({ "player_id": z.string(), "action": z.enum(["clue","play","discard","timeout"]), "penalty": z.string().optional(), "target": z.string().optional(), "color": z.string().optional(), "value": z.number().int().optional(), "touched": z.array(z.number().int()).optional(), "card": z.object({ "id": z.number().int(), "color": z.string(), "value": z.number().int() }).optional(), "success": z.boolean(), "fault": z.boolean(), "bonus_clue": z.boolean(), "drew": z.boolean() })];
    const { errors, failed } = schemas.reduce<{
      errors: z.core.$ZodIssue[];
      failed: number;
    }>(
      ({ errors, failed }, schema) =>
        ((result) =>
          result.error
            ? {
                errors: [...errors, ...result.error.issues],
                failed: failed + 1,
              }
            : { errors, failed })(
          schema.safeParse(x),
        ),
      { errors: [], failed: 0 },
    );
    const passed = schemas.length - failed;
    if (passed !== 1) {
      ctx.addIssue(errors.length ? {
        path: [],
        code: "invalid_union",
        errors: [errors],
        message: "Invalid input: Should pass single schema. Passed " + passed,
      } : {
        path: [],
        code: "custom",
        errors: [errors],
        message: "Invalid input: Should pass single schema. Passed " + passed,
      });
    }
  }) }).describe("Filtered view of Containment Protocol engine state sent to clients. The viewer's own cards (every card, for a viewer who is not seated) keep their id and clue knowledge but have an empty color and value 0; the deck order is server-filtered and only deck_count stays. Once the game is over every hand is revealed.")
export type ContainmentprotocolState = z.infer<typeof containmentprotocolStateSchema>

export const deadLetterSchema = z.object({ "kind": z.enum(["stream","task"]).describe("stream: a Redis Streams entry in {stream}.dlq; task: an archived Asynq task."), "source": z.string().describe("Stream name (not the .dlq one) or Asynq queue."), "id": z.string().describe("DLQ stream entry ID or Asynq task ID."), "type": z.string().describe("Event (stream name) or task type."), "error": z.string(), "attempts": z.number().int().gte(0).describe("Deliveries or retries before it died; 0 when unknown."), "failed_at": z.string().datetime({ offset: true }).optional(), "payload": z.string().describe("JSON payload, cut to a few KB.") })
export type DeadLetter = z.infer<typeof deadLetterSchema>

export const deadLetterSourceSchema = z.object({ "kind": z.enum(["stream","task"]).describe("stream: a Redis Streams entry in {stream}.dlq; task: an archived Asynq task."), "name": z.string() })
export type DeadLetterSource = z.infer<typeof deadLetterSourceSchema>

export const feedbackCategorySchema = z.enum(["bug","suggestion","other"])
export type FeedbackCategory = z.infer<typeof feedbackCategorySchema>

export const feedbackScreenshotSchema = z.object({ "content_type": z.enum(["image/png","image/jpeg","image/webp"]), "data": z.string().regex(new RegExp("^[A-Za-z0-9+/]*={0,2}$")).min(4).max(1398104) }).strict().describe("A screenshot attached to feedback: base64 (standard alphabet, padded) of at most 1 MiB decoded, whose bytes must match content_type.")
export type FeedbackScreenshot = z.infer<typeof feedbackScreenshotSchema>

export const feedbackStatusSchema = z.enum(["new","seen","closed"])
export type FeedbackStatus = z.infer<typeof feedbackStatusSchema>

export const forgedprovenanceStateSchema = z.object({ "players": z.array(z.string()).describe("Players still at the table, eliminated ones included, in seat order."), "identities": z.record(z.string(), z.enum(["archivist","restorer","broker","smuggler","curator","patron"])).describe("Each player's cosmetic dealer identity, by seat."), "eliminated": z.array(z.string()).describe("Players who lost their last tile, in the order they fell."), "withdrawn": z.array(z.string()).describe("Players who left, in the order they left."), "phase": z.enum(["opening","placement","bidding","appraisal","discard","choose_starter","over"]), "round": z.number().int().gte(1), "starter": z.string(), "hands": z.record(z.string(), z.array(z.enum(["relic","forgery"]))).describe("Tiles in hand. Only the viewer's is filled; a finished replay also fills those of every player who still owns four tiles."), "stacks": z.record(z.string(), z.array(z.enum(["relic","forgery"]))).describe("Face-down tiles of each stack, bottom to top. Only the viewer's is filled; a finished replay also fills those of every player who still owns four tiles."), "hand_counts": z.record(z.string(), z.number().int().gte(0)), "stack_counts": z.record(z.string(), z.number().int().gte(0)).describe("Face-down tiles in each stack (revealed ones are in reveals)."), "tile_counts": z.record(z.string(), z.number().int().gte(0)).describe("Tiles each player owns."), "seals": z.record(z.string(), z.number().int().gte(0)).describe("Authentication Seals; two win."), "placed": z.array(z.string()).describe("Players who placed their opening tile. Opening commits are held by the server, so clients see it empty; the session's phase lists who committed."), "bid": z.number().int().gte(0).describe("The highest bid; 0 before the bidding."), "bidder": z.string(), "passed": z.array(z.string()), "bids": z.array(z.object({ "player": z.string(), "amount": z.number().int().gte(0).describe("0 is a pass.") })).describe("Every call of this round's auction, in order."), "appraiser": z.string().describe("The highest bidder during the appraisal and the discard; the eliminated appraiser while choosing who starts."), "reveals": z.array(z.object({ "owner": z.string(), "tile": z.enum(["relic","forgery"]) })).describe("Tiles revealed in the appraisal under way, in order."), "last_appraisal": z.union([z.null(), z.object({ "round": z.number().int(), "appraiser": z.string(), "bid": z.number().int(), "reveals": z.array(z.object({ "owner": z.string(), "tile": z.enum(["relic","forgery"]) })), "success": z.boolean(), "forgery_owner": z.string(), "lost": z.boolean().describe("The appraiser has lost a tile for the failure."), "lost_tile": z.enum(["","relic","forgery"]).describe("Which tile was lost: empty for every viewer but the appraiser, and for every reader once the session has finished."), "eliminated": z.boolean() })]).describe("How the last appraisal ended; null before the first."), "winner_id": z.string(), "end_reason": z.enum(["","seals","last_player"]) }).describe("Filtered view of Forged Provenance engine state sent to clients. Every hand and stack but the viewer's is empty (hand_counts, stack_counts and tile_counts keep the sizes), revealed tiles are public, and last_appraisal.lost_tile is empty unless the viewer was that appraiser. The deal secret behind the server's random choices is never sent. A finished session's replay serves every state in full, except which tile anyone lost: lost_tile stays empty and the hand and stack of a player who owns fewer than four tiles stay empty.")
export type ForgedprovenanceState = z.infer<typeof forgedprovenanceStateSchema>

export const friendGameSchema = z.object({ "player_id": z.string(), "game_id": z.string(), "watchable": z.boolean(), "room_id": z.string().optional() }).strict().describe("A friend's live game. room_id is present only when the viewer may watch it as a spectator.")
export type FriendGame = z.infer<typeof friendGameSchema>

export const friendshipSchema = z.object({ "requester_id": z.string(), "addressee_id": z.string(), "status": z.enum(["pending","accepted","blocked"]), "note": z.string().optional(), "created_at": z.string().datetime({ offset: true }), "updated_at": z.string().datetime({ offset: true }) })
export type Friendship = z.infer<typeof friendshipSchema>

export const gameIdSchema = z.enum(["borderwatch","bureaucracy","centralyard","containmentprotocol","forgedprovenance","rootaccess","tictactoe"]).describe("A registered game. Must match the game-server registry (a game-server test checks it).")
export type GameId = z.infer<typeof gameIdSchema>

export const gameResultSchema = z.object({ "status": z.enum(["win","draw","cooperative"]), "winner_id": z.string().optional(), "loser_id": z.string().describe("Set by games with one loser and no single winner: every other player still in the game won.").optional(), "team": z.object({ "outcome": z.enum(["victory","defeat","completed"]), "score": z.number().int().gte(0), "max_score": z.number().int().gte(0) }).describe("Set only for sessions against the game (cooperative games and solo sessions). victory: the team reached the full objective; defeat: the game beat the team or the session was abandoned; completed: the game reached its normal end and the score is the result.").optional() })
export type GameResult = z.infer<typeof gameResultSchema>

export const gameResultRecordSchema = z.object({ "id": z.string(), "session_id": z.string(), "game_id": z.string(), "winner_id": z.string().optional(), "loser_id": z.string().describe("Set by games with one loser and no single winner: every other player still in the game won.").optional(), "is_draw": z.boolean(), "ended_by": z.enum(["win","draw","forfeit","timeout","ready_timeout","suspended","admin"]), "duration_secs": z.number().int().optional(), "created_at": z.string().datetime({ offset: true }), "team": z.object({ "outcome": z.enum(["victory","defeat","completed"]), "score": z.number().int().gte(0), "max_score": z.number().int().gte(0) }).describe("Set only for sessions against the game (cooperative games and solo sessions). victory: the team reached the full objective; defeat: the game beat the team or the session was abandoned; completed: the game reached its normal end and the score is the result.").optional() })
export type GameResultRecord = z.infer<typeof gameResultRecordSchema>

export const gameSessionSchema = z.object({ "id": z.string(), "room_id": z.string(), "game_id": z.string(), "name": z.string().optional(), "mode": z.string(), "move_count": z.number().int(), "suspend_count": z.number().int(), "suspended_at": z.string().datetime({ offset: true }).optional(), "suspended_reason": z.string().optional(), "ready_players": z.array(z.string()), "turn_timeout_secs": z.number().int().optional(), "last_move_at": z.string().datetime({ offset: true }), "started_at": z.string().datetime({ offset: true }), "finished_at": z.string().datetime({ offset: true }).optional(), "solo": z.boolean().describe("A session one player plays alone against the game. Omitted for table sessions.").optional() })
export type GameSession = z.infer<typeof gameSessionSchema>

export const gifSchema = z.object({ "id": z.string().regex(new RegExp("^[A-Za-z0-9]{1,64}$")), "title": z.string().describe("GIPHY's title, used as alt text."), "url": z.string().describe("Animated rendition (WebP when GIPHY has one), 200px wide."), "still_url": z.string().describe("Still first frame of the same rendition, shown under reduce motion."), "width": z.number().int().gte(1), "height": z.number().int().gte(1) }).describe("A GIPHY GIF. The URLs point at GIPHY's media CDN, exactly as GIPHY returned them; the file is never rehosted.")
export type Gif = z.infer<typeof gifSchema>

export const lobbySettingSchema = z.object({ "key": z.string(), "label": z.string(), "description": z.string().optional(), "type": z.enum(["select","int"]), "default": z.string(), "options": z.array(z.object({ "value": z.string(), "label": z.string() })).optional(), "min": z.number().int().optional(), "max": z.number().int().optional() })
export type LobbySetting = z.infer<typeof lobbySettingSchema>

export const matchHistoryEntrySchema = z.object({ "id": z.string(), "session_id": z.string(), "game_id": z.string(), "outcome": z.enum(["win","loss","draw","forfeit","cooperative","aborted"]), "ended_by": z.enum(["win","draw","forfeit","timeout","ready_timeout","suspended","admin"]), "duration_secs": z.number().int().optional(), "created_at": z.string().datetime({ offset: true }), "opponent_id": z.string().optional(), "opponent_username": z.string().optional(), "opponent_is_bot": z.boolean().optional(), "opponent_bot_profile": z.enum(["easy","medium","hard","aggressive"]).optional(), "solo": z.boolean().describe("Set on a solo session: the player alone against the game, so there is no opponent. Absent otherwise.").optional(), "team": z.object({ "outcome": z.enum(["victory","defeat","completed"]), "score": z.number().int().gte(0), "max_score": z.number().int().gte(0) }).describe("Set only for sessions against the game (cooperative games and solo sessions). victory: the team reached the full objective; defeat: the game beat the team or the session was abandoned; completed: the game reached its normal end and the score is the result.").optional() })
export type MatchHistoryEntry = z.infer<typeof matchHistoryEntrySchema>

export const moveSchema = z.object({ "id": z.string(), "session_id": z.string(), "player_id": z.string(), "payload": z.any(), "state_after": z.string().optional(), "move_number": z.number().int(), "applied_at": z.string().datetime({ offset: true }) })
export type Move = z.infer<typeof moveSchema>

export const notificationSchema = z.object({ "id": z.string(), "player_id": z.string(), "type": z.enum(["friend_request","friend_request_accepted","room_invitation","ban_issued","achievement_unlocked"]), "payload": z.any(), "read_at": z.string().datetime({ offset: true }).optional(), "action_taken": z.string().optional(), "action_expires_at": z.string().datetime({ offset: true }).optional(), "created_at": z.string().datetime({ offset: true }) })
export type Notification = z.infer<typeof notificationSchema>

export const pauseVoteResultSchema = z.object({ "all_voted": z.boolean(), "votes": z.number().int(), "required": z.number().int() })
export type PauseVoteResult = z.infer<typeof pauseVoteResultSchema>

export const playerAchievementSchema = z.object({ "id": z.string(), "player_id": z.string(), "achievement_key": z.string(), "tier": z.number().int(), "progress": z.number().int(), "unlocked_at": z.string().datetime({ offset: true }) })
export type PlayerAchievement = z.infer<typeof playerAchievementSchema>

export const playerGameStatsSchema = z.object({ "game_id": z.string(), "games_played": z.number().int().gte(0), "wins": z.number().int().gte(0), "losses": z.number().int().gte(0), "draws": z.number().int().gte(0), "forfeits": z.number().int().gte(0), "cooperative": z.number().int().gte(0), "solo": z.number().int().gte(0).describe("Solo runs finished in this game."), "best_solo_score": z.number().int().gte(0).describe("Highest team score of a solo run in this game. Absent without a solo run.").optional(), "win_rate": z.number().gte(0).lte(1).optional(), "current_streak": z.number().int().gte(0), "best_streak": z.number().int().gte(0) }).describe("One player's record in one game. games_played counts every finished result (aborted ones excluded, cooperative ones and solo runs included). win_rate (0 to 1) and the streaks only count competitive table results (win, loss, draw, forfeit); win_rate is absent when there are none. A streak is consecutive wins. Solo runs count only in games_played, solo and best_solo_score, never in wins, losses, draws, forfeits or cooperative.")
export type PlayerGameStats = z.infer<typeof playerGameStatsSchema>

export const playerMuteSchema = z.object({ "muter_id": z.string(), "muted_id": z.string(), "created_at": z.string().datetime({ offset: true }) })
export type PlayerMute = z.infer<typeof playerMuteSchema>

export const playerReportSchema = z.object({ "id": z.string(), "reporter_id": z.string(), "reported_id": z.string(), "reason": z.string(), "context": z.any(), "status": z.enum(["pending","reviewed"]), "reviewed_by": z.string().optional(), "reviewed_at": z.string().datetime({ offset: true }).optional(), "resolution": z.string().optional(), "ban_id": z.string().optional(), "created_at": z.string().datetime({ offset: true }) })
export type PlayerReport = z.infer<typeof playerReportSchema>

export const playerSearchResultSchema = z.object({ "id": z.string(), "username": z.string(), "avatar_url": z.string().optional() })
export type PlayerSearchResult = z.infer<typeof playerSearchResultSchema>

export const playerSettingMapSchema = z.object({ "theme": z.enum(["obsidian","parchment","slate","ivory"]).optional(), "language": z.enum(["en","es"]).optional(), "reduce_motion": z.boolean().optional(), "font_size": z.enum(["small","medium","large"]).optional(), "font_family": z.enum(["house","atkinson","opendyslexic","serif"]).optional(), "accent": z.enum(["default","rose","teal","azure","violet"]).optional(), "density": z.enum(["comfortable","compact"]).optional(), "high_contrast": z.boolean().optional(), "color_vision": z.enum(["default","protanopia","deuteranopia","tritanopia"]).optional(), "animation_speed": z.enum(["normal","fast","none"]).optional(), "friends_entry": z.enum(["floating","header"]).optional(), "hand_card_size": z.enum(["small","medium","large"]).optional(), "table_perspective": z.enum(["flat","tilted"]).optional(), "hand_sort": z.record(z.string(), z.enum(["drawn","value","suit","type"])).describe("How the player's own hand is sorted, per card game id. Missing games keep draw order; a manual order is per table and never stored.").optional(), "game_settings": z.object({ "rootaccess": z.object({ "play_without_confirmation": z.boolean().describe("Send a play as soon as it is complete (card, target player and guess) instead of asking to confirm it. Default false.").optional() }).strict().optional() }).strict().describe("Per-game preferences, keyed by game id. A missing game, or a missing key inside it, keeps the client's default, which is the behaviour before the setting existed. Adding a setting to a game means adding its key to that game's block here, with the same default in the frontend's GAME_SETTINGS registry.").optional(), "table_style": z.enum(["material","felt"]).optional(), "cursor_style": z.enum(["system","clean","ink","tabletop"]).optional(), "emoji_skin_tone": z.enum(["default","light","medium-light","medium","medium-dark","dark"]).optional(), "hotkeys": z.record(z.string(), z.union([z.string().min(1).max(64), z.null()])).optional(), "single_key_shortcuts": z.boolean().optional(), "notify_dm": z.boolean().optional(), "notify_game_invite": z.boolean().optional(), "notify_friend_request": z.boolean().optional(), "notify_sound": z.boolean().optional(), "dnd_enabled": z.boolean().optional(), "dnd_start": z.string().regex(new RegExp("^([01][0-9]|2[0-3]):[0-5][0-9]$")).optional(), "dnd_end": z.string().regex(new RegExp("^([01][0-9]|2[0-3]):[0-5][0-9]$")).optional(), "time_zone": z.string().regex(new RegExp("^$|^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$")).max(64).optional(), "mute_all": z.boolean().optional(), "volume_master": z.number().gte(0).lte(1).optional(), "volume_sfx": z.number().gte(0).lte(1).optional(), "volume_ui": z.number().gte(0).lte(1).optional(), "volume_notifications": z.number().gte(0).lte(1).optional(), "volume_music": z.number().gte(0).lte(1).optional(), "ui_sound_profile": z.enum(["classic","tabletop","minimal","retro","off"]).optional(), "lobby_music": z.enum(["tavern","lounge","retro","nature","off"]).optional(), "show_move_hints": z.boolean().optional(), "confirm_move": z.boolean().optional(), "show_timer_warning": z.boolean().optional(), "show_online_status": z.boolean().optional(), "allow_dms": z.enum(["anyone","friends_only","nobody"]).optional(), "allow_game_invites": z.enum(["anyone","friends_only"]).optional() })
export type PlayerSettingMap = z.infer<typeof playerSettingMapSchema>

export const playerStatsSchema = z.object({ "player_id": z.string(), "total_games": z.number().int(), "wins": z.number().int(), "losses": z.number().int(), "draws": z.number().int(), "forfeits": z.number().int() }).describe("One player's totals across games. total_games counts every finished result (aborted ones excluded), solo runs included; wins, losses, draws and forfeits leave solo runs out.")
export type PlayerStats = z.infer<typeof playerStatsSchema>

export const quickReactionKindSchema = z.enum(["hello","good_game","nice_move","wow","oops","thanks"]).describe("A preset reaction a player can send during a game. The frontend maps each to its glyph and translated label.")
export type QuickReactionKind = z.infer<typeof quickReactionKindSchema>

export const ratingPointSchema = z.object({ "session_id": z.string().uuid(), "created_at": z.string().datetime({ offset: true }), "rating": z.number() }).describe("The public (display) rating right after one rated game, rounded to a whole point. session_id is the game session that produced it; created_at is when rating-service processed the game.")
export type RatingPoint = z.infer<typeof ratingPointSchema>

export const readyVoteResultSchema = z.object({ "all_ready": z.boolean(), "ready_players": z.array(z.string()), "required": z.number().int() })
export type ReadyVoteResult = z.infer<typeof readyVoteResultSchema>

export const roomSchema = z.object({ "id": z.string(), "code": z.string().describe("Join code. Empty for a private room unless the caller is its owner or holds a seat, and in room lists and broadcasts."), "game_id": z.string(), "owner_id": z.string(), "status": z.enum(["waiting","in_progress","finished"]), "max_players": z.number().int(), "turn_timeout_secs": z.number().int().optional(), "created_at": z.string().datetime({ offset: true }), "updated_at": z.string().datetime({ offset: true }), "deleted_at": z.string().datetime({ offset: true }).optional() })
export type Room = z.infer<typeof roomSchema>

export const rootaccessStateSchema = z.object({ "round": z.number().int().gte(1), "phase": z.enum(["playing","debugger_pending","game_over"]), "players": z.array(z.string()), "tokens": z.record(z.string(), z.number().int().gte(0)), "tokens_to_win": z.number().int().gte(1).describe("Access Tokens needed to win the game, set from the player count.").optional(), "eliminated": z.array(z.string()), "protected": z.array(z.string()), "backdoor_played_by": z.array(z.string()), "discard_piles": z.record(z.string(), z.array(z.string())).describe("Per-player discard history in order (oldest first)."), "discard_order": z.array(z.object({ "player_id": z.string(), "card": z.string() })).describe("Global chronological discard order (oldest first). Populated by the backend in phase 2; absent means UI should fall back to per-player piles.").optional(), "set_aside_visible": z.array(z.string()), "deck": z.array(z.string()).describe("Blank entries: only the length is meaningful. The draw order stays on the server."), "deck_count": z.number().int().gte(0).describe("Cards left in the deck.").optional(), "hands": z.record(z.string(), z.array(z.string())).describe("The viewer's own hand; every other hand is empty."), "hand_counts": z.record(z.string(), z.number().int().gte(0)).describe("Cards each player holds. Public, unlike the cards themselves.").optional(), "round_winner_id": z.union([z.string().describe("Winner of the most recently completed round. Persists across round transitions so the client can render a round summary during the hand-off to the new round."), z.null().describe("Winner of the most recently completed round. Persists across round transitions so the client can render a round summary during the hand-off to the new round.")]).describe("Winner of the most recently completed round. Persists across round transitions so the client can render a round summary during the hand-off to the new round.").optional(), "last_round_backdoor_bonus_by": z.array(z.string()).describe("Snapshot of backdoor_played_by at round end. Used by the round summary UI; separate from backdoor_played_by which resets each round.").optional(), "game_winner_id": z.union([z.string(), z.null()]).optional(), "debugger_choices": z.array(z.string()).optional(), "private_reveals": z.record(z.string(), z.string()).describe("The Sniffer result addressed to the viewer, keyed by the viewer's id. Cleared by the next standard move, so clients keep it until the player dismisses it.").optional(), "last_play": z.object({ "round": z.number().int().gte(1), "index": z.number().int().gte(0), "player_id": z.string(), "card": z.string(), "target_player_id": z.string().optional(), "guess": z.string().describe("The card a Ping named; only on a Ping with a target.").optional() }).describe("Public facts of the latest card played: who played it, which card, at whom and a Ping's guess (said out loud at the table). Kept across the round change. round and index (the card's position in that round's discard order) tell one play from another.").optional() }).describe("Filtered view of Root Access engine state sent to clients. Hands of other players are empty; hand_counts carries their sizes.")
export type RootaccessState = z.infer<typeof rootaccessStateSchema>

export const sessionEventSchema = z.object({ "id": z.string(), "session_id": z.string(), "event_type": z.string(), "player_id": z.string().optional(), "payload": z.any().optional(), "occurred_at": z.string().datetime({ offset: true }) })
export type SessionEvent = z.infer<typeof sessionEventSchema>

export const simultaneousPhaseSchema = z.object({ "phase_id": z.number().int(), "players": z.array(z.string()), "committed": z.array(z.string()), "pending": z.array(z.string()), "own_move": z.record(z.string(), z.any()).describe("The caller's own committed move. Only in GET /sessions/{id}, only for a player who committed; nobody else's move is ever sent before the reveal.").optional() }).describe("A simultaneous phase: who owes a move and who committed one, never what they committed. phase_id is the session's move_count while the phase collects moves. players is in the order the moves are applied at reveal; committed and pending split it and keep that order.")
export type SimultaneousPhase = z.infer<typeof simultaneousPhaseSchema>

export const systemStatsSchema = z.object({ "online_players": z.number().int(), "active_rooms": z.number().int(), "active_sessions": z.number().int(), "total_players": z.number().int(), "total_sessions_today": z.number().int() })
export type SystemStats = z.infer<typeof systemStatsSchema>

export const blockedPlayerSchema = z.object({
  "player_id": z.string(),
  "username": z.string(),
  "avatar": avatarSpecSchema,
  "blocked_at": z.string().datetime({ offset: true })
})
export type BlockedPlayer = z.infer<typeof blockedPlayerSchema>

export const deadLetterServiceSchema = z.object({
  "service": z.string(),
  "available": z.boolean(),
  "sources": z.array(deadLetterSourceSchema),
  "dead_letters": z.array(deadLetterSchema)
})
export type DeadLetterService = z.infer<typeof deadLetterServiceSchema>

export const directMessageSchema = z.object({
  "message_id": z.string(),
  "sender_id": z.string(),
  "receiver_id": z.string(),
  "content": z.string(),
  "gif": gifSchema.nullish(),
  "read_at": z.string().datetime({ offset: true }).optional(),
  "reported": z.boolean(),
  "hidden": z.boolean(),
  "timestamp": z.string().datetime({ offset: true })
})
export type DirectMessage = z.infer<typeof directMessageSchema>

export const dmConversationSchema = z.object({
  "other_player_id": z.string(),
  "other_username": z.string(),
  "other_avatar_url": z.string().optional(),
  "other_avatar": avatarSpecSchema.nullish(),
  "last_message": z.string(),
  "last_message_gif": z.boolean(),
  "last_message_at": z.string().datetime({ offset: true }),
  "unread_count": z.number().int()
})
export type DmConversation = z.infer<typeof dmConversationSchema>

export const feedbackSchema = z.object({
  "id": z.string(),
  "player_id": z.string(),
  "category": feedbackCategorySchema,
  "description": z.string(),
  "app_version": z.string(),
  "route": z.string(),
  "has_screenshot": z.boolean(),
  "status": feedbackStatusSchema,
  "created_at": z.string().datetime({ offset: true }),
  "updated_at": z.string().datetime({ offset: true })
})
export type Feedback = z.infer<typeof feedbackSchema>

export const friendshipViewSchema = z.object({
  "friend_id": z.string(),
  "friend_username": z.string(),
  "friend_avatar_url": z.string().optional(),
  "friend_avatar": avatarSpecSchema,
  "status": z.enum(["pending", "accepted", "blocked"]),
  "created_at": z.string().datetime({ offset: true })
})
export type FriendshipView = z.infer<typeof friendshipViewSchema>

export const gameInfoSchema = z.object({
  "id": z.string(),
  "name": z.string(),
  "min_players": z.number().int(),
  "max_players": z.number().int(),
  "settings": z.array(lobbySettingSchema),
  "cooperative": z.boolean().optional(),
  "solo": z.boolean().optional()
})
export type GameInfo = z.infer<typeof gameInfoSchema>

export const leaderboardEntrySchema = z.object({
  "rank": z.number().int(),
  "player_id": z.string(),
  "username": z.string(),
  "avatar": avatarSpecSchema.nullish(),
  "is_bot": z.boolean(),
  "bot_profile": z.enum(["easy", "medium", "hard", "aggressive"]).optional(),
  "display_rating": z.number(),
  "games_played": z.number().int(),
  "wins": z.number().int().gte(0),
  "losses": z.number().int().gte(0),
  "draws": z.number().int().gte(0)
})
export type LeaderboardEntry = z.infer<typeof leaderboardEntrySchema>

export const playerSchema = z.object({
  "id": z.string(),
  "username": z.string(),
  "role": z.enum(["player", "manager", "owner"]),
  "avatar_url": z.string().optional(),
  "avatar": avatarSpecSchema.nullish(),
  "is_bot": z.boolean(),
  "bot_profile": z.enum(["easy", "medium", "hard", "aggressive"]).optional(),
  "created_at": z.string().datetime({ offset: true }),
  "deleted_at": z.string().datetime({ offset: true }).optional()
})
export type Player = z.infer<typeof playerSchema>

export const playerProfileSchema = z.object({
  "player_id": z.string(),
  "username": z.string(),
  "avatar_url": z.string().optional(),
  "avatar": avatarSpecSchema,
  "is_bot": z.boolean(),
  "bot_profile": z.enum(["easy", "medium", "hard", "aggressive"]).optional(),
  "display_name": z.string().optional(),
  "pronouns": z.string().optional(),
  "bio": z.string().optional(),
  "country": z.string().optional(),
  "favorite_game": gameIdSchema.nullish(),
  "title": z.string().optional(),
  "banner_color": bannerColorSchema.nullish(),
  "updated_at": z.string().datetime({ offset: true })
})
export type PlayerProfile = z.infer<typeof playerProfileSchema>

export const playerSettingsSchema = z.object({
  "player_id": z.string(),
  "settings": playerSettingMapSchema,
  "updated_at": z.string().datetime({ offset: true })
})
export type PlayerSettings = z.infer<typeof playerSettingsSchema>

export const quickReactionSchema = z.object({
  "reaction_id": z.string(),
  "session_id": z.string(),
  "player_id": z.string(),
  "reaction": quickReactionKindSchema,
  "sent_at": z.string().datetime({ offset: true })
})
export type QuickReaction = z.infer<typeof quickReactionSchema>

export const roomMessageSchema = z.object({
  "message_id": z.string(),
  "room_id": z.string(),
  "player_id": z.string(),
  "avatar": avatarSpecSchema.nullish(),
  "content": z.string(),
  "gif": gifSchema.nullish(),
  "reported": z.boolean(),
  "hidden": z.boolean(),
  "timestamp": z.string().datetime({ offset: true })
})
export type RoomMessage = z.infer<typeof roomMessageSchema>

export const roomPlayerSchema = z.object({
  "id": z.string(),
  "username": z.string(),
  "role": z.enum(["player", "manager", "owner"]),
  "avatar_url": z.string().optional(),
  "avatar": avatarSpecSchema.nullish(),
  "is_bot": z.boolean(),
  "bot_profile": z.enum(["easy", "medium", "hard", "aggressive"]).optional(),
  "created_at": z.string().datetime({ offset: true }),
  "deleted_at": z.string().datetime({ offset: true }).optional(),
  "seat": z.number().int(),
  "joined_at": z.string().datetime({ offset: true }),
  "withdrawn": z.boolean().optional()
})
export type RoomPlayer = z.infer<typeof roomPlayerSchema>

export const roomViewSchema = z.object({
  "room": roomSchema,
  "players": z.array(roomPlayerSchema),
  "settings": z.record(z.string(), z.string()),
  "active_session_id": z.string().optional()
})
export type RoomView = z.infer<typeof roomViewSchema>

export const simultaneousCommitEventSchema = z.object({
  "session_id": z.string(),
  "player_id": z.string(),
  "phase": simultaneousPhaseSchema
})
export type SimultaneousCommitEvent = z.infer<typeof simultaneousCommitEventSchema>

// ---- Endpoint schemas ----------------------------------------------------

export const acceptMatchRequestSchema = z.object({ "match_id": z.string().min(1) })
export type AcceptMatchRequest = z.infer<typeof acceptMatchRequestSchema>

export const addAllowedEmailRequestSchema = z.object({ "email": z.string().min(1), "role": z.enum(["player","manager","owner"]).optional() })
export type AddAllowedEmailRequest = z.infer<typeof addAllowedEmailRequestSchema>

export const addBotRequestSchema = z.object({ "profile": z.enum(["easy","medium","hard","aggressive"]).optional() })
export type AddBotRequest = z.infer<typeof addBotRequestSchema>

export const addBotResponseSchema = playerSchema
export type AddBotResponse = z.infer<typeof addBotResponseSchema>

export const adminBroadcastRequestSchema = z.object({ "message": z.string().min(1).max(500), "type": z.enum(["info","warning"]).optional() })
export type AdminBroadcastRequest = z.infer<typeof adminBroadcastRequestSchema>

export const applyMoveRequestSchema = z.object({ "payload": z.record(z.string(), z.any()).describe("Game-specific move. The route also limits the request body to 16 KiB."), "phase": z.number().int().gte(0).describe("Simultaneous phase id (phase.phase_id) the move was made for. When set, the move is refused with 409 unless that phase is still open. Omit it outside simultaneous phases.").optional() })
export type ApplyMoveRequest = z.infer<typeof applyMoveRequestSchema>

export const applyMoveResponseSchema = z.object({ "move_number": z.number().int(), "is_over": z.boolean(), "committed": z.boolean().describe("True when the move was committed to a simultaneous phase that still waits for other players: nothing was applied yet.").optional() })
export type ApplyMoveResponse = z.infer<typeof applyMoveResponseSchema>

export const botLoginRequestSchema = z.object({ "player_id": z.string().uuid().regex(new RegExp("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")) }).strict()
export type BotLoginRequest = z.infer<typeof botLoginRequestSchema>

export const createFeedbackRequestSchema = z.object({
  "category": feedbackCategorySchema,
  "description": z.string().min(1),
  "app_version": z.string().min(1),
  "route": z.string().min(1),
  "screenshot": feedbackScreenshotSchema.nullish()
})
export type CreateFeedbackRequest = z.infer<typeof createFeedbackRequestSchema>

export const createFeedbackResponseSchema = feedbackSchema
export type CreateFeedbackResponse = z.infer<typeof createFeedbackResponseSchema>

export const createReportRequestSchema = z.object({ "reported_id": z.string().min(1), "reason": z.string().regex(new RegExp("\\S")).min(1).max(500).describe("Stored trimmed; a reason of only whitespace is refused."), "context": z.union([z.record(z.string(), z.union([z.string().max(200), z.number(), z.boolean()])).describe("Where the report came from: a flat object of at most 16 short keys mapped to short strings, numbers or booleans (for example a room id). The handler also caps it at 2 KiB."), z.null().describe("Where the report came from: a flat object of at most 16 short keys mapped to short strings, numbers or booleans (for example a room id). The handler also caps it at 2 KiB.")]).describe("Where the report came from: a flat object of at most 16 short keys mapped to short strings, numbers or booleans (for example a room id). The handler also caps it at 2 KiB.").optional() })
export type CreateReportRequest = z.infer<typeof createReportRequestSchema>

export const createRoomRequestSchema = z.object({ "game_id": z.string().min(1), "turn_timeout_secs": z.number().int().gte(5).lte(600).describe("Turn timeout in seconds. The turn timer also clamps it to the game's own limits.").optional(), "solo": z.boolean().describe("Create a solo room: one seat, private, not listed. Only for games with solo in GET /games; turn_timeout_secs is ignored.").optional() })
export type CreateRoomRequest = z.infer<typeof createRoomRequestSchema>

export const createRoomResponseSchema = z.object({
  "room": roomSchema,
  "players": z.array(roomPlayerSchema),
  "settings": z.record(z.string(), z.string()),
  "active_session_id": z.string().optional()
})
export type CreateRoomResponse = z.infer<typeof createRoomResponseSchema>

export const deadLetterActionRequestSchema = z.object({ "service": z.string().min(1).max(64), "kind": z.enum(["stream","task"]).describe("stream: a Redis Streams entry in {stream}.dlq; task: an archived Asynq task."), "source": z.string().min(1).max(200), "id": z.string().min(1).max(200) }).strict()
export type DeadLetterActionRequest = z.infer<typeof deadLetterActionRequestSchema>

export const declineMatchRequestSchema = z.object({ "match_id": z.string().min(1) })
export type DeclineMatchRequest = z.infer<typeof declineMatchRequestSchema>

export const forceCloseSessionRequestSchema = z.object({ "reason": z.string().min(1).max(500) })
export type ForceCloseSessionRequest = z.infer<typeof forceCloseSessionRequestSchema>

export const getAdminStatsResponseSchema = systemStatsSchema
export type GetAdminStatsResponse = z.infer<typeof getAdminStatsResponseSchema>

export const getDmHistoryResponseSchema = z.array(directMessageSchema)
export type GetDmHistoryResponse = z.infer<typeof getDmHistoryResponseSchema>

export const getDmUnreadCountResponseSchema = z.object({ "count": z.number().int() })
export type GetDmUnreadCountResponse = z.infer<typeof getDmUnreadCountResponseSchema>

export const getGifConfigResponseSchema = z.object({ "enabled": z.boolean().describe("GIF search is available: a GIPHY key is configured and the chat-gifs-enabled flag is on. When false the client hides the GIF button.") })
export type GetGifConfigResponse = z.infer<typeof getGifConfigResponseSchema>

export const getLeaderboardResponseSchema = z.object({
  "game_id": z.string(),
  "entries": z.array(leaderboardEntrySchema),
  "total": z.number().int()
})
export type GetLeaderboardResponse = z.infer<typeof getLeaderboardResponseSchema>

export const getMeCapabilitiesResponseSchema = z.object({ "canSeeDevtools": z.boolean().describe("True iff the user is an owner AND the devtools-for-admins flag is ON. Used to lazy-load the admin devtools panel in prod.") }).strict().describe("Server-computed capability flags for the authenticated user. Combines JWT role with live Unleash flag state so the frontend doesn't re-implement gating.")
export type GetMeCapabilitiesResponse = z.infer<typeof getMeCapabilitiesResponseSchema>

export const getMutesResponseSchema = z.array(playerMuteSchema)
export type GetMutesResponse = z.infer<typeof getMutesResponseSchema>

export const getPlayerRatingResponseSchema = z.object({ "player_id": z.string(), "game_id": z.string(), "display_rating": z.number(), "games_played": z.number().int(), "win_streak": z.number().int(), "loss_streak": z.number().int(), "wins": z.number().int().gte(0), "losses": z.number().int().gte(0), "draws": z.number().int().gte(0) })
export type GetPlayerRatingResponse = z.infer<typeof getPlayerRatingResponseSchema>

export const getPlayerStatsResponseSchema = playerStatsSchema
export type GetPlayerStatsResponse = z.infer<typeof getPlayerStatsResponseSchema>

export const getQueueCooldownResponseSchema = z.object({ "retry_after_secs": z.number().int().gte(0).describe("Seconds left; 0 when the player may queue now."), "reason": z.enum(["no_show","declines"]).describe("no_show: missed the ready check of a ranked game. declines: declined or let expire too many match proposals. Absent with no cooldown.").optional() }).strict().describe("How long the player must wait before joining the ranked queue again: the longer of a no-show cooldown and a decline ban.")
export type GetQueueCooldownResponse = z.infer<typeof getQueueCooldownResponseSchema>

export const getQueueStatusResponseSchema = z.object({ "status": z.enum(["idle","queued","match_found","resolving"]).describe("idle: not queued and no proposal to confirm. queued: waiting for an opponent. match_found: a proposal waits for the caller's answer. resolving: the caller's proposal is over but its outcome (match_ready, queue_joined or match_cancelled) has not been sent yet; keep the current state."), "joined_at": z.string().datetime({ offset: true }).describe("When the caller joined the queue (kept across a re-queue after a failed proposal). Only with queued.").optional(), "match_id": z.string().uuid().describe("The proposal to accept or decline. Only with match_found.").optional(), "accepted": z.boolean().describe("Whether the caller already accepted the proposal. Only with match_found.").optional(), "expires_in_secs": z.number().int().gte(1).describe("Seconds left to answer the proposal. Only with match_found.").optional() }).strict().describe("The caller's own ranked queue state. Clients read it on load and after a reconnect to recover a match proposal they missed.")
export type GetQueueStatusResponse = z.infer<typeof getQueueStatusResponseSchema>

export const getRatingHistoryResponseSchema = z.object({
  "player_id": z.string(),
  "game_id": z.string(),
  "start_rating": z.number(),
  "points": z.array(ratingPointSchema),
  "total": z.number().int().gte(0)
})
export type GetRatingHistoryResponse = z.infer<typeof getRatingHistoryResponseSchema>

export const getRoomResponseSchema = roomViewSchema
export type GetRoomResponse = z.infer<typeof getRoomResponseSchema>

export const getRoomMessagesResponseSchema = z.object({
  "items": z.array(roomMessageSchema),
  "total": z.number().int(),
  "has_more": z.boolean().optional()
})
export type GetRoomMessagesResponse = z.infer<typeof getRoomMessagesResponseSchema>

export const getSessionResponseSchema = z.object({
  "session": gameSessionSchema,
  "state": z.unknown(),
  "result": gameResultRecordSchema.nullish(),
  "phase": simultaneousPhaseSchema.nullish()
})
export type GetSessionResponse = z.infer<typeof getSessionResponseSchema>

export const issueBanRequestSchema = z.object({ "reason": z.string().min(1).max(500), "expires_at": z.string().optional() })
export type IssueBanRequest = z.infer<typeof issueBanRequestSchema>

export const joinQueueResponseSchema = z.object({ "estimated_wait_secs": z.union([z.number().int().gte(0), z.null()]) })
export type JoinQueueResponse = z.infer<typeof joinQueueResponseSchema>

export const joinRoomRequestSchema = z.object({ "code": z.string().min(1) })
export type JoinRoomRequest = z.infer<typeof joinRoomRequestSchema>

export const joinRoomResponseSchema = z.object({
  "room": roomSchema,
  "players": z.array(roomPlayerSchema),
  "settings": z.record(z.string(), z.string()),
  "active_session_id": z.string().optional()
})
export type JoinRoomResponse = z.infer<typeof joinRoomResponseSchema>

export const leaveRoomRequestSchema = z.object({})
export type LeaveRoomRequest = z.infer<typeof leaveRoomRequestSchema>

export const liftBanRequestSchema = z.object({ "reason": z.string().min(1).max(500) })
export type LiftBanRequest = z.infer<typeof liftBanRequestSchema>

export const listAchievementDefinitionsResponseSchema = z.object({
  "definitions": z.array(achievementDefinitionSchema)
})
export type ListAchievementDefinitionsResponse = z.infer<typeof listAchievementDefinitionsResponseSchema>

export const listAchievementsResponseSchema = z.array(playerAchievementSchema)
export type ListAchievementsResponse = z.infer<typeof listAchievementsResponseSchema>

export const listAuditLogsResponseSchema = z.array(auditLogSchema)
export type ListAuditLogsResponse = z.infer<typeof listAuditLogsResponseSchema>

export const listBlockedPlayersResponseSchema = z.array(blockedPlayerSchema)
export type ListBlockedPlayersResponse = z.infer<typeof listBlockedPlayersResponseSchema>

export const listDeadLettersResponseSchema = z.object({
  "services": z.array(deadLetterServiceSchema)
})
export type ListDeadLettersResponse = z.infer<typeof listDeadLettersResponseSchema>

export const listFeedbackResponseSchema = z.array(feedbackSchema)
export type ListFeedbackResponse = z.infer<typeof listFeedbackResponseSchema>

export const listFriendGamesResponseSchema = z.array(friendGameSchema)
export type ListFriendGamesResponse = z.infer<typeof listFriendGamesResponseSchema>

export const listNotificationsResponseSchema = z.object({
  "items": z.array(notificationSchema),
  "total": z.number().int()
})
export type ListNotificationsResponse = z.infer<typeof listNotificationsResponseSchema>

export const listPlayerGameStatsResponseSchema = z.object({
  "player_id": z.string(),
  "games": z.array(playerGameStatsSchema)
})
export type ListPlayerGameStatsResponse = z.infer<typeof listPlayerGameStatsResponseSchema>

export const listPlayerMatchesResponseSchema = z.object({
  "matches": z.array(matchHistoryEntrySchema),
  "total": z.number().int()
})
export type ListPlayerMatchesResponse = z.infer<typeof listPlayerMatchesResponseSchema>

export const listRoomsResponseSchema = z.object({
  "items": z.array(roomViewSchema),
  "total": z.number().int()
})
export type ListRoomsResponse = z.infer<typeof listRoomsResponseSchema>

export const loadScenarioRequestSchema = z.object({ "scenario_id": z.string().min(1) })
export type LoadScenarioRequest = z.infer<typeof loadScenarioRequestSchema>

export const loadStateRequestSchema = z.object({ "state": z.record(z.string(), z.any()) })
export type LoadStateRequest = z.infer<typeof loadStateRequestSchema>

export const mutePlayerRequestSchema = z.object({ "muted_id": z.string().min(1) })
export type MutePlayerRequest = z.infer<typeof mutePlayerRequestSchema>

export const removeBotRequestSchema = z.object({})
export type RemoveBotRequest = z.infer<typeof removeBotRequestSchema>

export const reportDmRequestSchema = z.object({ "message_id": z.string().min(1) })
export type ReportDmRequest = z.infer<typeof reportDmRequestSchema>

export const reviewReportRequestSchema = z.object({ "resolution": z.string().max(500).optional(), "ban_id": z.string().optional() })
export type ReviewReportRequest = z.infer<typeof reviewReportRequestSchema>

export const searchGifsResponseSchema = z.object({
  "items": z.array(gifSchema),
  "next_offset": z.number().int().optional()
})
export type SearchGifsResponse = z.infer<typeof searchGifsResponseSchema>

export const sendDmRequestSchema = z.object({ "content": z.string().min(1).max(500).describe("At most 500 characters. The handler also refuses text that shows nothing (only whitespace or invisible characters) and stores it trimmed.").optional(), "gif_id": z.string().regex(new RegExp("^[A-Za-z0-9]{1,64}$")).describe("Id of a GIF the GIF search returned recently. The server stores its own copy of the GIF's URLs, never URLs from the client.").optional() }).describe("Text in content or a GIF in gif_id, exactly one of the two. The handler enforces the one-of rule (400): the generated Zod cannot express it.")
export type SendDmRequest = z.infer<typeof sendDmRequestSchema>

export const sendDmResponseSchema = directMessageSchema
export type SendDmResponse = z.infer<typeof sendDmResponseSchema>

export const sendReactionRequestSchema = z.object({
  "reaction": quickReactionKindSchema
})
export type SendReactionRequest = z.infer<typeof sendReactionRequestSchema>

export const sendReactionResponseSchema = quickReactionSchema
export type SendReactionResponse = z.infer<typeof sendReactionResponseSchema>

export const sendRoomMessageRequestSchema = z.object({ "content": z.string().min(1).max(500).describe("At most 500 characters. The handler also refuses text that shows nothing (only whitespace or invisible characters) and stores it trimmed.").optional(), "gif_id": z.string().regex(new RegExp("^[A-Za-z0-9]{1,64}$")).describe("Id of a GIF the GIF search returned recently. The server stores its own copy of the GIF's URLs, never URLs from the client.").optional() }).describe("Text in content or a GIF in gif_id, exactly one of the two. The handler enforces the one-of rule (400): the generated Zod cannot express it.")
export type SendRoomMessageRequest = z.infer<typeof sendRoomMessageRequestSchema>

export const sendRoomMessageResponseSchema = roomMessageSchema
export type SendRoomMessageResponse = z.infer<typeof sendRoomMessageResponseSchema>

export const setPlayerRoleRequestSchema = z.object({ "role": z.enum(["player","manager","owner"]), "reason": z.string().min(1).max(500) })
export type SetPlayerRoleRequest = z.infer<typeof setPlayerRoleRequestSchema>

export const startGameRequestSchema = z.object({})
export type StartGameRequest = z.infer<typeof startGameRequestSchema>

export const surrenderRequestSchema = z.object({})
export type SurrenderRequest = z.infer<typeof surrenderRequestSchema>

export const updateAvatarRequestSchema = avatarSpecSchema
export type UpdateAvatarRequest = z.infer<typeof updateAvatarRequestSchema>

export const updateFeedbackStatusRequestSchema = z.object({
  "status": feedbackStatusSchema
})
export type UpdateFeedbackStatusRequest = z.infer<typeof updateFeedbackStatusRequestSchema>

export const updateRoomSettingRequestSchema = z.object({ "value": z.string() })
export type UpdateRoomSettingRequest = z.infer<typeof updateRoomSettingRequestSchema>

export const upsertPlayerSettingsRequestSchema = playerSettingMapSchema
export type UpsertPlayerSettingsRequest = z.infer<typeof upsertPlayerSettingsRequestSchema>

export const upsertProfileRequestSchema = z.object({
  "display_name": z.string().optional(),
  "pronouns": z.string().optional(),
  "bio": z.string().optional(),
  "country": z.string().optional(),
  "favorite_game": gameIdSchema.nullish(),
  "title": z.string().optional(),
  "banner_color": bannerColorSchema.nullish()
})
export type UpsertProfileRequest = z.infer<typeof upsertProfileRequestSchema>

export const votePauseRequestSchema = z.object({})
export type VotePauseRequest = z.infer<typeof votePauseRequestSchema>

export const voteRematchRequestSchema = z.object({})
export type VoteRematchRequest = z.infer<typeof voteRematchRequestSchema>

export const voteRematchResponseSchema = z.object({ "votes": z.number().int(), "total_players": z.number().int() })
export type VoteRematchResponse = z.infer<typeof voteRematchResponseSchema>

export const voteResumeRequestSchema = z.object({})
export type VoteResumeRequest = z.infer<typeof voteResumeRequestSchema>

