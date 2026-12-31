// Local 流亡估價師 patch applied on packages/calc/src/setupTreeCollection.ts
// (replace the upstream "Endgame campaign resistance penalties" block).
// Act 1 (level<16) 0, Act 2 −10, Act 3 −20, Act 4 −30, Act 5 54–59 −40,
// Act 5/6 60–64 −50, maps 65+ −60. Chaos has no campaign penalty.
// Campaign Quest +10 applies only at level 65+ when no quest-reward nodes.

const rawResistPenalty = build.config.rawInputs?.resistancePenalty;
const chapterResistPenalty =
  build.level < 16 ? 0 : build.level < 31 ? -10 : build.level < 45 ? -20 : build.level < 54 ? -30 : build.level < 60 ? -40 : build.level < 65 ? -50 : -60;
const resistPenalty =
  typeof rawResistPenalty === 'number' && Number.isFinite(rawResistPenalty)
    ? rawResistPenalty
    : build.game === 'poe2'
      ? chapterResistPenalty
      : ruleset.endgameResistPenalty;
