package httpapi

import "testing"

func TestBuildCollections(t *testing.T) {
	rows := []collectionRow{
		{MahalID: "m1", MahalName: "A", Channel: "online", Status: "collected", Qty: 1, AmountPaise: 10000, FeePaise: 500},
		{MahalID: "m1", MahalName: "A", Channel: "cash", Status: "collected", Qty: 2, AmountPaise: 20000, FeePaise: 1000},
		{MahalID: "m1", MahalName: "A", Channel: "online", Status: "paid", Qty: 1, AmountPaise: 10000, FeePaise: 500},
		{MahalID: "m2", MahalName: "B", Channel: "online", Status: "delivered", Qty: 1, AmountPaise: 50000, FeePaise: 2500, PayoutID: "p1"},
	}
	v := buildCollections(rows)
	if v.Totals.Orders != 4 || v.Totals.Qty != 5 || v.Totals.GrossPaise != 90000 || v.Totals.FeePaise != 4500 {
		t.Fatalf("totals %+v", v.Totals)
	}
	if v.Totals.OnlinePaise != 70000 || v.Totals.CashPaise != 20000 {
		t.Fatalf("channels %+v", v.Totals)
	}
	// payable: m1 online collected 9500 + m1 cash collected (20000-1000-20000 = -1000); paid order not yet collected excluded
	if v.Totals.PayablePaise != 8500 {
		t.Fatalf("payable %d", v.Totals.PayablePaise)
	}
	if v.Totals.PaidOutPaise != 47500 {
		t.Fatalf("paid out %d", v.Totals.PaidOutPaise)
	}
	if len(v.ByMahal) != 2 || v.ByMahal[0].MahalID != "m2" || v.ByMahal[1].GrossPaise != 40000 {
		t.Fatalf("by mahal %+v", v.ByMahal)
	}
}
