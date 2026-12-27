package domain

// Money is an amount in kuruş, net of VAT. Whole numbers only (docs/domain.md I-4).
type Money int64

// Lira is one Turkish lira.
const Lira Money = 100

// Bounds of a quote's amount: 1 to 999.999.999 lira, without kuruş.
const (
	MinAmount = Lira
	MaxAmount = 999_999_999 * Lira
)

func checkAmount(m Money) string {
	switch {
	case m < MinAmount || m > MaxAmount:
		return CodeRange
	case m%Lira != 0:
		return CodeInvalid
	}
	return ""
}
