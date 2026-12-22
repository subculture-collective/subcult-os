package app

import (
	"reflect"
	"testing"
)

func moneySnapshot() eventSettlementExportSnapshot {
	payable, payment := "bill", "payment"
	line := func(id, entryType, direction string, cents int64, currency string) financeLineDTO {
		return financeLineDTO{ID: id, EntryType: entryType, Direction: direction, AmountCents: cents, Currency: currency, Label: id}
	}
	bill := line(payable, "payable", "expense", 50000, "usd")
	oldPayment := line(payment, "actual_payment", "expense", 10000, "usd")
	oldPayment.PayableLineID = &payable
	corrected := line("corrected", "actual_payment", "expense", 12001, "usd")
	corrected.PayableLineID, corrected.CorrectsLineID = &payable, &payment
	return eventSettlementExportSnapshot{
		SettlementID: "settlement", Status: "finalized", Currency: "usd", GrossPaidRevenueCents: 64033,
		Adjustments: []eventSettlementAdjustmentRow{{ID: "up", AmountCents: 500, Label: "Cash found"}, {ID: "down", AmountCents: -233, Label: "Card fees"}},
		FinanceLines: []eventFinanceExportRow{
			{financeLineDTO: line("budget", "budget", "expense", 99999, "usd"), IsCurrent: true},
			{financeLineDTO: bill, IsCurrent: true},
			{financeLineDTO: oldPayment},
			{financeLineDTO: corrected, IsCurrent: true},
			{financeLineDTO: line("voided", "actual_payment", "income", 0, "usd"), IsCurrent: true},
			{financeLineDTO: line("travel", "actual_payment", "expense", 3000, "eur"), IsCurrent: true},
			{financeLineDTO: line("eur-bill", "payable", "expense", 700, "eur"), IsCurrent: true},
		},
	}
}

func TestMoneySummaryAddsUpToTheSettlement(t *testing.T) {
	source := newMoneySummarySource(moneySnapshot())
	summary, err := source.summarize(moneySummaryRequest{
		Revision: source.revision, Remainder: "next_show",
		Categories: map[string]string{"adjustment:down": "fees", "payment:payment": "performers", "payment:gone": "venue"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []publicMoneyCurrencyDTO{
		{Currency: "usd", In: []publicMoneyCategoryDTO{{"tickets", 64033}, {"other_income", 500}},
			Out:     []publicMoneyCategoryDTO{{"performers", 12001}, {"fees", 233}},
			InCents: 64533, OutCents: 12234, RemainderCents: 52299},
		{Currency: "eur", In: []publicMoneyCategoryDTO{}, Out: []publicMoneyCategoryDTO{{"other_costs", 3000}},
			OutCents: 3000, RemainderCents: -3000},
	}
	if !reflect.DeepEqual(summary.Currencies, want) {
		t.Fatalf("currencies = %+v\nwant %+v", summary.Currencies, want)
	}
	// The USD remainder is the settlement's net total less the payments made.
	if net := int64(settlementNetTotalCents(64033, 500-233)); summary.Currencies[0].RemainderCents != net-12001 {
		t.Fatalf("remainder %d does not match net total %d", summary.Currencies[0].RemainderCents, net)
	}
}

func TestMoneySummaryUnpaidBills(t *testing.T) {
	want := []moneyAmountDTO{{"usd", 50000 - 12001}, {"eur", 700}}
	if got := unpaidBills(moneySnapshot().FinanceLines); !reflect.DeepEqual(got, want) {
		t.Fatalf("unpaid = %+v, want %+v", got, want)
	}
}

func TestMoneySummaryRevisionFollowsAmounts(t *testing.T) {
	revision := newMoneySummarySource(moneySnapshot()).revision
	relabeled := moneySnapshot()
	previous := "corrected"
	next := relabeled.FinanceLines[3]
	relabeled.FinanceLines[3].IsCurrent = false
	next.ID, next.Label, next.CorrectsLineID = "again", "Better label", &previous
	relabeled.FinanceLines = append(relabeled.FinanceLines[:4:4], append([]eventFinanceExportRow{next}, relabeled.FinanceLines[4:]...)...)
	if got := newMoneySummarySource(relabeled).revision; got != revision {
		t.Fatal("a new label changed the revision")
	}
	relabeled.FinanceLines[4].AmountCents++
	if got := newMoneySummarySource(relabeled).revision; got == revision {
		t.Fatal("a new amount kept the revision")
	}
}

func TestMoneySummaryRefusals(t *testing.T) {
	source := func() moneySummarySource { return newMoneySummarySource(moneySnapshot()) }
	valid := moneySummaryRequest{Revision: source().revision, Remainder: "organizers"}
	for name, change := range map[string]func(*moneySummaryRequest){
		"old figures":       func(r *moneySummaryRequest) { r.Revision = "old" },
		"unknown remainder": func(r *moneySummaryRequest) { r.Remainder = "Sam" },
		"free-text name":    func(r *moneySummaryRequest) { r.Categories = map[string]string{"payment:payment": "Sam's band"} },
		"income category for a cost": func(r *moneySummaryRequest) {
			r.Categories = map[string]string{"payment:payment": "tickets"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			req := valid
			change(&req)
			if _, err := source().summarize(req); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	empty := newMoneySummarySource(eventSettlementExportSnapshot{SettlementID: "s", Status: "finalized", Currency: "usd"})
	if _, err := empty.summarize(moneySummaryRequest{Revision: empty.revision, Remainder: "organizers"}); err == nil {
		t.Fatal("published a summary without amounts")
	}
}
