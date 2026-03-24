package matching

// FokOrderProcessor handles the two-phase "all or nothing" flow:
// 1. simulate on a copy
// 2. only if full fill is possible, execute the real matches
type FokOrderProcessor struct {
	stpStrategyService StpStrategyService
}

func NewFokOrderProcessor() FokOrderProcessor {
	return FokOrderProcessor{
		stpStrategyService: StpStrategyService{},
	}
}

func (p FokOrderProcessor) Process(newOrder *MatchOrder, orderBook *OrderBook) {
	// A non-crossing FOK is rejected immediately because it can never fill now.
	if !orderBook.IsCross(newOrder) {
		newOrder.Cancel(CancelReasonFOKNotCross)
		return
	}

	// Phase 1 uses a copy so we can ask "would this fully fill?" without touching live state.
	copyOrder := newOrder.DeepCopy()
	fokPendingRemoves := make([]*MatchOrder, 0, 4)
	fokCancelReasonMap := make(map[int64]CancelReason)

	oppositeSide := orderBook.oppositeSideFor(newOrder)
	for i := 0; i < len(oppositeSide.prices); {
		price := oppositeSide.prices[i]
		depthLine := oppositeSide.levels[price]
		if depthLine == nil || depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if !orderBook.IsCrossAtPrice(copyOrder, price) {
			break
		}

		// phase1 may discover maker orders that need to be cancelled by STP,
		// but the real book is still untouched at this point.
		stop, pending := p.phase1(copyOrder, depthLine, fokPendingRemoves, fokCancelReasonMap)
		fokPendingRemoves = pending
		if depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if stop {
			break
		}
		i++
		if copyOrder.FullFilled() {
			break
		}
	}

	if copyOrder.OrderStatus != OrderStatusFullFilled {
		newOrder.Cancel(CancelReasonFOKNotFullFillCancel)
		return
	}

	// Phase 2 applies all deferred cancellations and then performs the real fills.
	for _, order := range fokPendingRemoves {
		order.Cancel(fokCancelReasonMap[order.OrderID])
		orderBook.RemoveOrder(order)
	}

	p.tryMatchInstantly(newOrder, orderBook)
}

func (p FokOrderProcessor) phase1(copyOrder *MatchOrder, depthLine *DepthLine, pendingRemoves []*MatchOrder, reasonMap map[int64]CancelReason) (bool, []*MatchOrder) {
	for _, oppositeOrder := range depthLine.Orders {
		if oppositeOrder == nil || oppositeOrder.IsMarket() {
			return true, pendingRemoves
		}

		op, _ := p.stpStrategyService.Process(copyOrder, oppositeOrder, nil)
		if op == OpBreak {
			return true, pendingRemoves
		}
		if op == OpContinue {
			pendingRemoves = append(pendingRemoves, oppositeOrder)
			reasonMap[oppositeOrder.OrderID] = CancelReasonSTPCancel
			continue
		}

		// We only advance the copied order's dealt quantity here.
		if p.isFullFill(copyOrder, oppositeOrder) {
			return false, pendingRemoves
		}
	}

	return false, pendingRemoves
}

func (p FokOrderProcessor) tryMatchInstantly(newOrder *MatchOrder, orderBook *OrderBook) {
	// This is the same traversal style as normal matching, but we know full fill is possible.
	oppositeSide := orderBook.oppositeSideFor(newOrder)
	for i := 0; i < len(oppositeSide.prices); {
		price := oppositeSide.prices[i]
		depthLine := oppositeSide.levels[price]
		if depthLine == nil || depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if !orderBook.IsCrossAtPrice(newOrder, price) {
			break
		}

		stop := p.doMatch(newOrder, depthLine, orderBook)
		if depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if stop {
			break
		}
		i++
	}
}

func (p FokOrderProcessor) doMatch(newOrder *MatchOrder, depthLine *DepthLine, orderBook *OrderBook) bool {
	for i := 0; i < len(depthLine.Orders); {
		oppositeOrder := depthLine.Orders[i]
		removed := doMatch(newOrder, oppositeOrder, depthLine, i, orderBook)
		if newOrder.IsMatchOver() {
			return true
		}
		if !removed {
			i++
		}
	}
	return false
}

func (p FokOrderProcessor) isFullFill(copyOrder, oppositeOrder *MatchOrder) bool {
	// Only the taker copy changes in phase 1. Maker state stays untouched until phase 2.
	matchedQty := copyOrder.MatchedQty(oppositeOrder.RemainingQuantity())
	copyOrder.UpdateFilledQuantity(matchedQty)
	if copyOrder.FullFilled() {
		copyOrder.OrderStatus = OrderStatusFullFilled
		return true
	}
	return false
}
