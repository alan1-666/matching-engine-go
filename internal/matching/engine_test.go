package matching

import "testing"

const testSymbol = "SPOT_BTC_USDT"

func newEnabledEngine() *MatchEngine {
	engine := NewMatchEngine()
	engine.State.AddMatchConfig(MatchConfig{
		Symbol:  testSymbol,
		Enabled: true,
	})
	return engine
}

func TestPlaceOrderNoConfigDoesNotCreateOrderBook(t *testing.T) {
	engine := NewMatchEngine()
	order := NewLimitOrder(1001, testSymbol, OrderSideBuy, TimeInForceGTC, "50000", "1")

	engine.PlaceOrder(order)

	if engine.State.MatchContext.GetOrderBook(testSymbol) != nil {
		t.Fatalf("expected no order book when symbol config is missing")
	}
}

func TestOrderBookBuySortDescending(t *testing.T) {
	book := NewOrderBook(testSymbol)
	book.AddOrder(NewLimitOrder(1001, testSymbol, OrderSideBuy, TimeInForceGTC, "49000", "1"))
	book.AddOrder(NewLimitOrder(1002, testSymbol, OrderSideBuy, TimeInForceGTC, "51000", "1"))
	book.AddOrder(NewLimitOrder(1003, testSymbol, OrderSideBuy, TimeInForceGTC, "50000", "1"))

	levels := book.BuyLevels()
	if len(levels) != 3 {
		t.Fatalf("expected 3 buy levels, got %d", len(levels))
	}

	if levels[0].Price != MustParseDecimal("51000") || levels[1].Price != MustParseDecimal("50000") || levels[2].Price != MustParseDecimal("49000") {
		t.Fatalf("unexpected buy level ordering: %s, %s, %s", levels[0].Price, levels[1].Price, levels[2].Price)
	}
}

func TestPostOnlyCrossCancels(t *testing.T) {
	engine := NewMatchEngine()
	book := NewOrderBook(testSymbol)
	book.AddOrder(NewLimitOrder(1000, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "1"))

	buy := NewLimitOrder(1001, testSymbol, OrderSideBuy, TimeInForcePostOnly, "50000", "1")
	engine.ProcessLimitOrder(buy, book)

	if buy.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected post-only order cancelled, got %v", buy.OrderStatus)
	}
	if buy.CancelReason != CancelReasonPostOnlyCross {
		t.Fatalf("expected post-only cross cancel reason, got %v", buy.CancelReason)
	}
	if book.GetOrder(1001) != nil {
		t.Fatalf("expected cancelled order not to enter order book")
	}
}

func TestGTCFullFill(t *testing.T) {
	engine := newEnabledEngine()
	sell := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	buy := NewLimitOrder(1002, testSymbol, OrderSideBuy, TimeInForceGTC, "50000.1", "1")

	engine.PlaceOrder(sell)
	engine.PlaceOrder(buy)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 0 {
		t.Fatalf("expected empty order map after full fill, got %d", book.OrderCount())
	}
	if sell.OrderStatus != OrderStatusFullFilled || buy.OrderStatus != OrderStatusFullFilled {
		t.Fatalf("expected both orders full filled, got sell=%v buy=%v", sell.OrderStatus, buy.OrderStatus)
	}
}

func TestGTCPartialFillLeavesRemainingInBook(t *testing.T) {
	engine := newEnabledEngine()
	sell := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	buy := NewLimitOrder(1002, testSymbol, OrderSideBuy, TimeInForceGTC, "50000.1", "2.54")

	engine.PlaceOrder(sell)
	engine.PlaceOrder(buy)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 1 {
		t.Fatalf("expected one remaining order in book, got %d", book.OrderCount())
	}
	if sell.OrderStatus != OrderStatusFullFilled {
		t.Fatalf("expected maker fully filled, got %v", sell.OrderStatus)
	}
	if buy.OrderStatus != OrderStatusPartiallyFilled {
		t.Fatalf("expected taker partially filled, got %v", buy.OrderStatus)
	}
	if buy.RemainingQuantity() != MustParseDecimal("1.54") {
		t.Fatalf("expected remaining quantity 1.54, got %s", buy.RemainingQuantity())
	}
	if book.GetOrder(buy.OrderID) == nil {
		t.Fatalf("expected remaining buy order to stay in book")
	}
}

func TestIOCNotCrossCancels(t *testing.T) {
	engine := newEnabledEngine()
	sell := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	buy := NewLimitOrder(1002, testSymbol, OrderSideBuy, TimeInForceIOC, "49999", "1.5")

	engine.PlaceOrder(sell)
	engine.PlaceOrder(buy)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 1 {
		t.Fatalf("expected maker to remain in book, got %d", book.OrderCount())
	}
	if buy.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected IOC not-cross order cancelled, got %v", buy.OrderStatus)
	}
	if buy.CancelReason != CancelReasonIOCNotCross {
		t.Fatalf("expected IOC not-cross cancel reason, got %v", buy.CancelReason)
	}
}

func TestIOCCrossPartialCancelsRemaining(t *testing.T) {
	engine := newEnabledEngine()
	sell := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	buy := NewLimitOrder(1002, testSymbol, OrderSideBuy, TimeInForceIOC, "50001", "1.5")

	engine.PlaceOrder(sell)
	engine.PlaceOrder(buy)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 0 {
		t.Fatalf("expected book empty after IOC partial fill and cancel remaining, got %d", book.OrderCount())
	}
	if buy.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected IOC order cancelled after partial fill, got %v", buy.OrderStatus)
	}
	if buy.CancelReason != CancelReasonIOCNotFullFillCancelRemaining {
		t.Fatalf("expected IOC partial cancel reason, got %v", buy.CancelReason)
	}
	if sell.OrderStatus != OrderStatusFullFilled {
		t.Fatalf("expected maker fully filled, got %v", sell.OrderStatus)
	}
}

func TestFOKNotCrossCancels(t *testing.T) {
	engine := newEnabledEngine()
	sell := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "1")
	fok := NewLimitOrder(9999, testSymbol, OrderSideBuy, TimeInForceFOK, "48000", "1")

	engine.PlaceOrder(sell)
	engine.PlaceOrder(fok)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 1 {
		t.Fatalf("expected maker to remain in book, got %d", book.OrderCount())
	}
	if fok.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected FOK not-cross order cancelled, got %v", fok.OrderStatus)
	}
	if fok.CancelReason != CancelReasonFOKNotCross {
		t.Fatalf("expected FOK not-cross cancel reason, got %v", fok.CancelReason)
	}
}

func TestFOKNotFullFillCancels(t *testing.T) {
	engine := newEnabledEngine()
	engine.PlaceOrder(NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "1"))
	engine.PlaceOrder(NewLimitOrder(1002, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "0.5"))

	fok := NewLimitOrder(9999, testSymbol, OrderSideBuy, TimeInForceFOK, "49000", "2")
	engine.PlaceOrder(fok)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 2 {
		t.Fatalf("expected original makers to remain in book, got %d", book.OrderCount())
	}
	if fok.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected FOK not-full-fill order cancelled, got %v", fok.OrderStatus)
	}
	if fok.CancelReason != CancelReasonFOKNotFullFillCancel {
		t.Fatalf("expected FOK not-full-fill cancel reason, got %v", fok.CancelReason)
	}
}

func TestFOKFullFill(t *testing.T) {
	engine := newEnabledEngine()
	sell1 := NewLimitOrder(1001, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "1")
	sell2 := NewLimitOrder(1002, testSymbol, OrderSideSell, TimeInForceGTC, "49000", "1.5")
	fok := NewLimitOrder(9999, testSymbol, OrderSideBuy, TimeInForceFOK, "49000", "2.5")

	engine.PlaceOrder(sell1)
	engine.PlaceOrder(sell2)
	engine.PlaceOrder(fok)

	book := engine.State.MatchContext.GetOrderBook(testSymbol)
	if book.OrderCount() != 0 {
		t.Fatalf("expected book empty after FOK full fill, got %d", book.OrderCount())
	}
	if fok.OrderStatus != OrderStatusFullFilled || sell1.OrderStatus != OrderStatusFullFilled || sell2.OrderStatus != OrderStatusFullFilled {
		t.Fatalf("expected all orders full filled, got fok=%v sell1=%v sell2=%v", fok.OrderStatus, sell1.OrderStatus, sell2.OrderStatus)
	}
}

func TestSTPCancelMakerNonFOK(t *testing.T) {
	service := StpStrategyService{}
	taker := NewLimitOrder(1, testSymbol, OrderSideBuy, TimeInForceGTC, "50000", "1")
	taker.StpAccountID = 1001
	taker.StpStrategy = StpStrategyCancelMaker

	maker := NewLimitOrder(2, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	maker.StpAccountID = 1001

	op, pending := service.Process(taker, maker, nil)

	if op != OpContinue {
		t.Fatalf("expected STP cancel-maker to continue, got %v", op)
	}
	if maker.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected maker cancelled, got %v", maker.OrderStatus)
	}
	if len(pending) != 1 || pending[0] != maker {
		t.Fatalf("expected maker added to pending removes")
	}
}

func TestSTPCancelTakerNonFOK(t *testing.T) {
	service := StpStrategyService{}
	taker := NewLimitOrder(1, testSymbol, OrderSideBuy, TimeInForceGTC, "50000", "1")
	taker.StpAccountID = 1001
	taker.StpStrategy = StpStrategyCancelTaker

	maker := NewLimitOrder(2, testSymbol, OrderSideSell, TimeInForceGTC, "50000", "1")
	maker.StpAccountID = 1001

	op, pending := service.Process(taker, maker, nil)

	if op != OpBreak {
		t.Fatalf("expected STP cancel-taker to break, got %v", op)
	}
	if taker.OrderStatus != OrderStatusCancelled {
		t.Fatalf("expected taker cancelled, got %v", taker.OrderStatus)
	}
	if len(pending) != 0 {
		t.Fatalf("expected no pending removes, got %d", len(pending))
	}
}
