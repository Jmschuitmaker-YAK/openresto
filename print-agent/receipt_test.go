package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestReceiptSanitizesControlBytes(t *testing.T) {
	text := printable("Réservation\x1b\x1d\r\n4 gasten")
	if text != "Reservation\n4 gasten" { t.Fatalf("unexpected text %q",text) }
	got := receipt("Réservation\x1b\x1d\r\n4 gasten",printer{Cut:true})
	if !bytes.Contains(got,[]byte("Reservation\n")) || bytes.Contains(got,[]byte{0x1b,0x1d}) { t.Fatalf("unsafe receipt %q",got) }
}

func TestReceiptFeedAndCut(t *testing.T) {
	for _, cut := range []bool{false,true} {
		got := receipt("TESTBON",printer{Cut:cut})
		want := []byte{0x1b,0x45,0,0x1d,0x21,0,0x1b,0x64,4}
		if cut { want=append(want,0x1d,0x56,66,0) }
		if !bytes.HasSuffix(got,want) { t.Fatalf("wrong feed/cut suffix %x",got) }
	}
}

func TestLayoutWidthAndEmphasis(t *testing.T) {
	s := "NIEUWE RESERVERING\nRestaurant\n--------------------------------\n25-11-2026 19:00\nGasten: 12\nNaam: "+strings.Repeat("a",100)+"\nOpmerking: "+strings.Repeat("lange tekst ",20)
	for _, mm := range []int{0,58,80} {
		p:=printer{PaperWidthMM:mm}
		lines:=layout(s,p)
		for _, l:=range lines {
			if len(l.Text)*l.Width>columns(p) { t.Fatalf("overflow %d: %+v",mm,l) }
		}
		if !lines[0].Bold || lines[0].Height!=2 || !lines[3].Bold || lines[3].Height!=2 || !lines[4].Bold { t.Fatal("missing emphasis") }
		if lines[2].Text!=strings.Repeat("-",columns(p)) { t.Fatal("divider width") }
		if strings.Count(strings.Join(func() []string { var s []string; for _,l:=range lines{s=append(s,l.Text)};return s }(),""),"a") < 100 { t.Fatal("lost text") }
	}
}

func TestPreviewIsOfflineAndEscapesHTML(t *testing.T) {
	var b bytes.Buffer
	if err:=previewCommand(&b,"58");err!=nil { t.Fatal(err) }
	if !strings.Contains(b.String(),"58 mm") { t.Fatal("wrong preview width") }
	b.Reset()
	if err:=writePreview(&b,"<script>alert(1)</script>",printer{PaperWidthMM:80});err!=nil { t.Fatal(err) }
	if strings.Contains(b.String(),"<script>") || !strings.Contains(b.String(),"&lt;script&gt;") { t.Fatal("unescaped preview") }
}

func TestReprintHeading(t *testing.T) {
	lines:=layout("HERDRUK\nGEWIJZIGD\nRestaurant",printer{})
	if !lines[0].Bold || !lines[1].Bold || lines[2].Bold { t.Fatalf("wrong emphasis: %+v",lines) }
}

func TestWeekdayBeforeDateIsEmphasized(t *testing.T) {
	for _, mm := range []int{58, 80} {
		lines := layout("NIEUWE RESERVERING\nRestaurant\n--------------------------------\nVRIJDAG\n04-12-2026 18:30\nGasten: 4", printer{PaperWidthMM: mm})
		if lines[3].Text != "VRIJDAG" || !lines[3].Bold || lines[3].Height != 2 {
			t.Fatalf("weekday not emphasized: %+v", lines[3])
		}
		if lines[4].Text != "04-12-2026 18:30" || !lines[4].Bold {
			t.Fatalf("date not preserved: %+v", lines[4])
		}
	}
}

func TestTakeawayLayoutEmphasisAndWrapping(t *testing.T) {
	fixture, err := os.ReadFile("../contracts/takeaway-bar-receipt.fixture.txt")
	if err != nil {
		t.Fatal(err)
	}
	sample := string(fixture)
	const longName = "Jan Alexander van der Vries-van Zandbergen " +
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, mm := range []int{58, 80} {
		p := printer{PaperWidthMM: mm}
		lines := layout(strings.Replace(sample, "Jan de Vries", longName, 1), p)
		if lines[0] != (receiptLine{Text: "AFHALEN 63 | WEB #901", Bold: true, Height: 2, Width: 1}) {
			t.Fatalf("wrong heading on %d mm: %+v", mm, lines[0])
		}
		end := 3
		var text strings.Builder
		for lines[end].Text != "" {
			line := lines[end]
			if !line.Bold || line.Height != 2 || line.Width != 2 {
				t.Fatalf("wrong pickup/name styling on %d mm: %+v", mm, line)
			}
			text.WriteString(line.Text)
			end++
		}
		if want := strings.ReplaceAll("01-12-2026 18:00"+longName, " ", ""); strings.ReplaceAll(text.String(), " ", "") != want {
			t.Fatalf("wrapped pickup/name lost characters: %q", text.String())
		}
		for _, line := range lines {
			if len(line.Text)*line.Width > columns(p) {
				t.Fatalf("overflow on %d mm: %+v", mm, line)
			}
		}
		if mm == 80 {
			data := receipt(sample, p)
			doubleSize := []byte{0x1b, 0x45, 1, 0x1d, 0x21, 0x11}
			for _, value := range []string{"01-12-2026 18:00", "Jan de Vries"} {
				if !bytes.Contains(data, append(append([]byte(nil), doubleSize...), value...)) {
					t.Fatalf("double-size ESC/POS command missing for %q", value)
				}
			}
			for _, value := range []string{"    Stroopwafel (-EUR 2,50)", "    Slagroom (+EUR 0,90)", "TOTAAL: EUR 15,30"} {
				if !bytes.Contains(data, []byte(value+"\n")) {
					t.Fatalf("missing receipt text %q", value)
				}
			}
		}
	}
}

func TestReservationLayoutKeepsExistingEmphasis(t *testing.T) {
	const text = "NIEUWE RESERVERING\nDe Eilanderij\n---\nDINSDAG\n01-12-2026 18:00\nGasten: 4\nNaam: Jan de Vries"
	want := []receiptLine{
		{Text: "NIEUWE RESERVERING", Bold: true, Height: 2, Width: 1},
		{Text: "De Eilanderij", Height: 1, Width: 1},
		{Text: strings.Repeat("-", 42), Height: 1, Width: 1},
		{Text: "DINSDAG", Bold: true, Height: 2, Width: 1},
		{Text: "01-12-2026 18:00", Bold: true, Height: 2, Width: 2},
		{Text: "Gasten: 4", Bold: true, Height: 2, Width: 2},
		{Text: "Naam: Jan de Vries", Height: 1, Width: 1},
	}
	if got := layout(text, printer{PaperWidthMM: 80}); !slices.Equal(got, want) {
		t.Fatalf("reservation layout changed: %+v", got)
	}
}
