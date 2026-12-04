package load

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/formeo/fbrescue/internal/meta"
	"github.com/formeo/fbrescue/internal/value"
	"github.com/nakagami/firebirdsql"
)

func TestParameterExactNumbers(t *testing.T) {
	tests := []struct {
		in   any
		want any
	}{
		{value.Decimal{Int: math.MaxInt64}, int64(math.MaxInt64)},
		{value.Decimal{Int: 123456789012345678, Scale: -2}, "1234567890123456.78"},
		{value.BigDecimal{Int: new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 127))}, "-170141183460469231731687303715884105728"},
		{value.BigDecimal{Int: big.NewInt(12345), Scale: -4}, "1.2345"},
		{value.DecFloat("1.234567890123456E+300"), "1.234567890123456E+300"},
	}
	for _, tt := range tests {
		got, err := parameter(tt.in, false)
		if err != nil {
			t.Fatalf("parameter(%v): %v", tt.in, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parameter(%v) = %#v (%T), want %#v (%T)", tt.in, got, got, tt.want, tt.want)
		}
	}
}

func TestParameterClock(t *testing.T) {
	stamp, err := parameter(value.Timestamp{Date: 73982, Time: 452967891}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := stamp.(time.Time); !ok || got.Nanosecond() != 789100000 {
		t.Fatalf("timestamp = %#v", stamp)
	}
	zone, err := parameter(value.TimeTZ{UTC: 36000000, Zone: 1439}, false)
	if err != nil {
		t.Fatal(err)
	}
	if zone != "01:00:00.0000 +00:00" {
		t.Errorf("TIME WITH TIME ZONE = %q", zone)
	}
}

func TestParameterArray(t *testing.T) {
	got, err := parameter(value.Array{Values: []any{
		value.Decimal{Int: 1}, value.Decimal{Int: 2},
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	array, ok := got.(firebirdsql.ArrayValue)
	if !ok || !reflect.DeepEqual(array.Elements, []any{int64(1), int64(2)}) {
		t.Fatalf("array = %#v", got)
	}
	if _, err := parameter(value.Array{}, false); err != nil {
		t.Fatalf("empty array: %v", err)
	}
	if got, err := parameter(nil, false); got != nil || err != nil {
		t.Fatalf("NULL = %#v, %v", got, err)
	}
}

func TestParameterRejectsLossyValues(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want string
	}{
		{"raw text", value.Text{S: "\xff", Raw: true}, "not valid UTF-8"},
		{"null array element", value.Array{Values: []any{nil}}, "NULL array elements"},
		{"decfloat array", value.Array{Values: []any{value.DecFloat("1")}}, "DECFLOAT array"},
		{"octets array", value.Array{Values: []any{value.Octets{1}}}, "OCTETS array"},
		{"time zone array", value.Array{Values: []any{value.TimeTZ{}}}, "TIME WITH TIME ZONE array"},
		{"timestamp zone array", value.Array{Values: []any{value.TimestampTZ{}}}, "TIMESTAMP WITH TIME ZONE array"},
		{"rounded scaled array", value.Array{Values: []any{value.Decimal{Int: 9007199254740993, Scale: -2}}}, "lose precision"},
		{"overflow scaled array", value.Array{Values: []any{value.Decimal{Int: math.MaxInt64, Scale: -1}}}, "overflows int64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parameter(tt.in, false); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want text %q", err, tt.want)
			}
		})
	}
	if _, err := parameter(value.Array{Values: []any{value.Decimal{Int: math.MinInt64, Scale: -1}}}, false); err != nil {
		t.Errorf("MinInt64 scaled array element must remain valid: %v", err)
	}
}

func TestStatements(t *testing.T) {
	table := &meta.Table{
		Name: `odd";table`,
		Columns: []*meta.Column{
			{Name: `col"one`, Field: value.Field{DType: value.TypeLong, Length: 4, SubType: 1}, NotNull: true},
		},
	}
	ddl, err := createTable(table)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ddl, "COMMIT") || !strings.HasPrefix(ddl, `CREATE TABLE "odd"";table"`) || !strings.Contains(ddl, `"col""one" NUMERIC(9,0) NOT NULL`) {
		t.Errorf("CREATE TABLE:\n%s", ddl)
	}
	insert := insertStatement(table, table.Columns)
	if insert != `INSERT INTO "odd"";table" ("col""one") VALUES (?)` {
		t.Errorf("INSERT = %s", insert)
	}
	computed := &meta.Table{Name: "C", Columns: []*meta.Column{{Name: "X", Computed: true}}}
	if got := insertStatement(computed, nil); got != `INSERT INTO "C" DEFAULT VALUES` {
		t.Errorf("computed INSERT = %s", got)
	}
}
