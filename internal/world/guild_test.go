// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
)

func TestGuildBar(t *testing.T) {
	db := filepath.Join(t.TempDir(), "groups.db")
	s := server(t, db)
	op := func(path string, code int, pairs ...string) any {
		return call(t, s, "/guild/"+path, 22, code, pairs...)
	}
	info := func(id int) Object { return call(t, s, "/lobby/GetGuildInfo", id, 1).(Object)["my_guild"].(Object) }
	op("Apply", 2001, "guild_id", "11")
	op("GetChattingLog", 10232)
	op("ReceiveContributionReward", 2001)
	opening(t, s, 22)
	ack(t, s, 22, 33, 0, 1)
	if len(op("GetRecommendations", 1).(Object)["guilds"].([]any)) != 2 {
		t.Fatal("recommendations")
	}
	op("GetDetailInfo", 2001, "guild_id", "11")
	op("GetDetailInfo", 2001, "guild_id", "[11,11]")
	if len(op("GetDetailInfo", 1, "guild_id", "[0,99,11]").(Object)["guilds"].([]any)) != 1 {
		t.Fatal("detail")
	}
	if len(op("Search", 1, "keyword", "snow").(Object)["guilds"].([]any)) != 1 {
		t.Fatal("search")
	}
	if len(op("GetRanking", 1, "size", "1", "page", "1").([]any)) != 1 {
		t.Fatal("page")
	}
	op("Apply", 2001, "guild_id", "22")
	op("Apply", 1, "guild_id", "12", "desc", "hello")
	if info(22)["status"] != float64(1) {
		t.Fatal("pending")
	}
	op("Apply", 2001, "guild_id", "11")
	op("Leave", 2001)
	op("CancelApplication", 1)
	op("Apply", 1, "guild_id", "11")
	op("CancelApplication", 2001)
	s.Store.Close()
	s = server(t, db)
	if info(22)["status"] != float64(3) || info(23)["status"] != float64(0) {
		t.Fatal("membership isolation")
	}
	if len(op("GetUserGuilds", 1, "target_pvid_list", "[22,23,2,3]").(Object)["user_guilds"].([]any)) != 3 {
		t.Fatal("association")
	}
	if len(op("GetChattingLog", 1).([]any)) != 1 {
		t.Fatal("local greeting")
	}
	if len(op("GetNotifications", 1).(Object)["guild_notifications"].([]any)) != 1 {
		t.Fatal("membership event")
	}
	op("ReadNotifications", 2001, "notification_id", "1")
	op("ReadNotifications", 2001, "notification_id", "[1,2]")
	if op("ReadNotifications", 1, "notification_id", "[1]").(Object)["guild_notifications"].([]any)[0].(Object)["read"] != float64(1) {
		t.Fatal("unread")
	}
	call(t, s, "/guild/DeleteNotifications", 23, 2001, "notification_id", "[1]")
	op("DeleteNotifications", 1, "notification_id", "[1]")
	balance := func() float64 {
		return op("ReceiveContributionReward", 1).(Object)["user"].(Object)["gold"].(Object)["cur"].(float64)
	}
	start := balance()
	op("Donate", 2001, "amount", "100000")
	op("Donate", 2001, "amount", "999")
	op("Donate", 1, "amount", "1000")
	op("Donate", 2001, "amount", "1000")
	if balance() != start-900 || balance() != start-900 || info(22)["contribution"] != float64(100) {
		t.Fatal("donation or duplicate reward")
	}
	if len(op("GetNotifications", 1).(Object)["guild_notifications"].([]any)) != 0 {
		t.Fatal("notice survived")
	}
	op("Leave", 1)
	op("Leave", 2001)
	if info(22)["status"] != float64(0) {
		t.Fatal("still joined")
	}
	op("Apply", 1, "guild_id", "11")
	if balance() != start-900 {
		t.Fatal("rejoin granted duplicate")
	}
	capacity := func() float64 { return call(t, s, "/lobby/Enter", 22, 1).(Object)["user"].(Object)["max_ap"].(float64) }
	base := capacity()
	op("Donate", 1, "amount", "8000")
	if capacity() != base+1 {
		t.Fatal("level one bonus")
	}
	if call(t, s, "/gvg/GetInst", 22, 1).(Object)["user"].(Object)["guild_id"] != float64(0) {
		t.Fatal("implicit Blitz enrollment")
	}
	op("Leave", 1)
	if capacity() != base {
		t.Fatal("bonus survived leave")
	}
}
