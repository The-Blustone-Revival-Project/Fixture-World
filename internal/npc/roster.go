// SPDX-License-Identifier: GPL-3.0-only

// Package npc defines the shared roster for the world and PV provisioning tool.
package npc

import "fmt"

const (
	Aurora             = "[NPC]Aurora"
	Birch              = "[NPC]Birch"
	FirstRanger uint32 = 810001
	LastRanger  uint32 = 810020
)

// Name excludes the lab's alternate IDs for collisions with guest players.
func Name(id uint32) string {
	switch id {
	case 2:
		return Aurora
	case 3:
		return Birch
	case 5:
		return "[NPC]Cedar"
	case 6:
		return "[NPC]Flint"
	}
	if id >= FirstRanger && id <= LastRanger {
		return fmt.Sprintf("[NPC]Ranger%02d", id-FirstRanger+1)
	}
	return ""
}

func IDs() []uint32 {
	ids := []uint32{2, 3, 5, 6}
	for id := FirstRanger; id <= LastRanger; id++ {
		ids = append(ids, id)
	}
	return ids
}
