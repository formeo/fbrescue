// sample damages a copy of a database in one of the ways of internal/damage,
// the same way TestRecovery does. tools/sample/sample.sh uses it to build the
// synthetic case of the sample recovery report.
//
// Usage: go run ./tools/sample <input.fdb> <output.fdb> <damage kind> <seed>
package main

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"

	"github.com/formeo/fbrescue/internal/damage"
)

func main() {
	if len(os.Args) != 5 {
		fail(fmt.Errorf("usage: go run ./tools/sample <input.fdb> <output.fdb> <damage kind> <seed>"))
	}
	in, out, kind := os.Args[1], os.Args[2], os.Args[3]
	seed, err := strconv.ParseUint(os.Args[4], 10, 64)
	if err != nil {
		fail(err)
	}
	b, err := os.ReadFile(in)
	if err != nil {
		fail(err)
	}
	ps := int(binary.LittleEndian.Uint16(b[0x10:]))
	for ki, k := range damage.Kinds {
		if k.Name != kind {
			continue
		}
		b, ok := k.Apply(b, ps, rand.New(rand.NewPCG(seed, uint64(ki))))
		if !ok {
			fail(fmt.Errorf("%s: nothing to damage in %s", kind, in))
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			fail(err)
		}
		return
	}
	fail(fmt.Errorf("unknown damage kind %q", kind))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
