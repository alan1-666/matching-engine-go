package matching

// DepthLine represents one price level.
// Orders stay in slice order so we preserve time priority within that level.
type DepthLine struct {
	Price  Decimal
	Orders []*MatchOrder
}

func NewDepthLine(price Decimal) *DepthLine {
	return &DepthLine{Price: price, Orders: make([]*MatchOrder, 0, 4)}
}

func (d *DepthLine) OpenOrder(order *MatchOrder) {
	d.Orders = append(d.Orders, order)
}

func (d *DepthLine) CancelOrder(order *MatchOrder) bool {
	for i, existing := range d.Orders {
		if existing != nil && existing.OrderID == order.OrderID {
			d.removeAt(i)
			return true
		}
	}
	return false
}

func (d *DepthLine) removeAt(index int) {
	d.Orders = append(d.Orders[:index], d.Orders[index+1:]...)
}

func (d *DepthLine) IsEmpty() bool {
	return len(d.Orders) == 0
}

// sideBook is the minimal sorted structure behind bids or asks.
// We keep both a sorted price slice and a map to the actual depth lines.
type sideBook struct {
	descending bool
	prices     []Decimal
	levels     map[Decimal]*DepthLine
}

func newSideBook(descending bool) sideBook {
	return sideBook{
		descending: descending,
		prices:     make([]Decimal, 0, 8),
		levels:     make(map[Decimal]*DepthLine),
	}
}

func (s *sideBook) ensureLevel(price Decimal) *DepthLine {
	if level, ok := s.levels[price]; ok {
		return level
	}

	level := NewDepthLine(price)
	s.levels[price] = level

	insertAt := len(s.prices)
	for i, current := range s.prices {
		cmp := price.Cmp(current)
		// Bids are sorted high -> low, asks low -> high.
		if (s.descending && cmp > 0) || (!s.descending && cmp < 0) {
			insertAt = i
			break
		}
	}

	s.prices = append(s.prices, ZeroDecimal)
	copy(s.prices[insertAt+1:], s.prices[insertAt:])
	s.prices[insertAt] = price
	return level
}

func (s *sideBook) removeLevel(price Decimal) {
	delete(s.levels, price)
	for i, current := range s.prices {
		if current == price {
			s.prices = append(s.prices[:i], s.prices[i+1:]...)
			return
		}
	}
}

func (s *sideBook) bestPrice() (Decimal, bool) {
	if len(s.prices) == 0 {
		return ZeroDecimal, false
	}
	return s.prices[0], true
}

func (s *sideBook) orderedLevels() []*DepthLine {
	levels := make([]*DepthLine, 0, len(s.prices))
	for _, price := range s.prices {
		levels = append(levels, s.levels[price])
	}
	return levels
}

// OrderBook keeps the visible book plus a direct order lookup map.
// The lookup map makes cancel/amend operations straightforward.
type OrderBook struct {
	Symbol          string
	buy             sideBook
	sell            sideBook
	buyMarketQueue  []*MatchOrder
	sellMarketQueue []*MatchOrder
	orderMap        map[int64]*MatchOrder
}

func NewOrderBook(symbol string) *OrderBook {
	return &OrderBook{
		Symbol:          symbol,
		buy:             newSideBook(true),
		sell:            newSideBook(false),
		buyMarketQueue:  make([]*MatchOrder, 0, 4),
		sellMarketQueue: make([]*MatchOrder, 0, 4),
		orderMap:        make(map[int64]*MatchOrder),
	}
}

func (b *OrderBook) IsOrderExists(orderID int64) bool {
	_, ok := b.orderMap[orderID]
	return ok
}

func (b *OrderBook) GetOrder(orderID int64) *MatchOrder {
	return b.orderMap[orderID]
}

func (b *OrderBook) AddOrder(order *MatchOrder) {
	order.ensureDefaults()
	if order.IsLimit() {
		// Limit orders enter a price level and also get indexed in the global order map.
		side := b.sideFor(order)
		level := side.ensureLevel(order.DelegatePrice)
		level.OpenOrder(order)
		b.orderMap[order.OrderID] = order
		return
	}
	// Market orders are queued because the Java design treats them as always taker-side work.
	b.sendMarketOrder(order)
}

func (b *OrderBook) RemoveOrder(order *MatchOrder) {
	if order == nil {
		return
	}

	if order.IsLimit() {
		if !b.IsOrderExists(order.OrderID) {
			return
		}

		side := b.sideFor(order)
		level := side.levels[order.DelegatePrice]
		if level != nil {
			level.CancelOrder(order)
			if level.IsEmpty() {
				side.removeLevel(order.DelegatePrice)
			}
		}
		delete(b.orderMap, order.OrderID)
		return
	}

	b.removeMarketOrder(order)
}

func (b *OrderBook) RemoveFromOrderMapOnly(orderID int64) {
	delete(b.orderMap, orderID)
}

func (b *OrderBook) AmendOrder(amendedOrder *MatchOrder) {
	original := b.orderMap[amendedOrder.OrderID]
	if original == nil {
		return
	}
	// The Java version models amend as "remove old order then add the new order".
	b.RemoveOrder(original)
	b.AddOrder(amendedOrder)
}

func (b *OrderBook) IsCross(order *MatchOrder) bool {
	if order.IsMarket() {
		return true
	}

	if order.IsBuy() {
		bestAsk, ok := b.sell.bestPrice()
		return ok && order.DelegatePrice.Cmp(bestAsk) >= 0
	}

	bestBid, ok := b.buy.bestPrice()
	return ok && order.DelegatePrice.Cmp(bestBid) <= 0
}

func (b *OrderBook) IsCrossAtPrice(order *MatchOrder, linePrice Decimal) bool {
	// During matching we compare against the current price level, not just the best price.
	if order.IsMarket() {
		return true
	}

	if order.IsBuy() {
		return order.DelegatePrice.Cmp(linePrice) >= 0
	}
	return order.DelegatePrice.Cmp(linePrice) <= 0
}

func (b *OrderBook) BestAskPrice() (Decimal, bool) {
	return b.sell.bestPrice()
}

func (b *OrderBook) BestBidPrice() (Decimal, bool) {
	return b.buy.bestPrice()
}

func (b *OrderBook) MarketOrderMatchInstantly(order *MatchOrder) bool {
	// Only the head market order in the same-side queue can match immediately.
	return len(*b.marketQueueFor(order)) == 0
}

func (b *OrderBook) OrderCount() int {
	return len(b.orderMap)
}

func (b *OrderBook) BuyLevels() []*DepthLine {
	return b.buy.orderedLevels()
}

func (b *OrderBook) SellLevels() []*DepthLine {
	return b.sell.orderedLevels()
}

func (b *OrderBook) sideFor(order *MatchOrder) *sideBook {
	if order.OrderSide == OrderSideBuy {
		return &b.buy
	}
	return &b.sell
}

func (b *OrderBook) oppositeSideFor(order *MatchOrder) *sideBook {
	if order.OrderSide == OrderSideBuy {
		return &b.sell
	}
	return &b.buy
}

func (b *OrderBook) marketQueueFor(order *MatchOrder) *[]*MatchOrder {
	if order.IsBuy() {
		return &b.buyMarketQueue
	}
	return &b.sellMarketQueue
}

func (b *OrderBook) sendMarketOrder(order *MatchOrder) {
	queue := b.marketQueueFor(order)
	*queue = append(*queue, order)
}

func (b *OrderBook) removeMarketOrder(order *MatchOrder) {
	queue := b.marketQueueFor(order)
	for i, existing := range *queue {
		if existing != nil && existing.OrderID == order.OrderID {
			*queue = append((*queue)[:i], (*queue)[i+1:]...)
			return
		}
	}
}
