package matching

// MatchConfig carries per-symbol switches and limits.
type MatchConfig struct {
	Symbol                 string
	Enabled                bool
	MarketOrderHangingTime int64
}

// MatchContext owns all order books, keyed by trading symbol.
type MatchContext struct {
	orderBookMap map[string]*OrderBook
}

func NewMatchContext() *MatchContext {
	return &MatchContext{
		orderBookMap: make(map[string]*OrderBook),
	}
}

func (c *MatchContext) AddOrderBook(orderBook *OrderBook) {
	c.orderBookMap[orderBook.Symbol] = orderBook
}

func (c *MatchContext) GetOrderBook(symbol string) *OrderBook {
	return c.orderBookMap[symbol]
}

// MatchEngineState is the single-threaded "business state" the engine mutates.
type MatchEngineState struct {
	configMap    map[string]MatchConfig
	MatchContext *MatchContext
}

func NewMatchEngineState() *MatchEngineState {
	return &MatchEngineState{
		configMap:    make(map[string]MatchConfig),
		MatchContext: NewMatchContext(),
	}
}

func (s *MatchEngineState) GetMatchConfig(symbol string) (MatchConfig, bool) {
	config, ok := s.configMap[symbol]
	return config, ok
}

func (s *MatchEngineState) AddMatchConfig(config MatchConfig) {
	s.configMap[config.Symbol] = config
}
