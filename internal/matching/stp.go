package matching

type StpStrategyService struct{}

func (s StpStrategyService) Process(taker, maker *MatchOrder, pendingRemoves []*MatchOrder) (Op, []*MatchOrder) {
	strategy := taker.StpStrategy
	// STP is opt-in. If the taker has no valid STP settings, matching proceeds normally.
	if taker.StpAccountID < 0 || strategy == StpStrategyUnknown || strategy == StpStrategyDefault {
		return OpNormal, pendingRemoves
	}

	// Only orders belonging to the same STP account are candidates for self-trade prevention.
	if taker.StpAccountID != maker.StpAccountID {
		return OpNormal, pendingRemoves
	}

	switch strategy {
	case StpStrategyCancelTaker:
		// FOK does a dry run first, so it cannot mutate the real order here.
		if taker.IsFOK() {
			return OpBreak, pendingRemoves
		}
		taker.Cancel(CancelReasonSTPCancel)
		return OpBreak, pendingRemoves
	case StpStrategyCancelMaker:
		if taker.IsFOK() {
			return OpContinue, pendingRemoves
		}
		// We defer actual removal until after the iteration to keep slice iteration simple.
		maker.Cancel(CancelReasonSTPCancel)
		pendingRemoves = append(pendingRemoves, maker)
		return OpContinue, pendingRemoves
	case StpStrategyCancelBoth:
		if taker.IsFOK() {
			return OpBreak, pendingRemoves
		}
		taker.Cancel(CancelReasonSTPCancel)
		maker.Cancel(CancelReasonSTPCancel)
		pendingRemoves = append(pendingRemoves, maker)
		return OpBreak, pendingRemoves
	default:
		return OpNormal, pendingRemoves
	}
}
