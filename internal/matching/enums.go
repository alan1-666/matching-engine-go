package matching

type OrderType int

const (
	OrderTypeUnknown OrderType = iota
	OrderTypeLimit
	OrderTypeMarket
)

type OrderSide int

const (
	OrderSideUnknown OrderSide = iota
	OrderSideBuy
	OrderSideSell
)

type TimeInForce int

const (
	TimeInForceUnknown TimeInForce = iota
	TimeInForceGTC
	TimeInForceIOC
	TimeInForceFOK
	TimeInForcePostOnly
)

type OrderStatus int

const (
	OrderStatusUnknown OrderStatus = iota
	OrderStatusNew
	OrderStatusCancelled
	OrderStatusPartiallyFilled
	OrderStatusFullFilled
	OrderStatusRejected
)

func (s OrderStatus) Over() bool {
	return s == OrderStatusCancelled || s == OrderStatusFullFilled || s == OrderStatusRejected
}

type CancelReason int

const (
	CancelReasonNone CancelReason = iota
	CancelReasonPostOnlyCross
	CancelReasonIOCNotCross
	CancelReasonFOKNotCross
	CancelReasonSTPCancel
	CancelReasonIOCNotFullFillCancelRemaining
	CancelReasonFOKNotFullFillCancel
)

type StpStrategy int

const (
	StpStrategyUnknown StpStrategy = iota
	StpStrategyDefault
	StpStrategyCancelMaker
	StpStrategyCancelTaker
	StpStrategyCancelBoth
)

type Op int

const (
	OpNormal Op = iota
	OpBreak
	OpContinue
)
