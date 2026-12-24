// SPDX-License-Identifier: GPL-3.0-only
package world

import "net/url"

const probeMarket = "909"
const sampleCode = "fixture_snow"

// PV supplies this view over the private validation connection. The test
// voucher never goes to a regular market, the world DB or the lobby.
type offerView struct {
	Receipt string `json:"receipt,omitempty"`
	Action  uint32 `json:"action_inst_id,omitempty"`
	Ready   bool   `json:"ready"`
}

func (p *Player) sampleOffer(path string, f url.Values, v *offerView, now int64) Reply {
	eligible := f.Get("market") == probeMarket && len(p.Stars) >= 8 && !p.SampleClaimed
	if path == "/world/GetIapMainIcon" {
		if !eligible {
			return ok([]Object{})
		}
		if v == nil {
			return reject("sample unavailable")
		}
		return ok([]Object{{"iap_code": sampleCode, "type": 1, "order": 1, "fixture": v}})
	}
	if !eligible || v == nil || !v.Ready || f.Get("iap_code") != sampleCode || f.Get("type") != "1" || f.Get("target_order") != "1" || p.Free >= 2147483647 {
		return reject("sample unavailable")
	}
	p.SampleClaimed = true
	out := p.collect(gift{free: 1}, now)
	out["special"] = []Object{}
	return ok(out)
}
