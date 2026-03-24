package matching

import (
	"fmt"
	"strconv"
	"strings"
)

const decimalScale int64 = 100000000

var ZeroDecimal = Decimal{}

// Decimal uses an int64 fixed-point representation with 8 fractional digits.
// It keeps the matching logic deterministic and avoids pulling in a big-decimal dependency.
type Decimal struct {
	value int64
}

func MustParseDecimal(input string) Decimal {
	decimal, err := ParseDecimal(input)
	if err != nil {
		panic(err)
	}
	return decimal
}

func ParseDecimal(input string) (Decimal, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return ZeroDecimal, fmt.Errorf("empty decimal")
	}

	sign := int64(1)
	if strings.HasPrefix(s, "-") {
		sign = -1
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}

	if s == "" {
		return ZeroDecimal, fmt.Errorf("invalid decimal")
	}

	parts := strings.SplitN(s, ".", 2)
	wholePart := parts[0]
	if wholePart == "" {
		wholePart = "0"
	}

	whole, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil {
		return ZeroDecimal, err
	}

	fractional := ""
	if len(parts) == 2 {
		fractional = parts[1]
		// Keep the implementation simple and deterministic for order-book math.
		if len(fractional) > 8 {
			return ZeroDecimal, fmt.Errorf("decimal scale exceeds 8: %s", input)
		}
	}

	for len(fractional) < 8 {
		fractional += "0"
	}

	fraction := int64(0)
	if fractional != "" {
		fraction, err = strconv.ParseInt(fractional, 10, 64)
		if err != nil {
			return ZeroDecimal, err
		}
	}

	return Decimal{value: sign * (whole*decimalScale + fraction)}, nil
}

func NewDecimalFromInt(value int64) Decimal {
	return Decimal{value: value * decimalScale}
}

func (d Decimal) Add(other Decimal) Decimal {
	return Decimal{value: d.value + other.value}
}

func (d Decimal) Sub(other Decimal) Decimal {
	return Decimal{value: d.value - other.value}
}

func (d Decimal) Cmp(other Decimal) int {
	switch {
	case d.value < other.value:
		return -1
	case d.value > other.value:
		return 1
	default:
		return 0
	}
}

func (d Decimal) Min(other Decimal) Decimal {
	if d.Cmp(other) <= 0 {
		return d
	}
	return other
}

func (d Decimal) GreaterOrEqual(other Decimal) bool {
	return d.Cmp(other) >= 0
}

func (d Decimal) GreaterThanZero() bool {
	return d.value > 0
}

func (d Decimal) IsZero() bool {
	return d.value == 0
}

func (d Decimal) String() string {
	if d.value == 0 {
		return "0"
	}

	sign := ""
	value := d.value
	if value < 0 {
		sign = "-"
		value = -value
	}

	whole := value / decimalScale
	fractional := value % decimalScale
	if fractional == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}

	fractionalString := fmt.Sprintf("%08d", fractional)
	fractionalString = strings.TrimRight(fractionalString, "0")
	return fmt.Sprintf("%s%d.%s", sign, whole, fractionalString)
}
