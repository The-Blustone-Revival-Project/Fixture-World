// SPDX-License-Identifier: GPL-3.0-only
// Read only static reference definitions from the pinned community checkout.
// Node 24 resolves its TypeScript locally. Never import state, handlers or server.
import { registerHooks } from 'node:module';
import { readdirSync, readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { sep } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { execFileSync } from 'node:child_process';
const root = process.env.FIXTURE_COMMUNITY
  ? pathToFileURL(process.env.FIXTURE_COMMUNITY + sep)
  : new URL('../../bluestone-api/Blustone-Server/', import.meta.url);
const lock = JSON.parse(readFileSync(new URL('../references/sources.lock.json',import.meta.url)));
if (execFileSync('git',['-C',fileURLToPath(root),'rev-parse','HEAD'],{encoding:'utf8'}).trim() !== lock.sources.community_server.commit)
  throw Error('Review reference checkout against sources.lock.json');
for (const key of Object.keys(process.env)) if (key.startsWith('BLUSTONE_')) delete process.env[key];
registerHooks({resolve(name, context, next) {
  if (name.startsWith('./') && name.endsWith('.js') && context.parentURL.startsWith(root.href)) {
    if (['./server.js','./state.js','./routes.js','./game-routes.js'].includes(name)) throw Error(name);
    name = name.slice(0,-3) + '.ts';
  }
  return next(name, context);
}});
process.env.BLUSTONE_PACKAGE_DIR = process.argv[2];
const b = await import(new URL('src/bootstrap.ts',root));
const t = await import(new URL('src/training.ts',root));
const table = name => import(new URL('src/'+name+'.ts', root));
const gems = await table('jewel-mine');
const jewelPools = (rank,price_type,mile=0)=>gems.jewelMineReferences()
  .filter(r=>r.target===1 && r.rank===rank)
  .map(({res_id,set_effect_id})=>({price_type,pool_id:set_effect_id,res_id,effect_id:set_effect_id,mile}));
const gym = await table('hunter-progression');
const upgrades = await table('revival-services');
const shop = await table('market-stock');
const boutique = await table('boutique');
const config = JSON.parse(readFileSync(new URL('config/game-data.json',root))).env;
const terms = name => JSON.parse(config['BLUSTONE_'+name+'_JSON']);
const {effect,src} = gym.ordinaryTranscendenceCandidate();
const traceTable = await table('hunter-traces');
const inventory = traceTable.itemReference();
const items = [...inventory.item, ...shop.marketItemReferences(),boutique.boutiqueItemReference(),
  ...traceTable.EPISODE_COUPON_DISPLAY_REFERENCES];
// Unidentified S01 materials are collectible only. Use the recovered wire ID
// as the label until localized item definitions have been verified.
for (const id of ['GC3','GC4','OV1','CERUM01','CERUM02','CERUM03','SK13','SK23','SK33','SK43']) {
  if (!items.some(row=>row.id===id)) items.push({id,name:id,thumbnail_id:'IT_CO',
    desc:'Season 1 mission reward',rank:1,use_type:0,effect:'',sell_price:0,collect_qty:0});
}
// The Supply detail popup reads pool_id from the embedded effect JSON.
items.push({id:'local_summit_box',name:'Summit supplies',thumbnail_id:'IT_CO',
  desc:'Receive one of the listed rewards.',rank:1,use_type:30,
  effect:JSON.stringify({pool_id:'local_summit'}),sell_price:0,collect_qty:0});
// GetNewbieSupply resolves the AP/BP currency previews through these IDs.
for (const [id,kind] of [['AP1','local_ap'],['BP1','local_bp']]) {
  const row=items.find(x=>x.id===kind);
  if (!row) throw Error('Missing '+kind);
  if (!items.some(x=>x.id===id)) items.push({...row,id,use_type:0,effect:''});
}
// CSRSceneLottery resolves the trace collection ticket by GC1. STP1 belongs
// to targeted Search. They must not share a balance.
items.push({id:'GC1',name:'Trace collection request',rank:1,thumbnail_id:'IT_HQ_S',
  desc:'Use at Recruit to collect hunter traces.',use_type:0,effect:'',collect_qty:0,sell_price:0});
// The captain profile reads the GC6 count independently of advancement tickets.
items.push({id:'GC6',name:'Veteran ticket',rank:1,thumbnail_id:'IT_HQ_S',
  desc:'Gift to a captain from their profile.',use_type:0,effect:'',collect_qty:0,sell_price:0});
// CSRPopUpIAPQuickRankUp refreshes the matching ticket even when none is owned.
for (const [id,rank] of [['SU1',3],['SU2',4]]) {
  if (!items.some(row=>row.id===id)) items.push({id,name:rank+'-star advancement ticket',
    desc:'Advance a natural '+rank+'-star hunter by one rank.',thumbnail_id:'IT_CO',
    rank:1,use_type:0,effect:'',collect_qty:0,sell_price:0});
}
if (!items.some(x=>x.id==='local_rupee_coupon')) items.push({id:'local_rupee_coupon',name:'Rupee coupon',
  desc:'Sell at the Tool Shop for 100 rupees.',thumbnail_id:'IT_CO',rank:1,use_type:5,effect:'',sell_price:100,collect_qty:0});
items.push(...terms("FISHING_ITEMS"),{id:"LU003",name:"High-quality bait",desc:"Practice bait",
  thumbnail_id:"BAIT02_L",rank:1,use_type:0,effect:"",sell_price:0,collect_qty:0});
const available = process.env.BLUSTONE_PACKAGE_NAMES;
process.env.BLUSTONE_PACKAGE_NAMES = readdirSync(process.argv[2]).join(',');
const skin = boutique.boutiqueReference();
process.env.BLUSTONE_PACKAGE_NAMES = available;

// Currency is already projected in gold and free_iap. The reward popup
// draws these fields alongside item_list so avoid duplicate preview icons.
const chest = row => {
  const item_list=row.item_list.filter(item =>
    !(item.id==="RP1" && row.gold===item.qty) && !(item.id==="FMD1" && row.free_iap===item.qty));
  return {...row,item_list};
};
const fishingPolicy = terms("FISHING_CAST_POLICY");
const bait = {item_id:"LU003",buy_limit:3,provide_qty:10,type:1,ticket_ref_id:"",ticket_qty:0,
  price_list:[1,2,3].map(buy_cnt=>({price_type:1,buy_cnt,price:6}))};
// The episode actors have fixed effects. Training needs a value that changes
// between levels. Use the common -1500/-20 and 120/1.6 progression as a
// synthetic fallback only when this entire slot has no growth of its own.
function trainingSkill(slot) {
  const effects = slot.effect;
  if (!effects.length || effects.some(e=>e.up_number || e.duration_up)) return slot;
  // Keep proc flags and sentinel values intact. Scale an ordinary magnitude,
  // or extend a timed control effect by 10 ms per level.
  const numeric = effects.find(e=>e.effect_type===1 && e.target_stat===1 && e.base_number)
    ?? effects.find(e=>e.target_stat>=2 && e.target_stat<=14 &&
      Math.abs(e.base_number)>=1 && Math.abs(e.base_number)<60);
  const target = numeric ?? effects.find(e=>e.duration>0 && e.target_stat!==17)
    ?? effects.find(e=>e.duration>0);
  if (!target) throw Error('No trainable effect on '+slot.name);
  const delta = numeric ? {up_number:Number((numeric.base_number/75).toFixed(3))} : {duration_up:10};
  return {...slot,effect:effects.map(e=>e===target?{...e,...delta}:e)};
}
const data = {
  GetSkinRef:skin,
  Fishing:{...terms("FISHING_CATALOGUE"),casts:fishingPolicy.contexts.map(c=>
    ({...c,settlement:fishingPolicy.on_win,outcomes:c.outcomes.filter(r=>r.grade===c.cast_dist)}))},
  Explore:(await table("hunter-search")).hunterSearchReference(),
  Blitz:(await table("guild-blitz")).blitzReference(Date.UTC(2026,0,5)),
  GetAbyss:(await table('search-helpers')).searchHelperReference(),
  GetBattle:{...(await table('arena')).arenaReference(), maintenance:0,battle_server_maintenance:0,
    server_maintenance:0,on_tutorial:0,state:0,battle:[],battle_info:[]},
  GetCardAwaken:gym.awakeningReference(b.starterReference),
  GetCardOvercome:{effect,src},
  GetCardEquipmentLevelUpPrice:upgrades.revivalEquipmentLevelPrices(),
  GetCardEquipmentRankUpPrice:upgrades.revivalEquipmentRankPrices(),
  GetShop:shop.marketReference(),
  GetItem:{item:[...new Map(items.map(row=>[row.id,row])).values()],
           trace:[...inventory.trace,...shop.marketTraceSources()],global_item:[...inventory.global_item,bait]},
  GetNpc:{base:[['N001','Lana'],['N006','Gullveig'],['N007','Schumann'],['N008','Clara']].map(([id,name])=>
    ({id,resource_id:id,thumbnail_id:id+'_TH',name,desc:''})),dialog:[]},
  GetGacha:{ad:[],gacha:[{type:1,price:30,bundle_price:300,title:'Recruit',desc:'',ticket_id:'',ticket_qty:0}],
            mileage:{max_point:100,list:[
              {point:50,res_id:'IT_HQ_S',item_list:[{id:'GC2',qty:1}]},
              {point:100,res_id:'IT_3HQ_S',item_list:[{id:'GC8',qty:1}]}
            ]},bonus:[]},
  GetMileageGemGacha:[10,30,50].flatMap((mile,i)=>jewelPools(i+3,0,mile)),
  // CSRAchieve::RequestReward2 reserves type 3 for linear missions.
  GetRefList:[
    [2,'fixture_expedition','First expedition','Complete one stage.',50],
    [1,'TODAY_QUEST','Daily goals','Collect the daily expedition reward.',100],
  ].map(([type,id,title,desc,gold],index)=>({type,id,title,desc,npc_id:'N001',
    desc_noti:'',serial:index+1,target_val:1,option_val:0,go_to:'',
    reward:JSON.stringify({vip_exp:0,ap:0,bp:0,gold,honor:0,exp:0,free_iap:0,iap:0,item_list:[],card_list:[]})})),
  GetGem:gems.jewelMineReferences(), GetGemCombinationEffect:gems.jewelMineCombinations(),
  GetGemLevelUpPrice:gems.jewelMineLevelPrices(), GetGemSellPrice:gems.jewelMineSalePrices(),
  // Preserve the four supplied levels and fill the intervening prices.
  GetGemDisassemblePrice:Array.from({length:15}, (_,i)=>i+1).flatMap(level=>
    [1,2].map(price_type=>terms('GEM_DISASSEMBLE_PRICES').find(r=>r.level===level && r.price_type===price_type) ??
      {level,price_type,price:price_type===1 ? Math.floor(5*level/2) : 2500*level})),
  GetDailyFreeGemGacha:jewelPools(1,0),
  GetPaidGemGacha:jewelPools(3,1),
  GetGuildPrices:terms('GUILD_ACTION_PRICES'),
  GetGuildLevelBenefits:[0,1000,5000,10000].map((contribution,level)=>({
    // Mode 1 prices use per-thousand multipliers. AP is an additive benefit.
    level,contribution,ap:level,equipment_level_up:1000,gem_level_up:1000,traning:1000,intrust:1000
  })),
  GetGuildContributionPoints:terms('GUILD_CONTRIBUTION_POINTS'),
  GetGuildLevelBenefitsStr:{ap:'Fuel capacity',equipment_level_up:'Equipment training',gem_level_up:'Jewel polishing',traning:'Training',intrust:'Dispatch'},
  GetGuildContributionReward:[{contribution:100,reward:{gold:100,ap:0,item_list:[]}}],
  GetCard:b.starterReference.map(c=>({...c,skill:c.skill.map(trainingSkill)})), GetLevel:b.starterLevels,
  GetStage:[...b.starterStages.stage,(await table('arena')).arenaStageReference()],
  GetCardBook:b.starterBookReference.filter(r=>r.target_cnt===0).flatMap(row=>{
    // FindCardBook uses lower_bound. A count above the last entry leaves
    // SetRole without a current row even if the role itself was present.
    // Each published reference can contribute at most one bundle.
    const count=b.starterReference.filter(c=>!row.card_role || c.base.role===row.card_role).length;
    return Array.from({length:count+1},(_,target_cnt)=>({...row,target_cnt}));
  }), GetCardRankUp:t.rankUpRows, GetCardEnhancePrice:t.trainingPrices,
  GetMonster:b.starterMonsterTable, GetTargetStageMonster:b.starterStageMonstersByStageId,
  GetArea:{...b.starterAreas,
    area:b.starterAreas.area.map(area=>({...area,achieve_reward:area.achieve_reward.map(chest)})),
    achieve_reward:b.starterAreas.achieve_reward.map(chest).map(row=>({
    ...row,item_list:JSON.stringify(row.item_list),card_list:JSON.stringify(row.card_list)
  }))}
};

// Single local Fight Club payout, restricted to guests with a win last week.
data.GetBattle.weekly_reward[0].honor=50;

// CSRSceneMgr selects Z000 in the guided map. Empty areas count as cleared
// in CSRPlayData::IsClearArea. Keep stage IDs and the serial-zero origin.
const areaKeys = new Map(data.GetArea.area.filter(row=>row.serial>0).map(row=>
 [row.id,"Z"+String(row.serial-1).padStart(3,"0")]));
function areaProjection(row) {
 if(Array.isArray(row)) return row.map(areaProjection);
 if(!row || typeof row !== "object") return row;
 return Object.fromEntries(Object.entries(row).map(([k,v])=>
   [k, (k==="area_id"||k==="id") && areaKeys.has(v) ? areaKeys.get(v) : areaProjection(v)]));
}
data.GetArea=areaProjection(data.GetArea);
// The Fight Club scene preloads the stage even though BattleStart supplies
// the opposing formation. No expedition enemies belong to a player match.
data.GetTargetStageMonster[(await table('arena')).ARENA_STAGE_ID]={
  _id:[],wave_list:[],show_thumbnail:[]
};
for (const [key,count,id] of [['Z002',10,'GC1'],['Z002',30,'GC11'],['Z003',10,'GC11'],['Z003',20,'GC6']]) {
  const area=data.GetArea.area.find(row=>row.id===key);
  const reward=area.achieve_reward.find(row=>row.achieve_cnt===count);
  reward.item_list.push({id,qty:1});
  data.GetArea.achieve_reward.find(row=>row.area_id===key && row.achieve_cnt===count).item_list=
    JSON.stringify(reward.item_list);
}
const dir = new URL('../.local/reference/',import.meta.url);
const itemIds = new Set(data.GetItem.item.map(x=>x.id));
const searchStages = await table('search-stage');
const targeted = await table('targeted-search');
const searchIds = [searchStages.SEARCH_STAGE_ID, ...targeted.TARGETED_SEARCH_TIERS];
// The Search script names Lapis and selects node 017. Use her actual
// published card and trace definitions, keeping just one target on the map.
const lesson = data.Explore.ref.find(r=>r.id==='017');
const lapis = data.GetItem.item.find(r=>r.use_type===3 && r.effect==='017');
if(!lesson || !lapis || !data.GetCard.some(r=>r.base.id==='017')) throw Error('Missing Lapis references');
data.Explore.ref=data.Explore.ref.filter(r=>r.target_card_id!=='017');
lesson.target_card_id='017';
lesson.period=86400;
// One guided search pays ten Lapis traces. The lesson immediately asks
// the player to exchange them, with no second attempt available.
lapis.collect_qty=10;
data.GetTargetStageMonster={...data.GetTargetStageMonster};
// Separate Abyss area. Keep the expedition order intact and give the
// practice waves distinct IDs even when they use familiar opponents.
const drops=['local_skill_metal_low','local_skill_shell_low','local_skill_metal_mid'];
const abyssLinks=[];
for (let i=1;i<=3;i++) {
  const base=data.GetStage[9+i];
  const id='a_01_0'+i;
  data.GetStage.push({...base,id,ap_cost:5,gold:100*i,character_exp:50,group_exp:0,
    title:'Abyss '+i,item:drops.slice(0,i),begin_dialog_id:'',end_dialog_id:'',story_id:''});
  const template=data.GetTargetStageMonster[base.id];
  const waves=template.wave_list.map(wave=>wave.map(unit=>{
    for(const ref of [unit.ref_id,...(unit.show_thumbnail??[]),...(template.show_thumbnail??[])]) {
      if(!Object.hasOwn(data.GetMonster,ref)) throw Error('Unresolved monster '+ref+' in '+id);
    }
    return {...unit,_id:unit._id.replace(base.id,id)};
  }));
  data.GetTargetStageMonster[id]={...template,_id:waves,wave_list:waves};
  abyssLinks.push({area_id:'Z900',stage_id:id,serial:i});
}
// UI_XML.db KO/SR_CHALLENGE/CH_SP_SE contains the PA_SP_Z900 panel.
const cavernChests=abyssLinks.map(({area_id,serial})=>({
  area_id,achieve_cnt:serial*3,gold:serial*100,free_iap:0,iap:0,item_list:[],card_list:[]
}));
data.GetArea.area.push({id:'Z900',type:2,serial:1,title:'Cryogenic Abyss',desc:'Training materials',
  level_limit:0,dialog_id:'',resource_id:'ST003BG',explore_id:'Z900',stage:abyssLinks,achieve_reward:cavernChests});
data.GetArea.stage.push(...abyssLinks);
data.GetArea.achieve_reward.push(...cavernChests.map(r=>({...r,item_list:'[]',card_list:'[]'})));
data.GetAbyss.list=[{id:'Z900',area_id:'Z900',valid_day:'[0,1,2,3,4,5,6]',try_cnt:3,reset_cnt:1,
  res_id:'Z900',reward_id_1:drops[0],reward_id_2:drops[1],reward_id_3:drops[2]}];
data.GetAbyss.reset_price=[{id:'Z900',cnt:1,price_type:2,price:500}];
for(const [index,id] of searchIds.entries()){
  // Keep the synthetic tiers in the same short format as the map stages.
  const wire=index===0?id:'s_0'+index+'_01';
  const stage=searchStages.searchStageReference(id);
  data.GetStage.push({...stage,id:wire});
  const waves=searchStages.searchStageMonsters(id).wave_list.map(group=>
    group.map(unit=>({...unit,_id:unit._id.replace(id,wire)})));
  data.GetTargetStageMonster[wire]={_id:waves,wave_list:waves};
  for(const r of data.Explore.ref) if(r.target_stage_id===id) r.target_stage_id=wire;
}
data.SearchTerms=Object.fromEntries(data.Explore.ref.map(r=>{
  const terms=targeted.targetedSearchTerms(r.id) ?? {
    traceId:lapis.id,boxes:[0,1],minOrdinal:10,
    waves:[{hp:100,atk:100},{hp:100,atk:100}]
  };
  if(!itemIds.has(terms.traceId)||!data.GetTargetStageMonster[r.target_stage_id])
    throw Error('Unresolved search target '+r.id);
  const item=data.GetItem.item.find(i=>i.id===terms.traceId);
  if(item.use_type!==3 || item.effect!==r.target_card_id || item.collect_qty<1)
    throw Error('Invalid Search trace '+r.id);
  item.desc='Collect '+item.collect_qty+' traces to recruit this Hunter.';
  item.sell_price=10*item.rank;
  return [r.id,{...terms,cardId:item.effect,rank:b.referenceRecruitRank(item.effect),
    collect:item.collect_qty,stage:r.target_stage_id,cost:r.cost,limit:r.max_play_cnt,
    power:data.GetStage.find(s=>s.id===r.target_stage_id).power}];
}));
for(const item of data.GetItem.item) {
  if(item.use_type===3 && item.desc.startsWith('Original trace'))
    item.desc='Hunter collection record.';
}
for(const stage of data.GetStage) for(const id of stage.item)
  if(!itemIds.has(id)) throw Error('Missing stage item '+id);
mkdirSync(dir,{recursive:true});
const mirage=terms("MIRAGE_POLICY");
if(mirage.stairs.length!==3 || mirage.stairs.some(stair=>stair.enemies.length!==1 ||
   !data.GetCard.some(card=>card.id===stair.enemies[0].ref_id &&
     card.stat.some(s=>s.rank===stair.enemies[0].rank && !s.awk_step))) || !itemIds.has("EM02"))
  throw Error('Invalid Mirage encounter');
writeFileSync(new URL('mirage.json',dir),JSON.stringify(mirage));
const episodes = await table('episode-progress');
const chapters = [...episodes.episodeChapters.values()].map(chapter => ({
  id: chapter.id,
  stories: episodes.episodeStoryIds(chapter),
  items: chapter.reward.item,
}));
if (chapters.length !== 18 || chapters.some(c => !c.stories.length || !c.items.length)) {
  throw new Error('Incomplete S01 episode graph');
}
writeFileSync(new URL('episodes.json',dir),JSON.stringify({ids:[...episodes.episodeIds],chapters}));
// Export both stock pages and their terms, never player counters. Keep the
// generated serial's low bits as the stable offer number within a shop.
const market=JSON.parse(readFileSync(new URL('resources/reference/balance/market-stock.json',root)));
const stock=shop.marketStock({economy_counters:{}},0).list.map(row=>{
  const spec=market.shops.find(s=>s.id===row.shop_id);
  const interval=row.refresh_datetime;
  const pages=[0,interval].map(seconds=>{
    const page=shop.marketStock({economy_counters:{}},seconds*1000).list.find(s=>s.shop_id===spec.id);
    return page.item_list.map(item=>{
      const offer=spec.offers.find(o=>o.itemId===item.item_id);
      const shared=market.sharedLimits[offer.sharedLimitId];
      const limits=offer.limits;
      if ((interval && limits.perIssuance!==1) || (!interval && limits.perIssuance)) throw Error('market issuance');
      return {...item, serial:item.serial%64, rank:market.items[item.item_id].naturalRank??0,
              daily:limits.perUtcDay??0, weekly:limits.perUtcWeek??0, monthly:limits.perUtcMonth??0,
              shared:shared && !shared.includesStandalone ? shared.perUtcDay : 0};
    });
  });
  return {id:spec.id,currency:spec.currency.id,interval,reset:spec.refresh.priceManda??0,pages};
});
writeFileSync(new URL('stock.json',dir),JSON.stringify(stock));
for (const [name, val] of Object.entries(data)) {
  if(!val || !Object.keys(val).length) throw Error('Missing '+name);
  writeFileSync(new URL(name+'.json',dir),JSON.stringify(val));
  console.log(name,Object.keys(val).length,JSON.stringify(val).length);
}
