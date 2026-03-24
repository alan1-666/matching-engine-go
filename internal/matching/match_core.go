package matching

func doMatch(newOrder, oppositeOrder *MatchOrder, depthLine *DepthLine, index int, orderBook *OrderBook) bool {
	matchedQty := newOrder.MatchedQty(oppositeOrder.RemainingQuantity())
	newOrder.UpdateFilledQuantity(matchedQty)
	oppositeOrder.UpdateFilledQuantity(matchedQty)

	if oppositeOrder.FullFilled() {
		depthLine.removeAt(index)
		orderBook.RemoveFromOrderMapOnly(oppositeOrder.OrderID)
		return true
	}
	return false
}
