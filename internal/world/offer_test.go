// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"path/filepath"
	"testing"
)

func TestSampleAward(t *testing.T) {
	const icon = "/world/GetIapMainIcon"
	const award = "/shop/IAPAchieveReward"
	db := filepath.Join(t.TempDir(), "sample.db")
	s := server(t, db)
	ready := false
	validation := func(ctx context.Context, id uint32, otp string) (Identity, error) {
		who := Identity{PVID: id, Name: "Snow", Valid: otp == "synthetic"}
		switch ctx.Value(privateOffer{}) {
		case "issue":
			who.Offer = &offerView{Receipt: "probe"}
		case "status":
			who.Offer = &offerView{Ready: ready && id == 45}
		}
		return who, nil
	}
	s.Validate = validation
	params := []string{"market", probeMarket, "iap_code", sampleCode, "type", "1", "target_order", "1"}
	for _, id := range []int{45, 46} {
		opening(t, s, id)
		if len(call(t, s, icon, id, 1, params[:2]...).([]any)) != 0 {
			t.Fatal("early sample")
		}
		for i := 1; i <= 8; i++ {
			winStage(t, s, id, i)
		}
	}
	if len(call(t, s, icon, 45, 1).([]any)) != 0 {
		t.Fatal("normal market")
	}
	if call(t, s, icon, 45, 1, params[:2]...).([]any)[0].(Object)["fixture"].(Object)["receipt"] != "probe" {
		t.Fatal("missing voucher")
	}
	call(t, s, award, 45, 2001, params...)
	ready = true
	call(t, s, award, 46, 2001, params...)
	for i := 1; i < len(params); i += 2 {
		bad := append([]string{}, params...)
		bad[i] = "2"
		call(t, s, award, 45, 2001, bad...)
	}
	wallet := call(t, s, award, 45, 1, params...).(Object)["user"].(Object)["free_iap"].(Object)
	if wallet["cur"].(float64)-wallet["prev"].(float64) != 1 {
		t.Fatal("award")
	}
	s.Store.Close()
	s = server(t, db)
	s.Validate = validation
	call(t, s, award, 45, 2001, params...)
	if len(call(t, s, icon, 45, 1, params[:2]...).([]any)) != 0 {
		t.Fatal("claimed icon")
	}
	if len(call(t, s, "/lobby/Enter", 45, 1).(Object)["iap_achieve_reward"].([]any)) != 1 {
		t.Fatal("claim history")
	}
}
