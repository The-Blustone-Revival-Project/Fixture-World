// SPDX-License-Identifier: GPL-3.0-only

// Sunday is 0, as in lobby/GetAbyss.target_day. These are the ordered
// selector panels. The panel key and the map artwork have different names.
const crystal = 'local_metron_crystal';
const fragment = 'local_metron_fragment';
const materials = (kind, third = crystal) =>
  ['local_skill_' + kind + '_low', 'local_skill_' + kind + '_high', third];
// The selector reuses the ice illustration for Metron. The stage maps
// have independent artwork. Type 3 selects the zero-based RD layouts.
const maps = [
  ['Cryogenic', 'UI_SP_ST01', [0, 1, 4], materials('shell')],
  ['Electric',  'UI_SP_ST03', [0, 2, 5], materials('metal')],
  ['Volcanic',  'UI_SP_ST02', [0, 3, 6], materials('flamestone')],
  ['Golden',    'UI_SP_ST04', [0, 1, 3, 5], materials('herb', 'RP1')],
  ['Metron',    'UI_SP_ST01', [0, 2, 4, 6], [fragment, fragment, fragment]],
];

// Retain the practice encounters and their real monster references. Only
// the encounter IDs belong to the new area. Balance remains provisional.
function encounter(data, base, id) {
  const template = data.GetTargetStageMonster[base.id];
  const waves = template.wave_list.map(wave => wave.map(unit => {
    for (const ref of [unit.ref_id, ...(unit.show_thumbnail ?? []), ...(template.show_thumbnail ?? [])]) {
      if (!Object.hasOwn(data.GetMonster, ref)) throw Error('Unresolved monster ' + ref + ' in ' + id);
    }
    return {...unit, _id: unit._id.replace(base.id, id)};
  }));
  return {...template, _id: waves, wave_list: waves};
}

export function addAbysses(data) {
  data.GetAbyss.list = [];
  data.GetAbyss.reset_price = [];
  for (const [index, [name, panel, days, preview]] of maps.entries()) {
    const area = 'Z90' + index;
    const title = name + ' Abyss';
    const links = [];
    // Metron repeats one icon in all three preview slots. Grant one stack.
    // Golden pays the RP1 entry through the stage's gold field.
    const items = [...new Set(preview.filter(ref => ref !== 'RP1'))];
    for (let serial = 1; serial <= 8; serial++) {
      const base = data.GetStage[9 + serial];
      const id = 'a_0' + (index + 1) + '_0' + serial;
      data.GetStage.push({...base, id, ap_cost: 5, gold: preview.includes('RP1') ? 100 * serial : 0,
        character_exp: 50, group_exp: 0, title: title + ' ' + serial, item: items,
        begin_dialog_id: '', end_dialog_id: '', story_id: ''});
      data.GetTargetStageMonster[id] = encounter(data, base, id);
      links.push({area_id: area, stage_id: id, serial});
    }
    // Chest claims have their own three thresholds, independent of the
    // number of battle markers. Retain the existing Cryogenic thresholds.
    const chests = [1, 2, 3].map(tier => ({
      area_id: area, achieve_cnt: tier * 3, gold: tier * 100, free_iap: 0, iap: 0,
      item_list: [], card_list: [],
    }));
    data.GetArea.area.push({id: area, type: 3, serial: index, title, desc: 'Training materials',
      level_limit: 0, dialog_id: '', resource_id: 'ST90' + index + 'BG', explore_id: area,
      stage: links, achieve_reward: chests});
    data.GetArea.stage.push(...links);
    data.GetArea.achieve_reward.push(...chests.map(row => ({...row, item_list: '[]', card_list: '[]'})));
    data.GetAbyss.list.push({id: area, area_id: area, valid_day: JSON.stringify(days), try_cnt: 3,
      reset_cnt: 1, res_id: panel, reward_id_1: preview[0], reward_id_2: preview[1], reward_id_3: preview[2]});
    data.GetAbyss.reset_price.push({id: area, cnt: 1, price_type: 2, price: 500});
  }
}
