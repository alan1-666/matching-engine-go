package matching

// MatchOrder is the in-memory order model shared by the engine, order book, and tests.
// It mirrors the Java version closely so the behavior stays easy to compare.
type MatchOrder struct {
	OrderID       int64
	ClientOID     string
	AccountID     int64
	SymbolID      string
	OrderType     OrderType
	OrderSide     OrderSide
	TimeInForce   TimeInForce
	DelegatePrice Decimal
	DelegateCount Decimal
	DealtCount    Decimal
	OrderStatus   OrderStatus
	CreateTime    int64
	UpdateTime    int64
	StpAccountID  int64
	StpStrategy   StpStrategy
	CancelReason  CancelReason
}

// NewLimitOrder is a small helper for tests and demos.
func NewLimitOrder(orderID int64, symbol string, side OrderSide, tif TimeInForce, price, qty string) *MatchOrder {
	return &MatchOrder{
		OrderID:       orderID,
		SymbolID:      symbol,
		OrderType:     OrderTypeLimit,
		OrderSide:     side,
		TimeInForce:   tif,
		DelegatePrice: MustParseDecimal(price),
		DelegateCount: MustParseDecimal(qty),
		OrderStatus:   OrderStatusNew,
		CancelReason:  CancelReasonNone,
	}
}

// NewMarketOrder is kept for parity with the Java design even though the current tests
// focus mostly on limit-order flows.
func NewMarketOrder(orderID int64, symbol string, side OrderSide, qty string) *MatchOrder {
	return &MatchOrder{
		OrderID:       orderID,
		SymbolID:      symbol,
		OrderType:     OrderTypeMarket,
		OrderSide:     side,
		TimeInForce:   TimeInForceGTC,
		DelegateCount: MustParseDecimal(qty),
		OrderStatus:   OrderStatusNew,
		CancelReason:  CancelReasonNone,
	}
}

func (o *MatchOrder) ensureDefaults() {
	// This allows callers to build orders manually without setting every field.
	if o.OrderStatus == OrderStatusUnknown {
		o.OrderStatus = OrderStatusNew
	}
	if o.CancelReason == 0 {
		o.CancelReason = CancelReasonNone
	}
}

func (o *MatchOrder) IsLimit() bool {
	return o.OrderType == OrderTypeLimit
}

func (o *MatchOrder) IsMarket() bool {
	return o.OrderType == OrderTypeMarket
}

func (o *MatchOrder) Reject() {
	o.OrderStatus = OrderStatusRejected
}

func (o *MatchOrder) Cancel(reason CancelReason) {
	o.CancelReason = reason
	o.OrderStatus = OrderStatusCancelled
}

func (o *MatchOrder) IsBuy() bool {
	return o.OrderSide == OrderSideBuy
}

func (o *MatchOrder) IsMatchOver() bool {
	return o.OrderStatus.Over()
}

func (o *MatchOrder) RemainingQuantity() Decimal {
	// The remaining quantity is what the order can still use to match against the book.
	return o.DelegateCount.Sub(o.DealtCount)
}

func (o *MatchOrder) UpdateFilledQuantity(matchedQty Decimal) {
	o.DealtCount = o.DealtCount.Add(matchedQty)
	if o.FullFilled() {
		o.OrderStatus = OrderStatusFullFilled
		return
	}
	if o.DealtCount.GreaterThanZero() {
		o.OrderStatus = OrderStatusPartiallyFilled
	}
}

func (o *MatchOrder) FullFilled() bool {
	return o.DealtCount.GreaterOrEqual(o.DelegateCount)
}

func (o *MatchOrder) IsFOK() bool {
	return o.TimeInForce == TimeInForceFOK
}

func (o *MatchOrder) MatchedQty(oppositeRemainingQty Decimal) Decimal {
	// Each trade consumes the smaller remaining quantity between taker and maker.
	return o.RemainingQuantity().Min(oppositeRemainingQty)
}

func (o *MatchOrder) DeepCopy() *MatchOrder {
	// FOK pre-checks simulate fills on a copy first so the real order state is untouched.
	copy := *o
	return &copy
}
