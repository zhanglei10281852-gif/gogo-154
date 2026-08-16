// Package money holds the amounts a fare system deals in.
//
// Everything is kept in whole cents. A fare system adds up millions of small
// amounts a day and then has to split each of them between the operators that
// carried the passenger, so an amount that cannot be represented exactly would
// leave the day's books a few cents out with no way to say where the difference
// came from.
package money

import (
	"fmt"
	"strconv"
	"strings"
)

// Cents is an amount of money in whole cents.
type Cents int64

// Zero is an empty amount.
const Zero = Cents(0)

// String prints an amount the way it appears on a receipt.
func (c Cents) String() string {
	sign := ""
	value := int64(c)
	if value < 0 {
		sign = "-"
		value = -value
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/100, value%100)
}

// Parse reads an amount written with a decimal point, such as 12.50, or a whole
// number of units, such as 12.
func Parse(text string) (Cents, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, fmt.Errorf("an amount cannot be empty")
	}
	negative := false
	if strings.HasPrefix(trimmed, "-") {
		negative = true
		trimmed = trimmed[1:]
	}
	units, fraction := trimmed, ""
	if cut := strings.Index(trimmed, "."); cut >= 0 {
		units, fraction = trimmed[:cut], trimmed[cut+1:]
	}
	if units == "" {
		units = "0"
	}
	if !digits(units) || !digits(fraction) {
		return 0, fmt.Errorf("%q is not an amount", text)
	}
	whole, err := strconv.ParseInt(units, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", text)
	}
	switch len(fraction) {
	case 0:
		fraction = "00"
	case 1:
		fraction += "0"
	case 2:
	default:
		return 0, fmt.Errorf("%q has more than two decimal places", text)
	}
	part, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", text)
	}
	total := Cents(whole*100 + part)
	if negative {
		total = -total
	}
	return total, nil
}

func digits(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

// Sum adds a list of amounts.
func Sum(list []Cents) Cents {
	total := Zero
	for _, item := range list {
		total += item
	}
	return total
}

// Percent takes a percentage of an amount, rounding half up. A discount is
// always quoted as a percentage of the fare, and the passenger is charged whole
// cents, so the rounding rule has to be written down somewhere.
func (c Cents) Percent(percent int) Cents {
	value := int64(c) * int64(percent)
	if value >= 0 {
		return Cents((value + 50) / 100)
	}
	return Cents(-((-value + 50) / 100))
}

// Share takes the part of an amount that belongs to one weight out of a total,
// rounding down. What is left over after every share has been rounded down is
// handed out by the caller, which is how a split is made to add back up.
func Share(amount Cents, weight, total int) Cents {
	if total <= 0 || weight <= 0 {
		return Zero
	}
	return Cents(int64(amount) * int64(weight) / int64(total))
}
