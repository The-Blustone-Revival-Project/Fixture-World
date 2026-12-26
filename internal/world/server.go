// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bluestone-fixture-world/internal/diagnostics"
	"bluestone-fixture-world/internal/npc"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Server shares immutable reference tables across requests. Player state
// lives exclusively in Store. Load must finish before serving the first call.
type Server struct {
	abysses                            [abyssCount]abyssMap
	fuel                               fuelBenefits
	blitz                              blitzRules
	gear                               equipmentPrices
	training                           trainingCatalog
	searches                           map[string]searchOffer
	searchTargets                      map[string]bool
	registrationStart, registrationEnd int64
	strength                           hunterStats
	birth                              map[string]int
	itemPrices                         map[string]int
	rewards                            struct {
		Chests []Chest `json:"achieve_reward"`
	}
	Store           *Store
	quizLayoutReady bool
	Validate        Validate
	Log             *slog.Logger
	refs            map[string]json.RawMessage
	waves           map[string]json.RawMessage
	catalog         map[string]bool
	episodes        episodeCatalog
	stages          []Stage
	village         Village
	stock           []shelf
	ruins           mirageRef
}

// Load checks ownership against the pinned route catalog, then resolves the
// tables needed by those handlers. Refuse an incomplete or mismatched data set.
func (s *Server) Load(catalog, root string) error {
	var c struct {
		Operations []struct{ Path, Responsibility string }
	}
	raw, err := os.ReadFile(catalog)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	s.catalog = map[string]bool{}
	// Transport's route catalog assigns these mixed routes to game.
	// Their effects are on the local play data only.
	mixed := map[string]bool{"/world/UpdateReviewState": false, "/world/WatchAd": false, "/world/FinishAd": false}
	for _, op := range c.Operations {
		if _, found := mixed[op.Path]; found && op.Responsibility == "mixed_unresolved" {
			mixed[op.Path] = true
		}
		if op.Responsibility == "blustone_game" {
			s.catalog[op.Path] = true
		}
	}
	if len(s.catalog) != 226 {
		return errors.New("wrong guide version")
	}
	for path, present := range mixed {
		if !present {
			return errors.New("missing mixed route")
		}
		s.catalog[path] = true
	}
	// Optional compatibility report for the supplied diagnostic client.
	// A missing report must not advertise a popup with unknown controls.
	if gate, err := os.ReadFile(filepath.Join(root, "QuizLayout.json")); err == nil {
		if json.Unmarshal(gate, &s.quizLayoutReady) != nil {
			return errors.New("invalid Supply quiz layout report")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	s.refs = map[string]json.RawMessage{}
	raw, err = os.ReadFile(filepath.Join(root, "SearchTerms.json"))
	if err != nil || json.Unmarshal(raw, &s.searches) != nil || len(s.searches) == 0 {
		return errors.New("missing Search offers")
	}
	for name, target := range map[string]any{"Fishing": &s.village.Fishing, "Blitz": &s.village.Blitz, "Explore": &s.village.Explore, "episodes": &s.episodes, "stock": &s.stock, "mirage": &s.ruins} {
		data, e := os.ReadFile(filepath.Join(root, name+".json"))
		if e != nil || json.Unmarshal(data, target) != nil {
			return fmt.Errorf("missing %s", name)
		}
	}
	var schedule struct {
		GVG struct {
			Start int64 `json:"register_begin_dtm"`
			End   int64 `json:"matching_begin_dtm"`
			Next  int64 `json:"next_gvg_dtm"`
		}
	}
	if err := json.Unmarshal(s.village.Blitz, &schedule); err != nil {
		return err
	}
	cal := schedule.GVG
	s.registrationStart = 604800 + cal.Start + 1 - cal.Next
	s.registrationEnd = 604800 + cal.End + 1 - cal.Next
	if s.registrationStart < 0 || s.registrationStart >= s.registrationEnd || s.registrationEnd >= 604800 {
		return errors.New("invalid Blitz schedule")
	}
	for path := range s.catalog {
		if !strings.HasPrefix(path, "/reference/") && path != "/dailyquest/GetRefList" {
			continue
		}
		name := filepath.Base(path)
		switch name {
		case "GetScenario", "GetDialog":
			continue // Linked rows are generated from the same in-process catalog.
		case "V2_GetSupply":
			s.refs[path], err = json.Marshal(supplyReference())
			if err != nil {
				return err
			}
			continue
		case "GetExtra", "GetCardChain":
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, name+".json"))
		if err != nil || !json.Valid(data) || !s.catalog[path] {
			return fmt.Errorf("invalid reference %s", name)
		}
		if name == "GetTargetStageMonster" {
			if err = json.Unmarshal(data, &s.waves); err != nil {
				return err
			}
		} else {
			s.refs[path] = data
			if name == "GetCard" {
				s.birth = map[string]int{}
				if s.strength, err = readHunterStats(data, s.birth); err != nil {
					return err
				}
			}
			if name == "GetSkinRef" {
				s.refs[path], err = priceOutfits(data)
				if err != nil {
					return err
				}
			}
			if name == "GetItem" {
				if !validRefillCatalog(data) {
					return errors.New("invalid refill catalog")
				}
				var catalog struct {
					Item []struct {
						ID    string
						Price int `json:"sell_price"`
					}
				}
				if json.Unmarshal(data, &catalog) != nil || len(catalog.Item) == 0 {
					return errors.New("invalid item catalog")
				}
				s.itemPrices = make(map[string]int, len(catalog.Item))
				for _, r := range catalog.Item {
					if _, dup := s.itemPrices[r.ID]; dup || r.ID == "" || r.Price < 0 {
						return errors.New("invalid item price")
					}
					s.itemPrices[r.ID] = r.Price
				}
			}
			if name == "GetArea" {
				if json.Unmarshal(data, &s.rewards) != nil || len(s.rewards.Chests) != (areaCount+abyssCount)*3 {
					return errors.New("invalid chest data")
				}
			}
			if name == "GetStage" {
				if err = json.Unmarshal(data, &s.stages); err != nil || len(s.stages) < stageCount {
					return errors.New("invalid stage data")
				}
				for i, st := range s.stages[:stageCount] {
					if st.ID != stageID(i+1) || st.Cost <= 0 {
						return errors.New("wrong expedition stage")
					}
				}
			}
		}
	}
	if len(s.stages) < stageCount || len(s.rewards.Chests) != 3*(areaCount+abyssCount) {
		return errors.New("missing expedition data")
	}
	if err := s.linkStories(root); err != nil {
		return err
	}
	if s.fuel, err = loadFuelBenefits(s.refs); err != nil {
		return err
	}
	if err := s.training.load(s.refs, s.itemPrices); err != nil {
		return err
	}
	if err := s.training.advanced.load(s); err != nil {
		return err
	}
	if !s.gear.load(s.refs, s.itemPrices) {
		return errors.New("invalid equipment prices")
	}
	if !s.village.validFishing(s.itemPrices) {
		return errors.New("invalid fishing references")
	}
	if err := s.blitz.load(s); err != nil {
		return err
	}
	if !s.ruins.valid(s) {
		return errors.New("invalid Mirage references")
	}
	for i, reward := range dailySignIn {
		if _, exists := s.itemPrices[reward.Ref]; !exists || reward.Qty <= 0 {
			return fmt.Errorf("invalid daily sign-in reward for day %d", i+1)
		}
	}
	for _, chapter := range s.episodes.Chapters {
		for _, item := range chapter.Items {
			if _, exists := s.itemPrices[item.Ref]; !exists || item.Qty <= 0 {
				return fmt.Errorf("invalid reward for %s", chapter.ID)
			}
		}
	}
	for _, offer := range s.searches {
		if !offer.valid(s) {
			return errors.New("invalid Search terms")
		}
	}
	if err := s.loadAbysses(); err != nil {
		return err
	}
	if err := s.loadSearchMap(); err != nil {
		return err
	}
	for i, st := range s.stages[:stageCount] {
		if len(s.waves[st.ID]) == 0 {
			return errors.New("missing expedition wave")
		}
		if i%10 == 0 {
			for j := 0; j < 3; j++ {
				chest := s.rewards.Chests[(i/10)*3+j]
				if chest.Area != areaID(i/10) || chest.Count != 10*(j+1) || chest.Gold < 0 || chest.Free < 0 {
					return errors.New("wrong expedition rewards")
				}
			}
		}
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if !s.catalog[path] || r.Method != "POST" {
		diagnostics.UnknownGame(r)
		http.Error(w, "unknown game operation", 501)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	diagnostics.Game(r, path)
	diagnostics.Annotate(r, "form")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if r.URL.RawQuery != "" || r.ParseForm() != nil {
		http.Error(w, "bad form", 400)
		return
	}
	reply := s.handle(r)
	// Rejection text is supplied by fixed game rules. Only log a bounded
	// category. Never log the form, credentials or an arbitrary reply.
	code := reply.Code
	if code == 0 {
		code = 14
	}
	diagnostics.Annotate(r, "reply", "result_code", code)
	if reply.Code == 2001 {
		if obj, ok := reply.Data.(Object); ok {
			if reason, ok := obj["error"].(string); ok && len(reason) <= 100 {
				diagnostics.Annotate(r, "rejected", "reason", reason)
			}
		}
	}
	if reply.Code == 0 {
		w.WriteHeader(501)
		reply = Reply{14, Object{"error": "fixture_endpoint_not_implemented"}}
	}
	_ = json.NewEncoder(w).Encode(reply)
}
func (s *Server) handle(r *http.Request) Reply {
	f := r.PostForm
	for _, v := range f {
		if len(v) != 1 {
			return reject("ambiguous field")
		}
	}
	id, err := strconv.ParseUint(f.Get("pvid"), 10, 32)
	otp := f.Get("otp")
	if !f.Has("otp") && r.URL.Path == equipmentPromotion && equipmentBinding(r.Context()) == "" {
		diagnostics.Annotate(r, "validation", "failure", "missing_session_binding")
	}
	omitted := !f.Has("otp") && r.URL.Path == equipmentPromotion && equipmentBinding(r.Context()) != ""
	if err != nil || id == 0 || (otp == "" && !omitted) || len(otp) > 255 || f.Get("app_code") != "_SR" {
		return Reply{3, nil}
	}
	ctx := r.Context()
	if r.URL.Path == "/world/GetUserDetail" {
		ctx = context.WithValue(ctx, integratedContacts{}, true)
	}
	switch r.URL.Path {
	case "/world/GetIapMainIcon", "/shop/IAPAchieveReward":
		if f.Get("market") == probeMarket {
			mode := "status"
			if r.URL.Path == "/world/GetIapMainIcon" {
				mode = "issue"
			}
			ctx = context.WithValue(ctx, privateOffer{}, mode)
		}
	case "/lobby/GetItemInven", "/world/RefreshInven":
		ctx = context.WithValue(ctx, privateMail{}, true)
	case "/arena/BattleStart":
		if f.Get("is_friendship") == "1" {
			ctx = context.WithValue(ctx, privateContacts{}, true)
		}
	case "/mirage/GetFriendInfo", "/arena/GetFriendRankList", "/world/GetFriendlyBattleInfo", "/world/GetFriendMissionRecord", "/abyss/GetHelperList", "/abyss/Start", "/explore/Begin":
		ctx = context.WithValue(ctx, privateContacts{}, true)
	}
	// Drain every in-flight validation and save before erasing. Later
	// requests must validate against PV after the account was revoked.
	s.Store.sessions.RLock()
	defer s.Store.sessions.RUnlock()
	started := time.Now()
	who, err := s.Validate(ctx, uint32(id), otp)
	diagnostics.Annotate(r, "validation", "validation_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		diagnostics.Annotate(r, "validation", "failure", "pv_unavailable")
	} else if !who.Valid {
		diagnostics.Annotate(r, "validation", "failure", "invalid_credential")
	}
	if err != nil {
		return Reply{6, nil}
	}
	if !who.Valid {
		return Reply{3, nil}
	}
	if who.VIP != nil {
		if f.Get("market") == probeMarket || r.URL.Path == "/world/UseVIPTicket" {
			return reject("laboratory only")
		}
		if r.URL.Path == "/world/GetUserDetail" || r.URL.Path == "/world/GetFriendMissionRecord" {
			if err := s.Store.loadPeers(ctx, &who, r.URL.Path, f.Get("list")); err != nil {
				diagnostics.Annotate(r, "friend_lookup", "failure", "friend_lookup")
				return Reply{6, nil}
			}
		}
	}
	if who.PVID != uint32(id) {
		return Reply{6, nil}
	}
	path := r.URL.Path

	if raw, okRef := s.refs[path]; okRef {
		return ok(raw)
	}
	if path == "/reference/GetTargetStageMonster" {
		stage := f.Get("stage_id")
		wave, exists := s.waves[stage]
		// The opening episode supplies its actors locally and has no map
		// stage. Only the bootstrap M001 reference is requested in this case.
		if f.Has("stage_id") && stage == "" {
			return ok(Object{"M001": s.waves["n_01_01"]})
		}
		if !exists {
			if s.Log != nil {
				s.Log.Info("stage_not_in_catalog", "stage_length", len(stage))
			}
			return reject("unknown stage")
		}
		return ok(Object{stage: wave, "M001": wave})
	}
	started = time.Now()
	result, err := s.Store.apply(r.Context(), who.PVID, func(p *Player, now int64) Reply {
		p.Supply.PlatformVIP = who.VIP
		p.ProfileCountry = who.Country
		p.Supply.Clock = who.Clock
		if who.Clock != nil && !who.Clock.valid(now) && (path == "/reference/GetExtra" || path == "/lobby/V2_GetSupplyInst" || strings.HasPrefix(path, "/supply/") || path == "/mirage/GetInfo") {
			// A context fetched just before a day boundary may already be stale.
			// Never fall back to a different clock for an authenticated claim.
			return Reply{6, nil}
		}
		if len(p.Stars) >= 30 && p.Supply.BoxID == 0 {
			p.Supply.BoxID = p.NextID
			p.NextID++
			p.Supply.BoxExpires = now + 7*daySeconds
		}
		// The grant and receipt commit together, including after a lost PV reply.
		if ctx.Value(privateMail{}) == true && who.WelcomeFuel != nil && *who.WelcomeFuel && !p.WelcomeFuelDelivered {
			p.grantStack("local_ap_coupon", 1)
			p.WelcomeFuelDelivered = true
		}
		if p.Club.Season != 0 && !p.rollSeason(now, who.Name) {
			return reject("invalid season clock")
		}
		if p.Abyss.Active != nil {
			switch path {
			case "/arena/BattleStart", "/world/SetDeck", "/mission/Start", "/explore/Begin", "/explore/Entrust", "/gym/LevelUp", "/gym/RankUp", "/gym/SkillUp", "/gym/MultiSkillUp", "/card_handler/LevelUpEquipment", "/card_handler/RankUpEquipment":
				return reject("Abyss battle active")
			}
		}
		switch path {
		case "/arena/BattleStart":
			if f.Get("is_friendship") == "1" {
				return p.friendProgress(path, who, f)
			}
		case "/mirage/GetFriendInfo", "/arena/GetFriendRankList", "/world/GetFriendlyBattleInfo", "/world/GetFriendMissionRecord":
			return p.friendProgress(path, who, f)
		}
		if strings.HasPrefix(path, "/mirage/") && len(p.Stars) >= 25 {
			return s.ruins.handle(p, path, f, now, s.strength)
		}
		if strings.HasPrefix(path, "/arena/") {
			return p.arena(who.Name, path, f, now)
		}
		if p.Guild.Joined > 0 {
			if !s.advanceBlitz(p, now) {
				return reject("invalid Blitz registration")
			}
		}
		if strings.HasPrefix(path, "/gvg/") && path != "/gvg/GetRef" {
			return s.blitzRequest(p, who.Name, path, f, now)
		}
		if today := now / daySeconds; today > p.Journal.Day {
			p.Journal.Day = today
			p.Journal.RecruitDraws = [3]bool{}
			p.Journal.WheelDrawn = false
			p.Journal.Ad = adVisit{}
			p.Refills = refillCounts{}
			p.Fishing.Purchases = 0
			p.Journal.Wins = 0
			p.Journal.WonToday = false
			p.Journal.DailyClaimed = false
			p.Journal.SummaryClaimed = false
		} else if today < p.Journal.Day {
			return reject("journal clock moved backwards")
		}
		if path == "/tuto/Clear" && s.Log != nil {
			kind, k := number(f, "type")
			step, n := number(f, "step")
			if k && n && kind < 50 && step < 30 {
				diagnostics.Annotate(r, "tutorial", "tutorial_type", kind, "tutorial_step", step)
			}
		}
		switch path {
		case "/lobby/GetAbyss", "/abyss/Start", "/abyss/Complete", "/abyss/Reset":
			return s.excavate(p, path, f, now, who)
		case "/gym/SkillUp", "/gym/MultiSkillUp":
			return s.training.skill(p, path, f)
		case "/gym/RankUpBundle":
			return s.training.groupTraining(p, f, s.strength)
		case "/gym/Overcome", "/gym/Awaken", "/gym/AwakenOvercome":
			return s.advancedTraining(p, path, f)
		case "/gym/LevelUp", "/gym/RankUp":
			if f.Get("is_tuto") == "1" {
				return p.lesson(path, f)
			}
			return s.training.train(p, path, f, s.strength)
		case "/gacha_period/GetInst", "/shop/GetGachaEventRef2", "/shop/GachaEvent", "/gacha_period/DrawGacha", "/skin/Gacha":
			return s.campaign(p, path, f, now)
		case "/lobby/V2_GetSupplyInst", "/supply/Refresh", "/supply/ActivityReward", "/supply/LoginBonusNewbieReward", "/supply/AttendReward", "/supply/AttendProgressReward", "/supply/LoginBonusReward", "/supply/RefreshSpecialList", "/supply/SpecialListReward":
			return s.supply(p, path, f, now)
		case "/shop/GachaSpecificList":
			return ok(s.recruitPool(3))
		case "/shop/GachaPremium":
			if !p.done(2, 1) {
				return p.guidedRecruit(f, now)
			}
			return s.recruit(p, f, now)
		case "/shop/RewardGachaMileage":
			return p.claimMileage(f)
		case "/shop/PieceExchange":
			return s.exchange(p, f, now, false)
		case "/world/ReportCombatAbusing":
			return p.reportCombat(f.Get("log"))
		case "/tuto/Reset":
			return p.resetPrologue(f)
		case "/tuto/Clear":
			if f.Get("type") == "37" && f.Get("step") == "1" {
				return s.exchange(p, f, now, true)
			}
			return p.acknowledge(f, now)
		case "/explore/GetInst", "/abyss/GetHelperList", "/explore/Begin", "/explore/End", "/explore/Retry", "/explore/Reset", "/explore/Entrust", "/explore/Reward":
			return s.search(p, path, f, now, who)
		case "/lobby/GetFrontbanner":
			return s.events(p, now)
		case "/world/RefreshInven":
			return p.refreshInventory(f, s.itemPrices)
		case "/world/UseItem":
			if f.Has("target_ref_id") {
				return s.selectRecruit(p, f, now)
			}
			return s.advanceWithTicket(p, f)
		case "/world/UseVIPTicket":
			return p.giftVeteranTicket(f)
		case "/world/RefreshPMKey", "/world/ConfirmPMKey":
			return p.supplyQuiz(path, f, now)
		case "/world/WatchAd", "/world/FinishAd":
			return p.localAd(path, f, now)
		case "/roulette/GetReference", "/roulette/GetInstance", "/roulette/DrawRoulette":
			return p.roulette(path, f, now)
		case "/lobby/Enter":
			// An unreachable battle blocks missions and prevents Search.roll
			// from ever advancing. Keep all spending and daily limits intact.
			if run := p.Search.Active; run != nil && !s.searchTargets[run.Play.Ref] {
				p.Search.Active = nil
			}
			out := p.lobby(who)
			out["gacha_specific"] = s.recruitPool(3)
			out["gacha_specific_only_4"] = s.recruitPool(4)
			if p.dispatchActive() {
				out["entrust"] = p.Dispatch.view(now)
			}
			if p.ReviewPrompt == "none" && now >= p.ReviewAfter {
				out["reviewed"] = 0
			}
			out["special"] = p.Supply.specials(now)
			// Supply requires RECT_GOLD/TX_QUIZ_T2 in every supported layout.
			// Enter has no locale parameter. Never open a missing view.
			out["pm_key"] = ""
			if s.quizLayoutReady {
				out["pm_key"] = p.quizDigits()
			}
			return ok(out)
		case "/shop/SellItem":
			return p.sellItem(f, s.itemPrices)
		case "/shop/SellCard":
			return s.release(p, f)
		case "/shop/GachaGeneral":
			return s.collectTraces(p, f)
		case "/card_handler/ToggleLock", "/card_handler/SetLeader":
			return p.changeHunter(path, f)
		case "/card_handler/LevelUpEquipment", "/card_handler/RankUpEquipment":
			return s.upgradeEquipment(p, path, f)
		case "/mission/ReqAchieveReward":
			return p.claimChest(f, s.rewards.Chests)
		case "/mission/Entrust", "/mission/EntrustByIAP":
			if path == "/mission/Entrust" && f.Get("is_tuto") == "1" {
				return p.dispatchStart(f, now)
			}
			return s.ordinaryDispatch(p, f, now, path == "/mission/EntrustByIAP")
		case "/mission/Start":
			if p.Club.Active != 0 || p.Search.Active != nil {
				return reject("another battle active")
			}
			return p.start(s.stages[:stageCount], f, now)
		case "/mission/Complete":
			return p.complete(f)
		case "/episode/Read", "/episode/Reward":
			return s.episodes.update(p, path, f.Get("id"))
		case "/lobby/GetShopInst", "/shop/Refresh", "/shop/Reset", "/shop/BuyItem":
			return s.market(p, path, f, now)
		}
		return s.village.arrival(p, path, f, who, now)
	})
	diagnostics.Annotate(r, "transaction", "transaction_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		diagnostics.Annotate(r, "transaction", "failure", "save_transaction")
		return Reply{14, nil}
	}
	return result
}
func number(f url.Values, key string) (int, bool) {
	v, err := strconv.ParseUint(f.Get(key), 10, 31)
	return int(v), err == nil
}
func (p *Player) route(path string, f url.Values, who Identity, now int64) Reply {
	switch path {
	case "/reference/GetScenario", "/scenario/GetList", "/scenario/Read", "/scenario/ReqReward":
		return p.story(path, f)
	case "/world/GetUserDetail":
		var ids []uint32
		raw := f.Get("list")
		if len(raw) > 32768 || json.Unmarshal([]byte(raw), &ids) != nil || len(ids) == 0 || len(ids) > 50 || slices.Contains(ids, 0) {
			return reject("malformed target list")
		}
		rows := []Object{}
		seen := map[uint32]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			target := p
			if who.Peers[id] != nil {
				target = who.Peers[id]
			} else if id != p.PVID {
				// A missing real friend save must never fall back to a fixture.
				// Opt in only after reserving the roster on the connected PV.
				if _, real := who.PeerVIP[id]; real {
					continue
				}
				if who.VIP != nil && (!who.NPCProfiles || npc.Name(id) == "") {
					continue
				}
				if id > 3 && !(id == 4 && (p.PVID == 2 || p.PVID == 3)) && id != p.guildPeer(0) && id != p.guildPeer(1) && p.blitzGuild(id) == 0 {
					continue
				}
				// Only the lab has a Post Office and alternate collision IDs.
				target = p.localHunter(id)
			}
			row := Object{"pvid": target.PVID, "group_exp": target.XP, "vip_exp": target.Supply.veteranXP(), "league_level": 0, "rating_point": 0, "awake": 0, "stage_id": stageID(max(1, len(target.Stars))), "prev_rank": 0, "win_message": "", "lose_message": ""}
			target.party(row)
			if target.Club.Season != 0 {
				target.Club.summary(row)
			}
			rows = append(rows, row)
		}
		return ok(rows)
	case "/world/UpdateReviewState":
		switch state := f.Get("state"); state {
		case "write_review", "feed_back", "none":
			if !p.done(0, 5) {
				return reject("intro not complete")
			}
			p.ReviewPrompt = state
			p.ReviewAfter = 0
			if state == "none" {
				// "Let's talk later" dismisses the local prompt for this UTC day.
				p.ReviewAfter = (now/daySeconds + 1) * daySeconds
			}
			return ok(Object{"reviewed": 1})
		default:
			return reject("unknown review state")
		}
	case "/lobby/GetCardInven":
		cards := []Object{}
		for _, c := range p.Cards {
			cards = append(cards, p.cardView(&c))
		}
		return ok(cards)
	case "/lobby/GetCardBook":
		return ok(p.book())
	case "/lobby/GetMissionInst":
		out := p.progress()
		if p.dispatchActive() {
			out["entrust"] = p.Dispatch.view(now)
		}
		return ok(out)
	case "/lobby/GetItemInven":
		offers := p.Refills.inventory()
		if len(p.Stars) >= 27 {
			offers = append(offers, Object{"item_id": "LU003", "price_type": 1, "buy_cnt": p.Fishing.Purchases})
		}
		return ok(Object{"item": append([]Item{}, p.Items...), "global_item": offers})
	case "/shop/BuyGlobalItem":
		if f.Get("target_ref_id") == "LU003" {
			return p.buyBait(f)
		}
		return p.buyRefill(f)
	case "/lobby/GetSkinInst", "/skin/Buy", "/skin/Seen", "/skin/PutOn":
		return p.boutique(path, f)
	case "/lobby/GetGemInven", "/lobby/GetGemGachaInfo", "/gem/DailyFreeGacha", "/gem/PaidGacha", "/gem/MileageGacha", "/gem/Sell", "/gem/LevelUp", "/card_handler/EquipGem":
		return p.jewels(path, f, now)
	case "/lobby/GetGachaMileage":
		return ok(p.gachaMileage())
	case "/lobby/GetWeather":
		return ok(Object{"weather": 0, "weather_id": "", "end_time": 0})
	case "/random_box/RewardList", "/random_box/Reward":
		return p.openBox(path, f, now)
	case "/episode/GetLog":
		rows := []Object{}
		for _, id := range p.Episodes {
			rows = append(rows, Object{"id": id})
		}
		rewards := []Object{}
		for _, id := range p.EpisodeRewards {
			rewards = append(rewards, Object{"id": id})
		}
		return ok(Object{"read_log": rows, "reward_log": rewards})
	case "/achievement/GetInstList":
		return ok(p.goals())
	case "/achievement/Reward", "/dailyquest/RequestReward", "/linearquest/Reward":
		return p.claimGoal(path, f)
	case "/dailyquest/GetInstList":
		return ok(p.quests()["daily_quest"])
	case "/world/SetDeck":
		return p.setDeck(f)
	case "/mission/EndEntrust", "/mission/RefreshEntrust", "/mission/SkipEntrust":
		return p.dispatchAction(path, f, now)
	case "/reference/GetExtra":
		return ok(Object{"max_ap": p.MaxAP, "max_bp": 10, "ap_refresh_interval": apInterval, "bp_refresh_interval": bpInterval,
			"game_deco_ref": decorations(true), "pm_pass_reward": quizManda,
			"local_time": p.Supply.localTime(now), "server_utc": now, "utc_0": now, "server_timestamp": now, "iap_bonus": []any{}, "client_option": []any{}, "card_sell_profit": releaseTerms,
			"maintenance": 0, "battle_server_maintenance": 0, "server_maintenance": 0})
	default:
		return Reply{}
	}
}

func (p *Player) done(kind, step int) bool {
	for _, t := range p.Tutorial {
		if t.Kind == kind && t.Step == step {
			return true
		}
	}
	return false
}

const areaCount = 19
const stageCount = 10 * areaCount

func stageID(n int) string    { return fmt.Sprintf("n_%02d_%02d", 1+(n-1)/10, 1+(n-1)%10) }
func areaID(index int) string { return fmt.Sprintf("Z%03d", index) }

func (p *Player) progress() Object {
	rows := []Object{}
	for i := 1; i <= len(p.Stars); i++ {
		stage := stageID(i)
		stars := p.Stars[stage]
		rows = append(rows, Object{"stage_id": stage, "achieve": starLog(stars)})
	}
	claimed := []Object{}
	areas := Object{}
	for n := 0; n < areaCount && n*10 <= len(p.Stars); n++ {
		key := areaID(n)
		chests := *p.chestsFor(n)
		for i, v := range chests {
			if v == 1 {
				claimed = append(claimed, Object{"area_id": key, "achieve_cnt": 10 * (i + 1)})
			}
		}
		areas[key] = Object{"achieve_cnt": p.areaStars(n), "received": chests}
	}
	for area, key := range abyssIDs {
		a := p.Abyss.progress(area)
		count := a.stars()
		if count == 0 {
			continue
		}
		for i, clear := range a.Cleared {
			if clear {
				rows = append(rows, Object{"stage_id": abyssStageID(area, i), "achieve": starLog(3)})
			}
		}
		for i, claim := range a.Chests {
			if claim == 1 {
				claimed = append(claimed, Object{"area_id": key, "achieve_cnt": 3 * (i + 1)})
			}
		}
		areas[key] = Object{"achieve_cnt": count, "received": a.Chests}
	}
	return Object{"area_achieve": claimed, "area_progress": areas,
		"stage": rows, "mission": []Object{}, "missions": []Object{}, "entrust": Object{}}
}
