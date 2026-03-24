package matching

// MatchEngine is the facade callers interact with.
// It owns the mutable engine state and orchestrates order-routing rules.
type MatchEngine struct {
	State              *MatchEngineState
	stpStrategyService StpStrategyService
	fokOrderProcessor  FokOrderProcessor
}

func NewMatchEngine() *MatchEngine {
	return &MatchEngine{
		State:              NewMatchEngineState(),
		stpStrategyService: StpStrategyService{},
		fokOrderProcessor:  NewFokOrderProcessor(),
	}
}

func (e *MatchEngine) CheckMatchConfig(symbol string) bool {
	// The current Java behavior treats "missing config" as "trading disabled".
	config, ok := e.State.GetMatchConfig(symbol)
	if !ok {
		return true
	}
	return !config.Enabled
}

func (e *MatchEngine) PlaceOrder(order *MatchOrder) {
	order.ensureDefaults()

	// Orders for symbols not configured/enabled are ignored, matching the Java version.
	if e.CheckMatchConfig(order.SymbolID) {
		return
	}

	// Order books are created lazily the first time a symbol receives a valid order.
	orderBook := e.State.MatchContext.GetOrderBook(order.SymbolID)
	if orderBook == nil {
		orderBook = NewOrderBook(order.SymbolID)
		e.State.MatchContext.AddOrderBook(orderBook)
	}

	if orderBook.IsOrderExists(order.OrderID) {
		order.Reject()
		return
	}

	// After routing by order type, the engine becomes a pure in-memory state machine.
	if order.IsLimit() {
		e.ProcessLimitOrder(order, orderBook)
		return
	}
	e.ProcessMarketOrder(order, orderBook)
}

func (e *MatchEngine) ProcessLimitOrder(order *MatchOrder, orderBook *OrderBook) {
	// TimeInForce controls the business behavior of a limit order.
	switch order.TimeInForce {
	case TimeInForceFOK:
		e.processFokOrder(order, orderBook)
	case TimeInForceGTC:
		e.processGtcOrder(order, orderBook)
	case TimeInForcePostOnly:
		e.processPostOnlyOrder(order, orderBook)
	case TimeInForceIOC:
		e.processIocOrder(order, orderBook)
	}
}

func (e *MatchEngine) processPostOnlyOrder(order *MatchOrder, orderBook *OrderBook) {
	if orderBook.IsCross(order) {
		order.Cancel(CancelReasonPostOnlyCross)
		return
	}
	orderBook.AddOrder(order)
}

func (e *MatchEngine) processGtcOrder(order *MatchOrder, orderBook *OrderBook) {
	// Non-crossing GTC becomes resting liquidity immediately.
	if !orderBook.IsCross(order) {
		orderBook.AddOrder(order)
		return
	}

	// Crossing GTC behaves as taker first, then any remaining quantity rests on the book.
	e.TryMatchInstantly(order, orderBook)
	if !order.IsMatchOver() {
		orderBook.AddOrder(order)
	}
}

func (e *MatchEngine) processIocOrder(order *MatchOrder, orderBook *OrderBook) {
	// IOC must cross now, otherwise it is cancelled in full.
	if !orderBook.IsCross(order) {
		order.Cancel(CancelReasonIOCNotCross)
		return
	}

	// Any leftover quantity is cancelled instead of resting on the book.
	e.TryMatchInstantly(order, orderBook)
	if !order.FullFilled() {
		order.Cancel(CancelReasonIOCNotFullFillCancelRemaining)
	}
}

func (e *MatchEngine) processFokOrder(order *MatchOrder, orderBook *OrderBook) {
	e.fokOrderProcessor.Process(order, orderBook)
}

func (e *MatchEngine) ProcessMarketOrder(order *MatchOrder, orderBook *OrderBook) {
	// Same-side market orders are serialized through a queue to preserve arrival order.
	matchInstantly := orderBook.MarketOrderMatchInstantly(order)
	orderBook.AddOrder(order)
	if matchInstantly {
		e.TryMatchInstantly(order, orderBook)
		return
	}
	e.publishMarketHangingCmd(order)
}

func (e *MatchEngine) TryMatchInstantly(order *MatchOrder, orderBook *OrderBook) {
	pendingRemoves := make([]*MatchOrder, 0, 4)
	oppositeSide := orderBook.oppositeSideFor(order)

	// Traverse opposite price levels from best price outward until price no longer crosses
	// or the taker reaches a terminal state.
	for i := 0; i < len(oppositeSide.prices); {
		price := oppositeSide.prices[i]
		depthLine := oppositeSide.levels[price]
		if depthLine == nil || depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if !orderBook.IsCrossAtPrice(order, price) {
			break
		}

		// One depth line may cancel makers via STP and/or consume orders via normal fills.
		stop, updatedPending := e.match(order, depthLine, orderBook, pendingRemoves)
		pendingRemoves = updatedPending

		if depthLine.IsEmpty() {
			oppositeSide.removeLevel(price)
			continue
		}
		if stop {
			break
		}
		i++
	}

	// Deferred removals are applied after traversal to avoid mutating the active loop too much.
	for _, pending := range pendingRemoves {
		orderBook.RemoveOrder(pending)
	}

	e.handleMarketOrderAfterMatching(order, orderBook)
}

func (e *MatchEngine) handleMarketOrderAfterMatching(order *MatchOrder, orderBook *OrderBook) {
	if !order.IsMarket() {
		return
	}
	if order.OrderStatus.Over() {
		orderBook.RemoveOrder(order)
		return
	}
	e.publishMarketHangingCmd(order)
}

func (e *MatchEngine) match(order *MatchOrder, depthLine *DepthLine, orderBook *OrderBook, pendingRemoves []*MatchOrder) (bool, []*MatchOrder) {
	// Within a price level we iterate in insertion order, which is the time-priority rule.
	for i := 0; i < len(depthLine.Orders); {
		oppositeOrder := depthLine.Orders[i]
		if oppositeOrder == nil || oppositeOrder.IsMarket() {
			return true, pendingRemoves
		}

		op, updatedPending := e.stpStrategyService.Process(order, oppositeOrder, pendingRemoves)
		pendingRemoves = updatedPending
		if op == OpBreak {
			return true, pendingRemoves
		}
		if op == OpContinue {
			i++
			continue
		}

		// A fill may remove the maker entirely, so the loop only advances when no removal happened.
		removed := doMatch(order, oppositeOrder, depthLine, i, orderBook)
		if order.IsMatchOver() {
			return true, pendingRemoves
		}
		if !removed {
			i++
		}
	}

	return false, pendingRemoves
}

func (e *MatchEngine) publishMarketHangingCmd(order *MatchOrder) {
	// Placeholder for a future scheduler/dispatcher.
}
