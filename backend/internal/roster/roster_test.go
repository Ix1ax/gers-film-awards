package roster

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"path/filepath"
	"testing"
)

func TestAssignedSeats(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for col, table := range map[string]int{"A": 1, "D": 2, "G": 17} {
		f.SetCellValue(sheet, col+"1", fmt.Sprintf("стол %d", table))
	}
	for i := 1; i <= 20; i++ {
		row := i + 1
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), i)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", row), i)
	}
	f.SetCellValue(sheet, "E19", "Тестов Саша")
	f.SetCellValue(sheet, "E20", "Другов Иван")
	f.SetCellValue(sheet, "E21", "Примеров Семён")
	f.SetCellValue(sheet, "G2", 1)
	f.SetCellValue(sheet, "H2", "Катя")
	path := filepath.Join(t.TempDir(), "fixture.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	guests, report, err := Parse(path)
	if err != nil || len(guests) != 41 || len(report.Conflicts)+len(report.Issues)+len(report.Incomplete) != 0 {
		t.Fatalf("result: %+v %v", report, err)
	}
	logins := map[string]int{}
	for _, g := range guests {
		logins[g.Login] = g.Table
	}
	for i := 1; i <= 37; i++ {
		want := 1
		if i > 20 {
			want = 2
		}
		if logins[fmt.Sprintf("фодеско%d", i)] != want {
			t.Fatalf("missing alias %d", i)
		}
	}
	if logins["катя"] != 17 || logins["тестов александр"] != 2 {
		t.Fatal("special names not imported")
	}
}
