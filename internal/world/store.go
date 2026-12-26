// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bluestone-fixture-world/internal/mailgrant"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Object = map[string]any
type Card struct {
	Overcome      int              `json:"overcome_cnt,omitempty"`
	Awake         int              `json:"awk_step,omitempty"`
	AwakeOvercome int              `json:"awk_overcome,omitempty"`
	Equipment     [3]equipmentPart `json:"equipment"`
	Promotions    int              `json:"rank_up_cnt,omitempty"`
	Skills        [5]int           `json:"skills,omitempty"`
	ID            int              `json:"inst_id"`
	Ref           string           `json:"ref_id"`
	Rank          int              `json:"rank"`
	XP            int              `json:"exp"`
	Lock          int              `json:"lock"`
	Registered    int64            `json:"regdate"`
}
type Tutorial struct {
	Kind int `json:"type"`
	Step int `json:"step"`
	Done int `json:"is_cleared"`
}
type Player struct {
	ProfileCountry     string `json:"-"`
	APAnchor, BPAnchor int64
	clock              int64
	Mine               jewelMine
	Fishing            Fishing
	Mirage             Mirage
	Market             MarketState
	Deals              dealHistory
	Abyss              Excavation
	ReviewAfter        int64
	Search             Search
	ReviewPrompt       string
	Club               Club
	Refills            refillCounts
	Guild              Membership
	Journal            Journal
	Stories            []string
	StoryReward        bool
	Supply             Calendar
	VeteranGiftTo      uint32
	Lessons            [2][]byte
	Preset             [5]int
	Version            int
	Scenario           string
	PVID               uint32
	Cards              []Card
	Book               map[string]int
	// The private identity of an allocated object is (InstanceNamespace, ID).
	// Stock forms still carry only the small, save-local ID.
	InstanceNamespace             string `json:"instance_namespace,omitempty"`
	NextID                        int
	Deck                          [5]int
	Leader                        int
	Gold, AP, MaxAP, BP, XP, Free int
	Updated                       int64
	Tutorial                      []Tutorial
	CombatReports                 [len(combatModes)]uint32
	SampleClaimed                 bool
	Stars                         map[string]int
	Episodes                      []string
	EpisodeRewards                []string
	Items                         []Item
	WelcomeFuelDelivered          bool
	Skins                         []Skin
	Chests                        [3]int
	LaterChests                   [areaCount - 1][3]int
	Mileage                       int
	MileageHalf                   bool
	MileageFull                   bool `json:",omitempty"`
	RecruitCount                  int
	Attempt                       int
	Battle                        *Battle
	Last                          *Settlement
	Recruit                       int
	Dispatch                      *Dispatch
	AutoPassUntil                 int64
	Trainers                      [2]int
}

type Item struct {
	ID   int    `json:"inst_id"`
	Ref  string `json:"ref_id"`
	Qty  int    `json:"qty"`
	Lock int    `json:"lock"`
}

func fresh(id uint32, now int64) *Player {
	return &Player{Version: 1, Scenario: "tutorial-fresh", PVID: id, Cards: []Card{
		{ID: 1, Ref: "009", Rank: 1, Lock: 1, Registered: now - 1},
		{ID: 2, Ref: "004", Rank: 1, Lock: 1, Registered: now}},
		Book: map[string]int{"009": 1, "004": 1}, NextID: 3, Leader: 1, Deck: [5]int{1, 2}, Gold: 10000, AP: 50, MaxAP: 50, BP: 10, Updated: now,
		Tutorial: []Tutorial{}, Stars: map[string]int{}}
}

func (p *Player) card(id int) *Card {
	for i := range p.Cards {
		if p.Cards[i].ID == id {
			return &p.Cards[i]
		}
	}
	return nil
}
func (p *Player) formation(deck [5]int) bool {
	seen := map[string]bool{}
	for i, id := range deck {
		if id == 0 && i > 0 {
			continue
		}
		c := p.card(id)
		if c == nil || seen[c.Ref] || isTrainer(c.Ref) {
			return false
		}
		seen[c.Ref] = true
	}
	return true
}

// Mint a namespace once, in the transaction committing a new or legacy save.
func (p *Player) ensureNamespace() {
	if p.InstanceNamespace == "" {
		var raw [16]byte
		rand.Read(raw[:])
		p.InstanceNamespace = hex.EncodeToString(raw[:])
	}
}

func (p *Player) valid(id uint32) bool {
	if p.NextID < 1 || p.NextID > 1<<31-1 {
		return false
	}
	if p.InstanceNamespace != "" {
		if _, err := hex.DecodeString(p.InstanceNamespace); err != nil || len(p.InstanceNamespace) != 32 {
			return false
		}
	}
	if p.Mileage < 0 || (p.MileageHalf && p.Mileage < 50) || (p.MileageFull && (p.Mileage < 100 || p.MileageHalf)) {
		return false
	}
	if p.SampleClaimed && len(p.Stars) < 8 {
		return false
	}
	ad := p.Journal.Ad
	if ad.Start < 0 || ad.Paid && ad.Start == 0 || ad.Start != 0 && ad.Start/daySeconds != p.Journal.Day || len(p.Stars) < 8 && (ad.Start != 0 || p.Journal.WheelDrawn) {
		return false
	}
	if p.VeteranGiftTo != 0 && (!p.giftRecipient(p.VeteranGiftTo) || p.chestsFor(3)[1] != 1) {
		return false
	}
	if !p.Deals.valid() {
		return false
	}
	if !p.validFishing() || !p.Guild.valid() || p.BP < 0 || !p.Refills.valid() || !p.validClub() || !p.validSearch() || !p.validExcavation() || !p.validMirage() {
		return false
	}
	if !p.Supply.valid() || p.Version != 1 || p.PVID != id || p.Scenario != "tutorial-fresh" || p.AP < 0 || p.Gold < 0 || p.Free < 0 || p.card(p.Leader) == nil || !p.formation(p.Deck) {
		return false
	}
	ids := map[int]bool{}
	if box := p.Supply.BoxID; box != 0 {
		if len(p.Stars) < 30 || box >= p.NextID {
			return false
		}
		ids[box] = true
	}
	if prize := p.Search.Prize; prize != nil {
		if ids[prize.Instance] {
			return false
		}
		ids[prize.Instance] = true
	}
	for _, c := range p.Cards {
		if c.Overcome < 0 || c.Overcome > 3 || c.Awake < 0 || c.Awake > 3 || c.AwakeOvercome < 0 || c.AwakeOvercome > 3 ||
			c.Awake > 0 && (c.Rank != 5 || c.XP != 2900) || c.AwakeOvercome > 0 && (c.Awake == 0 || c.Overcome != 3) {
			return false
		}
		for _, part := range c.Equipment {
			if !part.current().valid() {
				return false
			}
		}
		if c.Rank > 5 || c.Promotions < 0 || c.Promotions >= c.Rank || c.Rank == 5 && c.Promotions > 0 {
			return false
		}
		for _, level := range c.Skills {
			if level < 0 || level > c.Rank*10 {
				return false
			}
		}
		if c.ID <= 0 || c.ID >= p.NextID || ids[c.ID] || c.Ref == "" || c.Rank < 1 || c.XP < 0 || p.Book[c.Ref] < c.Rank {
			return false
		}
		ids[c.ID] = true
	}
	for _, item := range p.Items {
		if item.ID <= 0 || item.ID >= p.NextID || ids[item.ID] || item.Qty <= 0 || item.Ref == "" {
			return false
		}
		ids[item.ID] = true
	}
	if !p.validSkins(ids) || !p.validJewels(ids) {
		return false
	}
	if len(p.Stars) > stageCount {
		return false
	}
	for i := 1; i <= len(p.Stars); i++ {
		if c := p.Stars[stageID(i)]; c < 1 || c > 3 {
			return false
		}
	}
	for i := 0; i < areaCount; i++ {
		for tier, claimed := range *p.chestsFor(i) {
			if claimed != 0 && (claimed != 1 || p.areaStars(i) < 10*(tier+1)) {
				return false
			}
		}
	}
	if (p.Preset[0] != 0 && !p.formation(p.Preset)) || (p.dispatchActive() && !p.formation(p.Dispatch.Deck)) {
		return false
	}
	if p.Battle != nil && (!p.formation(p.Battle.Deck) || p.Battle.ID != p.Attempt) {
		return false
	}
	if p.Recruit > 0 && (p.card(p.Recruit) == nil || p.card(p.Recruit).Ref != "032") {
		return false
	}
	return true
}

type Store struct {
	sessions sync.RWMutex
	db       *sql.DB
	now      func() time.Time
}

func Open(path string, now func() time.Time) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// The lab runs one writer. Serialize read-modify-write transactions, including
	// concurrent first requests. Credentials and profile data never enter SQLite.
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS players(pvid INTEGER PRIMARY KEY, state BLOB NOT NULL)"); err != nil {
		db.Close()
		return nil, err
	}
	// Backfill every save, including inactive players, before admitting traffic.
	// A single SQLite statement is atomic. Edit the JSON in place so unknown
	// fields, local IDs, references and the allocator survive the migration.
	// This random prefix is an identifier, never a credential.
	if _, err = db.Exec(`UPDATE players
		SET state=CAST(json_set(CAST(state AS TEXT),'$.instance_namespace',lower(hex(randomblob(16)))) AS BLOB)
		WHERE coalesce(json_extract(CAST(state AS TEXT),'$.instance_namespace'),'')=''`); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate player instance namespaces: %w", err)
	}
	if err = mailgrant.Install(context.Background(), db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, now: now}, nil
}
func (s *Store) Close() error { return s.db.Close() }

type Reply struct {
	Code int `json:"result_code"`
	Data any `json:"ret_data"`
}

func ok(data any) Reply       { return Reply{1, data} }
func reject(why string) Reply { return Reply{2001, Object{"error": why}} }

// apply works on a private copy of the save under one SQLite transaction.
// Handlers can tentatively mutate several related inventories. A non-success
// reply or failed invariant rolls all changes back, including a first save.
func (s *Store) apply(ctx context.Context, id uint32, run func(*Player, int64) Reply) (Reply, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Reply{}, err
	}
	defer tx.Rollback()
	var before []byte
	now := s.now().UTC().Unix()
	var p Player
	err = tx.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&before)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		p = *fresh(id, now)
	case err != nil:
		return Reply{}, err
	case json.Unmarshal(before, &p) != nil || !p.valid(id):
		return Reply{}, fmt.Errorf("unsupported or inconsistent player")
	}
	p.advanceEnergy(now)
	reply := run(&p, now)
	if reply.Code != 1 {
		return reply, nil
	}
	p.advanceEnergy(now)
	if !p.valid(id) {
		return Reply{}, errors.New("invalid mutation")
	}
	p.ensureNamespace()
	state, err := json.Marshal(&p)
	if err != nil {
		return Reply{}, err
	}
	if !bytes.Equal(before, state) {
		_, err = tx.ExecContext(ctx, "INSERT INTO players(pvid,state) VALUES(?,?) ON CONFLICT(pvid) DO UPDATE SET state=excluded.state", id, state)
		if err != nil {
			return Reply{}, err
		}
	}
	return reply, tx.Commit()
}
