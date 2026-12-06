package core

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// FormatFloat renders a float32 as the shortest decimal text that reads back as the same value,
// always with a decimal point, and in E notation below 1e-3 and from 1e7 up (1.0, 0.25, 1.0E7).
// Scene and OBJ files use this form for every coordinate, so it must stay exactly as it is.
func FormatFloat(f float32) string {
	if f != f {
		return "NaN"
	}
	if math.IsInf(float64(f), 1) {
		return "Infinity"
	}
	if math.IsInf(float64(f), -1) {
		return "-Infinity"
	}
	if f == 0 {
		if math.Signbit(float64(f)) {
			return "-0.0"
		}
		return "0.0"
	}
	s := strconv.FormatFloat(float64(f), 'e', -1, 32) // d.ddde±xx
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	ePos := strings.IndexByte(s, 'e')
	mant := s[:ePos]
	exp, _ := strconv.Atoi(s[ePos+1:])
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == 1 && math.Abs(float64(f)) < 1.17549435e-38 {
		// Tiny subnormal values always show two digits (1.4E-45).
		s2 := strconv.FormatFloat(float64(f), 'e', 1, 32)
		if g, err := strconv.ParseFloat(s2, 32); err == nil && float32(g) == f || err == nil && float32(g) == -f {
			if s2[0] == '-' {
				s2 = s2[1:]
			}
			mant = s2[:strings.IndexByte(s2, 'e')]
			exp, _ = strconv.Atoi(s2[strings.IndexByte(s2, 'e')+1:])
			digits = strings.Replace(mant, ".", "", 1)
		}
	}
	var out string
	a := math.Abs(float64(f))
	if a >= 1e-3 && a < 1e7 {
		pointPos := exp + 1 // digits before the decimal point
		if pointPos <= 0 {
			out = "0." + strings.Repeat("0", -pointPos) + digits
		} else if pointPos >= len(digits) {
			out = digits + strings.Repeat("0", pointPos-len(digits)) + ".0"
		} else {
			out = digits[:pointPos] + "." + digits[pointPos:]
		}
	} else {
		frac := digits[1:]
		if frac == "" {
			frac = "0"
		}
		out = digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
	}
	if neg {
		return "-" + out
	}
	return out
}

// DecFormat formats v like a decimal pattern such as "#.###" or "0.##", rounding half up or
// half even on the exact binary value.
// minInt is the minimum integer digits (0 for "#", 1 for "0").
func DecFormat(v float64, maxFrac, minInt int, halfUp bool) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "NaN"
	}
	neg := math.Signbit(v)
	r := new(big.Rat)
	r.SetFloat64(math.Abs(v))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(maxFrac)), nil)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	num, den := scaled.Num(), scaled.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	twice := new(big.Int).Mul(rem, big.NewInt(2))
	cmp := twice.Cmp(den)
	if cmp > 0 || (cmp == 0 && (halfUp || q.Bit(0) == 1)) {
		q.Add(q, big.NewInt(1))
	}
	str := q.String()
	for len(str) <= maxFrac {
		str = "0" + str
	}
	ip := str[:len(str)-maxFrac]
	fp := strings.TrimRight(str[len(str)-maxFrac:], "0")
	ip = strings.TrimLeft(ip, "0")
	if ip == "" {
		ip = "0"
	}
	res := ip
	if fp != "" {
		res += "." + fp
	}
	if neg {
		res = "-" + res
	}
	return res
}

// LCC is the "#.###" pattern used for the weight values in exported files.
func LCC(f float32) string { return DecFormat(float64(f), 3, 0, false) }

// F2 formats a number for on-screen readouts ("0.##", HALF_UP, no "-0").
func F2(f float32) string {
	if f != f || math.IsInf(float64(f), 0) {
		return "0"
	}
	s := DecFormat(float64(f), 2, 1, true)
	if s == "-0" {
		return "0"
	}
	return s
}

// ParseFloat reads a float32 and returns ok=false for NaN, infinities and anything unreadable.
func ParseFloat(s string) (float32, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if n := len(s); n > 1 {
		switch s[n-1] {
		case 'f', 'F', 'd', 'D':
			if c := s[n-2]; (c >= '0' && c <= '9') || c == '.' {
				s = s[:n-1]
			}
		}
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "inf") || strings.Contains(low, "nan") || strings.Contains(s, "_") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 32)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return float32(v), true
}

// Parse returns the number or 0 when it cannot be read.
func Parse(s string) float32 {
	v, _ := ParseFloat(s)
	return v
}

func IsNumber(s string) bool { _, ok := ParseFloat(s); return ok }
