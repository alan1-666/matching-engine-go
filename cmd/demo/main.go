package main

import (
	"fmt"

	matching "laser-matching-engine-go/internal/matching"
)

const symbol = "SPOT_BTC_USDT"

func main() {
	engine := matching.NewMatchEngine()
	engine.State.AddMatchConfig(matching.MatchConfig{
		Symbol:  symbol,
		Enabled: true,
	})

	// This sequence shows three common outcomes:
	// 1. resting sell orders entering the book
	// 2. a GTC buy partially filling and leaving a remainder
	// 3. IOC and FOK following their own cancellation/full-fill rules
	orders := []*matching.MatchOrder{
		matching.NewLimitOrder(1001, symbol, matching.OrderSideSell, matching.TimeInForceGTC, "50000", "1"),
		matching.NewLimitOrder(1002, symbol, matching.OrderSideSell, matching.TimeInForceGTC, "50001", "0.8"),
		matching.NewLimitOrder(1003, symbol, matching.OrderSideBuy, matching.TimeInForceGTC, "50000.5", "1.2"),
		matching.NewLimitOrder(1004, symbol, matching.OrderSideBuy, matching.TimeInForceIOC, "49999", "0.5"),
		matching.NewLimitOrder(1005, symbol, matching.OrderSideBuy, matching.TimeInForceFOK, "50001", "0.6"),
	}

	for _, order := range orders {
		engine.PlaceOrder(order)
		printOrderResult(order)
	}

	fmt.Println()
	fmt.Println("Final book snapshot")
	printBook(engine.State.MatchContext.GetOrderBook(symbol))
}

func printOrderResult(order *matching.MatchOrder) {
	fmt.Printf(
		"order=%d side=%s tif=%s price=%s qty=%s status=%s dealt=%s remaining=%s cancelReason=%s\n",
		order.OrderID,
		sideLabel(order.OrderSide),
		tifLabel(order.TimeInForce),
		order.DelegatePrice.String(),
		order.DelegateCount.String(),
		statusLabel(order.OrderStatus),
		order.DealtCount.String(),
		order.RemainingQuantity().String(),
		cancelReasonLabel(order.CancelReason),
	)
}

func printBook(book *matching.OrderBook) {
	if book == nil {
		fmt.Println("book is empty")
		return
	}

	fmt.Println("asks")
	for _, level := range book.SellLevels() {
		fmt.Printf("  price=%s orders=%d\n", level.Price.String(), len(level.Orders))
		for _, order := range level.Orders {
			fmt.Printf(
				"    id=%d qty=%s dealt=%s status=%s\n",
				order.OrderID,
				order.DelegateCount.String(),
				order.DealtCount.String(),
				statusLabel(order.OrderStatus),
			)
		}
	}

	fmt.Println("bids")
	for _, level := range book.BuyLevels() {
		fmt.Printf("  price=%s orders=%d\n", level.Price.String(), len(level.Orders))
		for _, order := range level.Orders {
			fmt.Printf(
				"    id=%d qty=%s dealt=%s status=%s\n",
				order.OrderID,
				order.DelegateCount.String(),
				order.DealtCount.String(),
				statusLabel(order.OrderStatus),
			)
		}
	}
}

func sideLabel(side matching.OrderSide) string {
	switch side {
	case matching.OrderSideBuy:
		return "BUY"
	case matching.OrderSideSell:
		return "SELL"
	default:
		return "UNKNOWN"
	}
}

func tifLabel(tif matching.TimeInForce) string {
	switch tif {
	case matching.TimeInForceGTC:
		return "GTC"
	case matching.TimeInForceIOC:
		return "IOC"
	case matching.TimeInForceFOK:
		return "FOK"
	case matching.TimeInForcePostOnly:
		return "POST_ONLY"
	default:
		return "UNKNOWN"
	}
}

func statusLabel(status matching.OrderStatus) string {
	switch status {
	case matching.OrderStatusNew:
		return "NEW"
	case matching.OrderStatusCancelled:
		return "CANCELLED"
	case matching.OrderStatusPartiallyFilled:
		return "PARTIALLY_FILLED"
	case matching.OrderStatusFullFilled:
		return "FULL_FILLED"
	case matching.OrderStatusRejected:
		return "REJECTED"
	default:
		return "UNKNOWN"
	}
}

func cancelReasonLabel(reason matching.CancelReason) string {
	switch reason {
	case matching.CancelReasonNone:
		return "NONE"
	case matching.CancelReasonPostOnlyCross:
		return "POST_ONLY_CROSS"
	case matching.CancelReasonIOCNotCross:
		return "IOC_NOT_CROSS"
	case matching.CancelReasonFOKNotCross:
		return "FOK_NOT_CROSS"
	case matching.CancelReasonSTPCancel:
		return "STP_CANCEL"
	case matching.CancelReasonIOCNotFullFillCancelRemaining:
		return "IOC_NOT_FULLFILL_CANCEL_REMAINING"
	case matching.CancelReasonFOKNotFullFillCancel:
		return "FOK_NOT_FULLFILL_CANCEL"
	default:
		return "UNKNOWN"
	}
}
