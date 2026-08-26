package domain

func CanTransition(from, to State) bool {
	allowed := map[State]State{Draft: BaselineLocked, BaselineLocked: PretreatmentVerified, PretreatmentVerified: MeasurementVerified, MeasurementVerified: DeviationResolved, DeviationResolved: Approved, Approved: Archived}
	return allowed[from] == to
}
