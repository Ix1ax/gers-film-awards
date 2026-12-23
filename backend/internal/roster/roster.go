package roster

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/Ix1ax/gers-film-awards/backend/internal/identity"
)

var tableHeader = regexp.MustCompile(`(?i)^стол\s*№?\s*([0-9]+)(?:[^0-9]|$)`)

type Guest struct {
	Name  string
	Login string
	Table int
}

type Report struct {
	Guests     int      `json:"guests"`
	Tables     int      `json:"tables"`
	Conflicts  []string `json:"conflicts"`
	Issues     []string `json:"issues"`
	Incomplete []string `json:"incomplete"`
	BlankSeats int      `json:"blankSeats"`
}

type column struct {
	table int
	sheet string
}

// Parse reads the event's seating chart: each "Стол № N" header
// starts a group of numbered seats and an adjacent name column.
func Parse(path string) ([]Guest, Report, error) {
	file, err := excelize.OpenFile(path)
	if err != nil {
		return nil, Report{}, err
	}
	defer file.Close()
	report := Report{Conflicts: []string{}, Issues: []string{}, Incomplete: []string{}}
	var guests []Guest
	seen := map[string]string{}
	tables := map[int]bool{}
	title := cases.Title(language.Russian)
	for _, sheet := range file.GetSheetList() {
		rows, err := file.GetRows(sheet)
		if err != nil {
			return nil, report, err
		}
		active := map[int]column{}
		for y, cells := range rows {
			for x, cell := range cells {
				match := tableHeader.FindStringSubmatch(identity.Clean(cell))
				if match == nil {
					continue
				}
				n, ok := identity.Table(match[1])
				if !ok {
					report.Issues = append(report.Issues, fmt.Sprintf("Некорректный стол, строка %d", y+1))
					continue
				}
				active[x] = column{table: n, sheet: sheet}
			}
			for x, group := range active {
				if x >= len(cells) {
					continue
				}
				seat, err := strconv.Atoi(strings.TrimSpace(cells[x]))
				if err != nil || seat < 1 || seat > 150 {
					continue
				}
				if (group.table == 1 && seat <= 20) || (group.table == 2 && seat <= 17) {
					alias := seat
					if group.table == 2 {
						alias += 20
					}
					display := fmt.Sprintf("Фодеско%d", alias)
					normalized := identity.Normalize(display)
					key := normalized + ":" + strconv.Itoa(group.table)
					if _, ok := seen[key]; ok {
						report.Conflicts = append(report.Conflicts, key)
						continue
					}
					seen[key] = key
					tables[group.table] = true
					guests = append(guests, Guest{Name: display, Login: normalized, Table: group.table})
					continue
				}
				if x+1 >= len(cells) || identity.Clean(cells[x+1]) == "" {
					report.BlankSeats++
					continue
				}
				name, _, _ := strings.Cut(identity.Clean(cells[x+1]), ",")
				parts := strings.Fields(name)
				address, _ := excelize.CoordinatesToCellName(x+2, y+1)
				location := group.sheet + "!" + address
				if len(parts) == 1 && identity.NameWord(parts[0]) && group.table != 17 {
					report.Incomplete = append(report.Incomplete, fmt.Sprintf("Стол %d, %s: записано только имя", group.table, location))
					continue
				}
				if !(group.table == 17 && len(parts) == 1 && identity.NameWord(parts[0])) && (len(parts) < 2 || !identity.NameWord(parts[0]) || !identity.NameWord(parts[1])) {
					report.Issues = append(report.Issues, fmt.Sprintf("Стол %d, %s: ожидаются фамилия и имя", group.table, location))
					continue
				}
				display := title.String(parts[0])
				if len(parts) >= 2 {
					given := map[string]string{"саша": "Александр", "саня": "Александр", "лёша": "Алексей", "леша": "Алексей", "дима": "Дмитрий", "миша": "Михаил", "серёжа": "Сергей", "сережа": "Сергей", "андрюша": "Андрей", "ваня": "Иван", "паша": "Павел", "коля": "Николай", "витя": "Виктор", "вова": "Владимир", "катя": "Екатерина", "маша": "Мария", "настя": "Анастасия", "таня": "Татьяна", "оля": "Ольга", "юля": "Юлия", "ленa": "Елена", "лена": "Елена", "наташа": "Наталья", "света": "Светлана", "ирa": "Ирина", "ира": "Ирина", "даша": "Дарья", "костя": "Константин", "петя": "Пётр", "лера": "Валерия", "люба": "Любовь", "галя": "Галина", "зина": "Зинаида", "лиза": "Елизавета"}
					first, second := title.String(parts[0]), title.String(parts[1])
					if full, ok := given[strings.ToLower(parts[0])]; ok {
						display = second + " " + full
					} else if full, ok := given[strings.ToLower(parts[1])]; ok {
						display = first + " " + full
					} else {
						display = first + " " + second
					}
				}
				normalized := identity.Normalize(display)
				key := normalized + ":" + strconv.Itoa(group.table)
				if previous, ok := seen[key]; ok {
					report.Conflicts = append(report.Conflicts, fmt.Sprintf("Стол %d: %s и %s", group.table, previous, location))
					continue
				}
				seen[key] = location
				tables[group.table] = true
				guests = append(guests, Guest{Name: display, Login: normalized, Table: group.table})
			}
		}
	}
	sort.Slice(guests, func(i, j int) bool {
		if guests[i].Table != guests[j].Table {
			return guests[i].Table < guests[j].Table
		}
		return guests[i].Login < guests[j].Login
	})
	sort.Strings(report.Conflicts)
	sort.Strings(report.Issues)
	sort.Strings(report.Incomplete)
	report.Guests, report.Tables = len(guests), len(tables)
	if len(guests) == 0 {
		return nil, report, fmt.Errorf("в рассадке нет участников")
	}
	return guests, report, nil
}
