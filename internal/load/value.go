package load

import (
	"fmt"
	"math"
	"time"

	"github.com/formeo/fbrescue/internal/value"
	"github.com/nakagami/firebirdsql"
)

// parameter converts a recovered value to a driver parameter without sending
// exact numbers through float64. inArray identifies driver conversions whose
// array implementation is more limited than its scalar implementation.
func parameter(v any, inArray bool) (any, error) {
	switch x := v.(type) {
	case nil:
		if inArray {
			return nil, fmt.Errorf("NULL array elements are not supported by Firebird")
		}
		return nil, nil
	case value.Decimal:
		if x.Scale == 0 {
			return x.Int, nil
		}
		if inArray {
			if err := checkScaledArrayDecimal(x); err != nil {
				return nil, err
			}
		}
		return x.String(), nil
	case value.BigDecimal:
		return x.String(), nil
	case value.DecFloat:
		if inArray {
			return nil, fmt.Errorf("DECFLOAT array elements are not supported by the loader")
		}
		return string(x), nil
	case float32, float64, bool:
		return x, nil
	case value.Date:
		return time.Parse("2006-01-02", x.String())
	case value.Time:
		return time.Parse("15:04:05.0000", x.String())
	case value.Timestamp:
		return time.Parse("2006-01-02 15:04:05.0000", x.String())
	case value.TimeTZ:
		if inArray {
			return nil, fmt.Errorf("TIME WITH TIME ZONE array elements are not supported by the loader")
		}
		return x.Format()
	case value.TimestampTZ:
		if inArray {
			return nil, fmt.Errorf("TIMESTAMP WITH TIME ZONE array elements are not supported by the loader")
		}
		return x.Format()
	case value.Text:
		if x.Raw {
			return nil, fmt.Errorf("text is not valid UTF-8; use --charset for CHARACTER SET NONE data")
		}
		return x.S, nil
	case value.Octets:
		if inArray {
			return nil, fmt.Errorf("OCTETS array elements are not supported by the loader")
		}
		return []byte(x), nil
	case value.Array:
		elements := make([]any, len(x.Values))
		for i, element := range x.Values {
			var err error
			elements[i], err = parameter(element, true)
			if err != nil {
				return nil, fmt.Errorf("array element %d: %w", i, err)
			}
		}
		return firebirdsql.ArrayValue{Elements: elements}, nil
	default:
		return nil, fmt.Errorf("unsupported recovered value of type %T", v)
	}
}

// checkScaledArrayDecimal models the driver's float64 array path and rejects
// rounding or overflow instead of allowing a silently changed exact value.
func checkScaledArrayDecimal(x value.Decimal) error {
	const int64Limit = 9223372036854775808.0 // 2^63
	rounded := math.Round(x.Float() * math.Pow10(-int(x.Scale)))
	if math.IsNaN(rounded) || math.IsInf(rounded, 0) || rounded < -int64Limit || rounded >= int64Limit {
		return fmt.Errorf("scaled array element %s overflows int64 in the Firebird driver", x.String())
	}
	if int64(rounded) != x.Int {
		return fmt.Errorf("scaled array element %s would lose precision in the Firebird driver", x.String())
	}
	return nil
}
