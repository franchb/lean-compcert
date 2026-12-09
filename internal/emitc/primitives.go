package emitc

import (
	"fmt"
	"strconv"
	"strings"
)

type primitive struct {
	params []string
	result string
}

// lookupPrimitive accepts exactly the unsigned primitive matrix of lean-go's
// native emitter: arithmetic, bitwise operations, shifts, division,
// remainder and comparisons on UInt8..UInt64, and the width conversions.
func lookupPrimitive(name string) (primitive, bool) {
	width, op, ok := strings.Cut(name, ".")
	if _, scalar := scalarBits[width]; !ok || !scalar {
		return primitive{}, false
	}
	two := []string{width, width}
	switch op {
	case "add", "sub", "mul", "div", "mod", "land", "lor", "xor", "shiftLeft", "shiftRight":
		return primitive{two, width}, true
	case "complement":
		return primitive{[]string{width}, width}, true
	case "decEq", "decLt", "decLe":
		return primitive{two, "Bool"}, true
	}
	if target, conv := strings.CutPrefix(op, "to"); conv && target != width {
		if _, known := scalarBits[target]; known {
			return primitive{[]string{width}, target}, true
		}
	}
	return primitive{}, false
}

func parseLiteral(text string, bits int) (uint64, error) {
	v, err := strconv.ParseUint(text, 10, bits)
	if err != nil {
		return 0, fmt.Errorf("literal %q does not fit %d bits", text, bits)
	}
	return v, nil
}

// cLiteral writes an unsigned constant with an explicit type.
func cLiteral(bits int, v uint64) string {
	if bits == 64 {
		return fmt.Sprintf("((uint64_t)%dULL)", v)
	}
	return fmt.Sprintf("((uint%d_t)%dU)", bits, v)
}

// primitiveC returns a C expression for a primitive applied to variables.
// The result is always fully defined C for every operand value:
//   - operands are widened to uint64_t before arithmetic, so uint8_t and
//     uint16_t never promote to (signed) int and overflow it;
//   - the result is cast back to the Lean width (unsigned conversion is
//     reduction modulo 2^N in C);
//   - x/0 = 0 and x%0 = x as in Lean, without executing a C division by 0;
//   - shift counts are reduced modulo the width, as Lean does, before C
//     shifts a 64-bit value by less than 64.
func primitiveC(name string, args []string) string {
	width, op, _ := strings.Cut(name, ".")
	bits := scalarBits[width]
	t := fmt.Sprintf("uint%d_t", bits)
	w := func(a string) string { return "(uint64_t)" + a }
	cast := func(e string) string { return "(" + t + ")(" + e + ")" }
	switch op {
	case "add":
		return cast(w(args[0]) + " + " + w(args[1]))
	case "sub":
		return cast(w(args[0]) + " - " + w(args[1]))
	case "mul":
		return cast(w(args[0]) + " * " + w(args[1]))
	case "div":
		return fmt.Sprintf("(%s == 0U ? %s : %s)", args[1], cLiteral(bits, 0), cast(w(args[0])+" / "+w(args[1])))
	case "mod":
		return fmt.Sprintf("(%s == 0U ? %s : %s)", args[1], args[0], cast(w(args[0])+" % "+w(args[1])))
	case "land":
		return cast(w(args[0]) + " & " + w(args[1]))
	case "lor":
		return cast(w(args[0]) + " | " + w(args[1]))
	case "xor":
		return cast(w(args[0]) + " ^ " + w(args[1]))
	case "complement":
		return cast("~" + w(args[0]))
	case "shiftLeft":
		return cast(fmt.Sprintf("%s << (unsigned)(%s %% %dU)", w(args[0]), w(args[1]), bits))
	case "shiftRight":
		return cast(fmt.Sprintf("%s >> (unsigned)(%s %% %dU)", w(args[0]), w(args[1]), bits))
	case "decEq":
		return fmt.Sprintf("(uint8_t)(%s == %s)", w(args[0]), w(args[1]))
	case "decLt":
		return fmt.Sprintf("(uint8_t)(%s < %s)", w(args[0]), w(args[1]))
	case "decLe":
		return fmt.Sprintf("(uint8_t)(%s <= %s)", w(args[0]), w(args[1]))
	}
	target := strings.TrimPrefix(op, "to")
	return fmt.Sprintf("(uint%d_t)%s", scalarBits[target], args[0])
}
