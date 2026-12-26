// SPDX-License-Identifier: GPL-3.0-only
// Fixture balance, shared by the client and the server. The veteran thresholds
// extend the starter table's 1,000 XP step. Rank zero is the unranked row.
const veteranTiers = [
  ['Beginner', 0],
  ['Professional', 5],
  ['Expert', 10],
  ['Guru', 15],
  ['Legendary', 20],
];

export function activityBenefits(levels) {
  const vip = [{...levels.vip[0], title: 'Unranked'}];
  for (const [name, fuel] of veteranTiers) {
    for (let rank = 1; rank <= 3; rank++) {
      // Retain the starter dispatch benefit at every level. The client
      // searches earlier levels for the latest fuel upgrade.
      const benefit = levels.vip[1].benefit.filter(b => b.benefit_id !== 'UPGRADE_REWARD_ACTIVITY_SUPPLY_AP');
      if (rank === 1 && fuel > 0) {
        benefit.push({
          benefit_id: 'UPGRADE_REWARD_ACTIVITY_SUPPLY_AP', type: 0,
          title: 'Activity Supply', desc: 'Extra fuel per delivery', param: String(fuel),
        });
      }
      vip.push({min_exp: vip.length * 1000, title: name + ' ' + rank, benefit});
    }
  }
  return {
    GetLevel: {...levels, vip},
    // The final threshold is provisional. AP is an additive supply benefit.
    // Level-up costs use per-thousand multipliers.
    GetGuildLevelBenefits: [0, 1000, 5000, 10000, 15000].map((contribution, level) => ({
      level, contribution, ap: level, equipment_level_up: 1000,
      gem_level_up: 1000, traning: 1000, intrust: 1000,
    })),
    GetGuildLevelBenefitsStr: {
      ap: 'Activity Supply fuel', equipment_level_up: 'Equipment training',
      gem_level_up: 'Jewel polishing', traning: 'Training', intrust: 'Dispatch',
    },
  };
}
