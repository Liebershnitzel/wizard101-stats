package main

import (
	"fmt"

	"wizoracle/internal/duel"
)

// Show one concrete projected change from a visible ally card. Repeat
// estimates use previously seen cards and are not current hand choices.
func allyExample(s *duel.Snapshot, index int, participants map[uint64]duel.Participant) string {
	for _, opt := range s.BladeOptions {
		if opt.HandIndex != index {
			continue
		}
		for _, a := range opt.Previews {
			caster, ok := participants[a.CasterGID]
			preds := s.AllyPredictions[a.CasterGID]
			if !ok || a.Repeat || a.HandIndex < 0 || a.HandIndex >= len(preds) {
				continue
			}
			for i, after := range a.Targets {
				target, ok := participants[after.GID]
				base := preds[a.HandIndex].Targets
				if !ok || !after.Supported || i >= len(base) {
					continue
				}
				before := base[i]
				if before.Supported && before.GID == after.GID && (before.Min != after.Min || before.Max != after.Max) {
					return fmt.Sprintf("If %s casts %s on %s\nNormal %s  →  %s", targetName(caster), shortLabel(a.SpellName, 20), targetName(target), amountRange(before.Min, before.Max), amountRange(after.Min, after.Max))
				}
			}
		}
	}
	return ""
}
