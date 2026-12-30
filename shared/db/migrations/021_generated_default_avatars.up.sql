-- =============================================================================
-- 021_generated_default_avatars.up.sql
--
-- Default avatars are generated on read, never stored (user-service).
--
-- Until now a new profile row stored the player's generated default avatar
-- spec, which froze it if the generation rule changes. From now on
-- users.player_profiles.avatar holds only avatars a player customised; NULL
-- means "use the default generated from the player id".
--
-- This clears every stored spec that equals the generated default, so
-- customised avatars survive. The default is recomputed here with the same
-- algorithm as shared/avatar.Default (and the frontend's defaultAvatarSpec):
-- for each option, FNV-1a 32-bit over "<player id>:<option key>", then
--   required part: sorted[h % n]
--   optional part: present when h % 100 < probability, then
--                  sorted[(h / 100) % n], else "none"
-- where sorted is the option's values without "none", in bytewise order
-- (COLLATE "C"). The option values and probabilities below are those of
-- defs/avatar_spec.json version 1 when this migration was written; a later
-- change to the schema does not affect rows this migration already ran on.
--
-- Data only, no schema change. Alpha data is disposable; no backfill.
-- =============================================================================

DO $$
DECLARE
    r       record;
    opt     record;
    bytes   bytea;
    h       bigint;
    i       int;
    n       int;
    choices text[];
    opts    jsonb;
BEGIN
    FOR r IN
        SELECT player_id, avatar FROM users.player_profiles WHERE avatar IS NOT NULL
    LOOP
        opts := '{}'::jsonb;
        FOR opt IN
            SELECT * FROM (VALUES
            ('head', NULL::int, ARRAY['variant01', 'variant02', 'variant03', 'variant04']),
            ('hair', NULL, ARRAY['variant01', 'variant02', 'variant03', 'variant04', 'variant05', 'variant06', 'variant07', 'variant08', 'variant09', 'variant10', 'variant11', 'variant12', 'variant13', 'variant14', 'variant15', 'variant16', 'variant17', 'variant18', 'variant19', 'variant20', 'variant21', 'variant22', 'variant23', 'variant24', 'variant25', 'variant26', 'variant27', 'variant28', 'variant29', 'variant30', 'variant31', 'variant32', 'variant33', 'variant34', 'variant35', 'variant36', 'variant37', 'variant38', 'variant39', 'variant40', 'variant41', 'variant42', 'variant43', 'variant44', 'variant45', 'variant46', 'variant47', 'variant48']),
            ('hairColor', NULL, ARRAY['000000', '2c1b18', '4a312c', '724133', 'a55728', 'b58143', 'd6b370', 'e8e1e1', 'c93305', 'ec6a8f', '5b7fd6', '5aa36b']),
            ('eyes', NULL, ARRAY['variant01', 'variant02', 'variant03', 'variant04', 'variant05', 'variant06', 'variant07', 'variant08', 'variant09', 'variant10', 'variant11', 'variant12', 'variant13', 'variant14', 'variant15', 'variant16', 'variant17', 'variant18', 'variant19', 'variant20', 'variant21', 'variant22', 'variant23', 'variant24']),
            ('eyebrows', NULL, ARRAY['variant01', 'variant02', 'variant03', 'variant04', 'variant05', 'variant06', 'variant07', 'variant08', 'variant09', 'variant10', 'variant11', 'variant12', 'variant13']),
            ('mouth', NULL, ARRAY['happy01', 'happy02', 'happy03', 'happy04', 'happy05', 'happy06', 'happy07', 'happy08', 'happy09', 'happy10', 'happy11', 'happy12', 'happy13', 'happy14', 'happy15', 'happy16', 'happy17', 'happy18', 'sad01', 'sad02', 'sad03', 'sad04', 'sad05', 'sad06', 'sad07', 'sad08', 'sad09']),
            ('nose', NULL, ARRAY['variant01', 'variant02', 'variant03', 'variant04', 'variant05', 'variant06']),
            ('skinColor', NULL, ARRAY['ffffff', 'fde7d6', 'f8d2b4', 'efbf98', 'd9a066', 'b5794a', '8d5524', '5f3920']),
            ('freckles', 5, ARRAY['none', 'variant01']),
            ('beard', 5, ARRAY['none', 'variant01', 'variant02']),
            ('glasses', 10, ARRAY['none', 'variant01', 'variant02', 'variant03', 'variant04', 'variant05']),
            ('glassesColor', NULL, ARRAY['000000', '5a3e2b', 'b58143', 'c0c0c0', 'c93305', '5b7fd6', '5aa36b', '8e5bd6']),
            ('earrings', 10, ARRAY['none', 'variant01', 'variant02', 'variant03']),
            ('earringsColor', NULL, ARRAY['000000', '5a3e2b', 'b58143', 'c0c0c0', 'c93305', '5b7fd6', '5aa36b', '8e5bd6']),
            ('hairAccessories', 5, ARRAY['none', 'flowers']),
            ('hairAccessoriesColor', NULL, ARRAY['000000', '5a3e2b', 'b58143', 'c0c0c0', 'c93305', '5b7fd6', '5aa36b', '8e5bd6']),
            ('backgroundColor', NULL, ARRAY['transparent', 'f3e3c3', 'f6d3c5', 'dfe8d0', 'd3e2f2', 'e6daf2', 'f2e6a8', 'd9d9d9'])
            ) AS o(key, probability, vals)
        LOOP
            -- FNV-1a 32-bit. h stays below 2^32, so h * prime fits in bigint.
            bytes := convert_to(r.player_id::text || ':' || opt.key, 'UTF8');
            h := 2166136261;
            FOR i IN 0 .. length(bytes) - 1 LOOP
                h := ((h # get_byte(bytes, i)) * 16777619) % 4294967296;
            END LOOP;

            choices := ARRAY(
                SELECT v FROM unnest(opt.vals) AS v
                WHERE v <> 'none'
                ORDER BY v COLLATE "C"
            );
            n := cardinality(choices);

            IF opt.probability IS NULL THEN
                opts := opts || jsonb_build_object(opt.key, choices[(h % n) + 1]);
            ELSIF h % 100 < opt.probability THEN
                opts := opts || jsonb_build_object(opt.key, choices[((h / 100) % n) + 1]);
            ELSE
                opts := opts || jsonb_build_object(opt.key, 'none');
            END IF;
        END LOOP;

        IF r.avatar = jsonb_build_object('version', 1, 'style', 'lorelei', 'options', opts) THEN
            UPDATE users.player_profiles SET avatar = NULL WHERE player_id = r.player_id;
        END IF;
    END LOOP;
END
$$;
