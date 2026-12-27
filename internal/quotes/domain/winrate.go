package domain

import "math/big"

// OutcomeTotal is the value and the number of the quotes concluded with one outcome.
type OutcomeTotal struct {
	Total Money
	Count int
}

// Record sums up concluded quotes by outcome.
type Record struct{ Won, Lost, Abandoned OutcomeTotal }

// RecordOf adds up exactly the quotes it is given.
func RecordOf(quotes []Quote) Record {
	var r Record
	for _, q := range quotes {
		var t *OutcomeTotal
		switch q.Status {
		case StatusWon:
			t = &r.Won
		case StatusLost:
			t = &r.Lost
		case StatusAbandoned:
			t = &r.Abandoned
		default:
			continue
		}
		t.Total += q.Amount
		t.Count++
	}
	return r
}

// WinRate is won ÷ (won + lost) in whole percent, half up, by number and by value.
type WinRate struct{ ByCount, ByAmount int }

// WinRate is false when nothing was won or lost. An abandoned quote is no part of the rate.
func (r Record) WinRate() (WinRate, bool) {
	count := r.Won.Count + r.Lost.Count
	if count == 0 {
		return WinRate{}, false
	}
	return WinRate{percent(int64(r.Won.Count), int64(count)), percent(int64(r.Won.Total), int64(r.Won.Total+r.Lost.Total))}, true
}

// percent is 100·part/whole rounded half up, in whole numbers. The product can pass 64 bits.
func percent(part, whole int64) int {
	if whole <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(part), big.NewInt(200))
	w := big.NewInt(whole)
	n.Add(n, w)
	return int(n.Quo(n, w.Lsh(w, 1)).Int64())
}
