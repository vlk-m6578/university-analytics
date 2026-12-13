package statistics

import "math"

func normalPDF(z float64) float64 {
	return math.Exp(-z*z/2) / math.Sqrt(2*math.Pi)
}

func normalCDF(z float64) float64 {
	return 0.5 * math.Erfc(-z/math.Sqrt2)
}

// simpson integrates f over [a, b] using n intervals (n must be even).
func simpson(f func(float64) float64, a, b float64, n int) float64 {
	h := (b - a) / float64(n)
	sum := f(a) + f(b)
	for i := 1; i < n; i++ {
		x := a + float64(i)*h
		if i%2 == 1 {
			sum += 4 * f(x)
		} else {
			sum += 2 * f(x)
		}
	}
	return sum * h / 3
}

// rangeProb is P(range of k standard normals < w).
func rangeProb(w float64, k int) float64 {
	if w <= 0 {
		return 0
	}
	km1 := float64(k - 1)
	if w >= 12 {
		return 1
	}
	return float64(k) * simpson(func(z float64) float64 {
		d := normalCDF(z) - normalCDF(z-w)
		if d <= 0 {
			return 0
		}
		if k == 3 {
			return normalPDF(z) * d * d
		}
		return normalPDF(z) * math.Pow(d, km1)
	}, -8, 8, 64)
}

// studentizedRangeCDF is P(Q < q) for k groups and df degrees of freedom.
func studentizedRangeCDF(q float64, k int, df float64) float64 {
	if q <= 0 {
		return 0
	}
	if k == 2 {
		return 1 - fUpperP(q*q/2, 1, df)
	}
	if df > 100000 {
		return rangeProb(q, k)
	}

	sd := 1 / math.Sqrt(2*df)
	lo := math.Max(1e-6, 1-8*sd)
	hi := 1 + 10*sd
	steps := 48
	if df < 32 {
		steps = 128
	}
	if df < 10 {
		hi = 8
		steps = 256
	}

	lg, _ := math.Lgamma(df / 2)
	logConst := math.Ln2 + df/2*math.Log(df/2) - lg

	p := simpson(func(s float64) float64 {
		density := math.Exp(logConst + (df-1)*math.Log(s) - df*s*s/2)
		return density * rangeProb(q*s, k)
	}, lo, hi, steps)

	return math.Min(1, math.Max(0, p))
}

// studentizedRangeP is the upper-tail probability P(Q >= q).
func studentizedRangeP(q float64, k int, df float64) float64 {
	return math.Max(0, 1-studentizedRangeCDF(q, k, df))
}

// fUpperP is P(F >= f) for an F(df1, df2) distribution.
func fUpperP(f, df1, df2 float64) float64 {
	if f <= 0 {
		return 1
	}
	return regIncBeta(df2/(df2+df1*f), df2/2, df1/2)
}
