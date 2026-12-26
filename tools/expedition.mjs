// SPDX-License-Identifier: GPL-3.0-only
import { hash } from 'node:crypto';

// The client has its own layouts for the fifty destinations. The reference
// input ends at Gray Valley. The rest are fixture names with an existing
// region as a source of compatible scenery, enemy art and encounter timing.
const frontier = [
  ['Driftwood Pass', 13], ['Mirror Lake', 15], ['Cinder Ridge', 14],
  ['Cloudfall', 10], ['Foxglove Wood', 12], ['The Hollow', 5],
  ['Winterwatch', 16], ['Shattered Ice', 9], ['Ember Steps', 11],
  ['Frostwind Peak', 10], ['Silverwood', 7], ['Ashen Trail', 8],
  ['Whispering Pines', 18], ['The Narrows', 15], ['Quartz Grotto', 5],
  ['Moonlit Shelf', 19], ['Raven Bluff', 17], ['Birch Hollow', 13],
  ['Northern Lights', 12], ['Whitewater Reach', 9], ['Lost Observatory', 10],
  ['Sunken Quarry', 5], ['Burning Horizon', 14], ['Starling Wood', 16],
  ['Winterglass', 15], ['Duskwood', 19], ['Ironwood Pass', 18],
  ['The Last Beacon', 11], ['Skybreak Glacier', 9], ['Celestial Ridge', 17], ['Crown of Midgard', 10],
];

const pad = n => String(n).padStart(2, '0');
const areaKey = n => 'Z' + String(n).padStart(3, '0');

// Reuse monster definitions, but give every spawn its own encounter ID.
export function encounter(data, base, id) {
  const template = data.GetTargetStageMonster[base.id];
  const waves = template.wave_list.map(wave => wave.map(unit => {
    for (const ref of [unit.ref_id, ...(unit.show_thumbnail ?? []), ...(template.show_thumbnail ?? [])]) {
      if (!Object.hasOwn(data.GetMonster, ref)) throw Error('Unresolved monster ' + ref + ' in ' + id);
    }
    return {...unit, _id: unit._id.replace(base.id, id)};
  }));
  return {...template, _id: waves, wave_list: waves};
}

// Deal each tier without replacement. A stable shuffle per deck lets the
// client cache the preview and lets a restarted server pay the same prize.
function deal(pool, tier, index) {
  const deck = Math.floor(index / pool.length);
  const seed = 'cruise-v1/' + tier + '/' + deck + '/';
  return pool.map(([id, qty]) => ({id, qty, key: hash('sha256', seed + id)}))
    .sort((a, b) => a.key < b.key ? -1 : a.key > b.key ? 1 : 0)[index % pool.length];
}

function prizes(serial) {
  const band = Math.floor(serial / 10);
  const pools = [
    [['local_toolbox_basic', 20 + band * 5], ['AIRSHIP_TICKET', 4 + band],
     ['LU003', 5 + band], ['local_metron_fragment', 10 + band * 2]],
    [['local_toolbox_advanced', 6 + band], ['local_metron_crystal', 2 + band],
     ['local_element_fire_material', 4 + band], ['local_element_ice_material', 4 + band],
     ['local_element_lightning_material', 4 + band]],
    [['GC2', 1], ['GC7', 1], ['GC8', 1], ['GC11', 1], ['GC10', 1]],
  ];
  return pools.map((pool, tier) => {
    const {id, qty} = deal(pool, tier, serial - 5);
    return {area_id: areaKey(serial), achieve_cnt: 10 * (tier + 1),
      gold: tier === 2 ? 0 : (1500 + 500 * band) * (tier + 1),
      free_iap: tier === 2 ? 30 : 0, iap: 0,
      item_list: [{id, qty}], card_list: []};
  });
}

export function addCruise(data, source) {
  if (source.area.length !== 20 || data.GetStage.length !== 190 || frontier.length !== 31)
    throw Error('Expected 19 reference regions and 31 extension maps');

  const areas = source.area.slice(1).map(row => {
    const id = areaKey(row.serial);
    // Keep the onboarding economy and the original one-off ticket grants.
    const rewards = row.serial > 4 ? prizes(row.serial) : row.achieve_reward.map(r => ({
      ...r, area_id: id,
      // Currency has its own preview field. Including an item would draw it twice.
      item_list: r.item_list.filter(it => it.id !== 'RP1' && it.id !== 'FMD1'),
    }));
    return {...row, id, stage: row.stage.map(link => ({...link, area_id: id})), achieve_reward: rewards};
  });
  for (const [serial, tier, id] of [[3, 0, 'GC1'], [3, 2, 'GC11'], [4, 0, 'GC11'], [4, 1, 'GC6']]) {
    areas[serial - 1].achieve_reward[tier].item_list.push({id, qty: 1});
  }

  for (const [title, sourceSerial] of frontier) {
    const serial = areas.length + 1;
    const region = areas[sourceSerial - 1];
    const stage = region.stage.map(link => {
      const ordinal = (serial - 1) * 10 + link.serial;
      const base = data.GetStage[(sourceSerial - 1) * 10 + link.serial - 1];
      const id = 'n_' + pad(serial) + '_' + pad(link.serial);
      // Keep the last region's fuel cost and experience. Strength and
      // Rupees beyond 190 are provisional, as are the repeated enemies.
      data.GetStage.push({...base, id, title: 'Area ' + ordinal, ap_cost: 12,
        group_exp: 30, character_exp: 320, power: 800 * ordinal,
        gold: 1660 + 30 * (serial - 19), story_id: '', begin_dialog_id: '', end_dialog_id: ''});
      data.GetTargetStageMonster[id] = encounter(data, base, id);
      return {area_id: areaKey(serial), stage_id: id, serial: link.serial};
    });
    areas.push({...region, id: areaKey(serial), title, serial, stage, achieve_reward: prizes(serial)});
  }

  // The selector hides Z000. PA_MAP0 has only four tutorial markers.
  // A stage ID must point to just one area. Otherwise the client can
  // return to the hidden map after a regular victory and underflow its
  // marker numbers. Guided IDs share the corresponding battle and save.
  const guided = areas[0].stage.slice(0, 4).map(link => {
    const base = data.GetStage[link.serial - 1];
    const id = 't_00_' + pad(link.serial);
    data.GetStage.push({...base, id});
    data.GetTargetStageMonster[id] = encounter(data, base, id);
    return {area_id: 'Z000', serial: link.serial, stage_id: id};
  });
  const tutorial = {...areas[0], id: 'Z000', serial: 0, achieve_reward: [], stage: guided};
  data.GetArea = {
    area: [tutorial, ...areas],
    stage: [...areas.flatMap(a => a.stage), ...tutorial.stage],
    achieve_reward: areas.flatMap(a => a.achieve_reward.map(r => ({
      ...r, item_list: JSON.stringify(r.item_list), card_list: JSON.stringify(r.card_list),
    }))),
  };
}
