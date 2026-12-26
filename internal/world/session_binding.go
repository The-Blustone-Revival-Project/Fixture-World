// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/hex"
	"net/http"
)

const equipmentPromotion = "/card_handler/RankUpEquipment"

type bindingKey struct{}

// Called only by the mTLS adapter handler. The alias is request-local. PV
// retains the association, checks its lifetime and authorizes each promotion.
func withEquipmentBinding(r *http.Request) *http.Request {
	if r.URL.Path != equipmentPromotion {
		return r
	}
	values := r.Header.Values("X-Blustone-Session")
	if len(values) != 1 || len(values[0]) != 64 {
		return r
	}
	if _, err := hex.DecodeString(values[0]); err != nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), bindingKey{}, values[0]))
}
func equipmentBinding(ctx context.Context) string {
	alias, _ := ctx.Value(bindingKey{}).(string)
	return alias
}
