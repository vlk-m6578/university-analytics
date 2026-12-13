package statistics

import "math"

type JackknifeResult struct {
	Availability
	BaseDiff float64
	BaseP    float64
	PValues  []float64
}

// Keep sufficient statistics so that a complete leave-one-out pass takes O(n).
type sampleStats struct {
	n        int
	mean, m2 float64
}

func summarize(values []float64) sampleStats {
	stat := sampleStats{n: len(values), mean: Mean(values)}
	for _, x := range values {
		stat.m2 += (x - stat.mean) * (x - stat.mean)
	}
	return stat
}

func (s sampleStats) omit(x float64) sampleStats {
	m := s.mean + (s.mean-x)/float64(s.n-1)
	m2 := s.m2 - (x-s.mean)*(x-m)
	// Exam scores are integers. Guard against cancellation for a constant remainder.
	if m2 < 1e-10 {
		m2 = 0
	}
	return sampleStats{s.n - 1, m, m2}
}

func welchPValue(a, b sampleStats) (float64, bool) {
	if a.n < 2 || b.n < 2 {
		return 1, false
	}
	va := a.m2 / float64(a.n) / float64(a.n-1)
	vb := b.m2 / float64(b.n) / float64(b.n-1)
	if va+vb == 0 {
		return 1, false
	}
	t := (a.mean - b.mean) / math.Sqrt(va+vb)
	df := (va + vb) * (va + vb) / (va*va/float64(a.n-1) + vb*vb/float64(b.n-1))
	return regIncBeta(df/(df+t*t), df/2, .5), true
}

func JackknifeDiffMeans(a, b []float64) JackknifeResult {
	left, right := summarize(a), summarize(b)
	r := JackknifeResult{BaseDiff: left.mean - right.mean, BaseP: 1, PValues: []float64{}}
	if len(a) < 3 || len(b) < 3 {
		r.Reason = "После исключения одного ответа в каждой группе должно остаться хотя бы два наблюдения. Нужны три ответа в каждой группе."
		return r
	}
	base, ok := welchPValue(left, right)
	if !ok {
		r.Reason = noVariation
		return r
	}
	r.BaseP = base
	ps := make([]float64, 0, len(a)+len(b))
	for _, x := range a {
		p, ok := welchPValue(left.omit(x), right)
		if !ok {
			r.Reason = noVariation
			return r
		}
		ps = append(ps, p)
	}
	for _, x := range b {
		p, ok := welchPValue(left, right.omit(x))
		if !ok {
			r.Reason = noVariation
			return r
		}
		ps = append(ps, p)
	}
	r.Available = true
	r.PValues = ps
	return r
}

func regIncBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	la, _ := math.Lgamma(a + b)
	lb, _ := math.Lgamma(a)
	lc, _ := math.Lgamma(b)
	front := math.Exp(la - lb - lc + a*math.Log(x) + b*math.Log(1-x))
	if x < (a+1)/(a+b+2) {
		return front * betaContinuedFraction(x, a, b) / a
	}
	return 1 - front*betaContinuedFraction(1-x, b, a)/b
}

func betaContinuedFraction(x, a, b float64) float64 {
	const tiny = 1e-30
	c := 1.0
	d := 1 - (a+b)*x/(a+1)
	if math.Abs(d) < tiny {
		d = tiny
	}
	d = 1 / d
	h := d
	for m := 1; m <= 300; m++ {
		fm := float64(m)
		num := fm * (b - fm) * x / ((a + 2*fm - 1) * (a + 2*fm))
		d = 1 + num*d
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = 1 + num/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		h *= d * c
		num = -(a + fm) * (a + b + fm) * x / ((a + 2*fm) * (a + 2*fm + 1))
		d = 1 + num*d
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = 1 + num/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		delta := d * c
		h *= delta
		if math.Abs(delta-1) < 1e-12 {
			break
		}
	}
	return h
}
