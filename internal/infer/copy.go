package infer

import "wizoracle/internal/combat"

func cloneEffects(in []combat.Effect) []combat.Effect {
	if in == nil {
		return nil
	}
	out := make([]combat.Effect, len(in))
	copy(out, in)
	return out
}

func cloneSchoolFloatMap(in map[combat.School]float64) map[combat.School]float64 {
	if in == nil {
		return nil
	}
	out := make(map[combat.School]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneSpell(in combat.Spell) combat.Spell {
	out := in
	if in.Healing != nil {
		v := *in.Healing
		out.Healing = &v
	}
	if in.Drain != nil {
		v := *in.Drain
		out.Drain = &v
	}
	if in.OverTime != nil {
		v := *in.OverTime
		v.PulseMin = append([]float64(nil), in.OverTime.PulseMin...)
		v.PulseMax = append([]float64(nil), in.OverTime.PulseMax...)
		out.OverTime = &v
	}
	return out
}

func cloneCaster(in combat.Caster) combat.Caster {
	out := in
	out.FlatDamageBySchool = cloneSchoolFloatMap(in.FlatDamageBySchool)
	out.AuraBySchool = cloneSchoolFloatMap(in.AuraBySchool)
	out.Effects = cloneEffects(in.Effects)
	return out
}

func cloneTarget(in combat.Target) combat.Target {
	out := in
	out.ResistBySchool = cloneSchoolFloatMap(in.ResistBySchool)
	out.AuraResistBySchool = cloneSchoolFloatMap(in.AuraResistBySchool)
	out.FlatResistBySchool = cloneSchoolFloatMap(in.FlatResistBySchool)
	out.Effects = cloneEffects(in.Effects)
	return out
}

func cloneSteps(in []combat.Step) []combat.Step {
	if in == nil {
		return nil
	}
	out := make([]combat.Step, len(in))
	copy(out, in)
	return out
}

func clonePierceLedger(in combat.PierceLedger) combat.PierceLedger {
	out := in
	out.Allocations = append([]combat.PierceAllocation(nil), in.Allocations...)
	return out
}

func cloneForecast(in combat.Forecast) combat.Forecast {
	out := in
	out.Rolls = append([]float64(nil), in.Rolls...)
	out.Branches = make([]combat.Branch, len(in.Branches))
	for i, branch := range in.Branches {
		out.Branches[i] = branch
		out.Branches[i].Steps = cloneSteps(branch.Steps)
		out.Branches[i].Pierce = clonePierceLedger(branch.Pierce)
	}
	out.Pierce = clonePierceLedger(in.Pierce)
	out.Notes = append([]string(nil), in.Notes...)
	return out
}

func cloneStateSnapshot(in StateSnapshot) StateSnapshot {
	out := in
	out.Spell.Spell = cloneSpell(in.Spell.Spell)
	out.Caster.Caster = cloneCaster(in.Caster.Caster)
	out.Target.Target = cloneTarget(in.Target.Target)
	return out
}

func clonePrediction(in Prediction) Prediction {
	out := in
	out.Forecast = cloneForecast(in.Forecast)
	return out
}

func cloneOutcome(in Outcome) Outcome {
	out := in
	if in.Critical != nil {
		v := *in.Critical
		out.Critical = &v
	}
	if in.Roll != nil {
		v := *in.Roll
		out.Roll = &v
	}
	return out
}

func cloneObservation(in Observation) Observation {
	out := in
	out.State = cloneStateSnapshot(in.State)
	out.Hidden = append([]HiddenStat(nil), in.Hidden...)
	out.Prediction = clonePrediction(in.Prediction)
	out.Outcome = cloneOutcome(in.Outcome)
	out.Notes = append([]string(nil), in.Notes...)
	return out
}

func cloneRange(in Range) Range { return in }

func cloneRanges(in []Range) []Range {
	if in == nil {
		return nil
	}
	out := make([]Range, len(in))
	copy(out, in)
	return out
}

func cloneCandidate(in Candidate) Candidate {
	out := in
	out.Domain = cloneRange(in.Domain)
	out.Ranges = cloneRanges(in.Ranges)
	out.SourceObservations = append([]string(nil), in.SourceObservations...)
	return out
}

func cloneStatCandidate(in StatCandidate) StatCandidate {
	out := in
	out.Measurement = cloneCandidate(in.Measurement)
	if in.Prior != nil {
		v := cloneCandidate(*in.Prior)
		out.Prior = &v
	}
	if in.Posterior != nil {
		v := cloneCandidate(*in.Posterior)
		out.Posterior = &v
	}
	out.Hypotheses = append([]ReverseHypothesis(nil), in.Hypotheses...)
	out.Notes = append([]string(nil), in.Notes...)
	return out
}

func cloneInferenceResult(in InferenceResult) InferenceResult {
	out := in
	out.Observation = cloneObservation(in.Observation)
	out.Candidates = make([]StatCandidate, len(in.Candidates))
	for i, candidate := range in.Candidates {
		out.Candidates[i] = cloneStatCandidate(candidate)
	}
	out.Notes = append([]string(nil), in.Notes...)
	return out
}

func cloneSchoolBelief(in SchoolBelief) SchoolBelief {
	out := in
	out.Resist = cloneCandidate(in.Resist)
	out.FlatResist = cloneCandidate(in.FlatResist)
	return out
}

func cloneTargetBelief(in TargetBelief) TargetBelief {
	out := in
	if in.Schools != nil {
		out.Schools = make(map[combat.School]SchoolBelief, len(in.Schools))
		for school, belief := range in.Schools {
			out.Schools[school] = cloneSchoolBelief(belief)
		}
	}
	out.Block = cloneCandidate(in.Block)
	out.ObservationIDs = append([]string(nil), in.ObservationIDs...)
	out.Notes = append([]string(nil), in.Notes...)
	return out
}
